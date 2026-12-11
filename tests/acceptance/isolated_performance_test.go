package acceptance

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
	ms "github.com/alandtsang/cronkit/store/mysql"
	driver "github.com/go-sql-driver/mysql"
)

func benchmarkDB(t *testing.T) (*sql.DB, context.Context) {
	t.Helper()
	db, err := sql.Open("mysql", os.Getenv("BENCHMARK_DSN"))
	if err != nil { t.Fatal(err) }
	t.Cleanup(func(){db.Close()})
	pool := perfInt(t, "BENCHMARK_POOL", 20, 80)
	db.SetMaxOpenConns(pool)
	db.SetMaxIdleConns(pool)
	ctx,cancel:=context.WithTimeout(context.Background(),20*time.Minute)
	t.Cleanup(cancel)
	if err=db.PingContext(ctx);err!=nil {t.Fatal(err)}
	return db,ctx
}

func TestIsolatedProducer(t *testing.T) {
	if os.Getenv("CRONKIT_ISOLATED_PRODUCER")!="1" {t.Skip("opt-in")}
	db,ctx:=benchmarkDB(t)
	n:=perfInt(t,"QUEUE_REQUESTS",100,10000)
	c:=perfInt(t,"QUEUE_CONCURRENCY",10,100)
	s,err:=ms.NewWithDeadlockClassifier(db,func(err error)bool{var e *driver.MySQLError;return errors.As(err,&e)&&e.Number==1213})
	if err!=nil {t.Fatal(err)}
	job:=store.JobKey{Namespace:"cronkit-benchmark",Name:"bench_noop"}
	j,err:=s.GetJob(ctx,job)
	if err!=nil {t.Fatal(err)}
	if !j.Enabled {t.Fatal("benchmark job disabled")}
	var backlog int
	if err=db.QueryRowContext(ctx,"SELECT COUNT(*) FROM cron_triggers WHERE namespace=? AND job_name=? AND state IN ('pending','claimed')",job.Namespace,job.Name).Scan(&backlog);err!=nil || backlog!=0 {t.Fatalf("existing backlog=%d err=%v",backlog,err)}
	key:=os.Getenv("BENCHMARK_BATCH")
	if key=="" {t.Fatal("missing batch")}
	before:=db.Stats()
	t.Logf("PRODUCER max_open=%d", before.MaxOpenConnections)
	samples,wall:=perfBurst(n,c,func(i int)(string,error){
		k,e:=store.ManualDedupKey(job,fmt.Sprintf("%s-%d",key,i));if e!=nil{return "",e}
		var id [16]byte
		if _,e=rand.Read(id[:]);e!=nil{return "",e}
		tr,e:=s.Enqueue(ctx,store.Trigger{ID:hex.EncodeToString(id[:]),Job:job,Type:store.Manual,DedupKey:k,ConfigVersion:j.Version,RequestedBy:key})
		return tr.ID,e
	})
	perfReport(t,"store_enqueue_only",samples,wall)
	ids:=map[string]bool{}
	for _,v:=range samples {if v.id==""||ids[v.id]{t.Fatal("invalid trigger ID")};ids[v.id]=true}
	var total,pending int
	if err=db.QueryRowContext(ctx,"SELECT COUNT(*),COALESCE(SUM(state='pending'),0) FROM cron_triggers WHERE namespace=? AND job_name=? AND requested_by=?",job.Namespace,job.Name,key).Scan(&total,&pending);err!=nil || total!=n || pending!=n {t.Fatalf("expected %d pending, total=%d pending=%d err=%v",n,total,pending,err)}
	after:=db.Stats()
	t.Logf("PRODUCER pending=%d pool_wait_count=%d pool_wait_duration=%s",pending,after.WaitCount-before.WaitCount,after.WaitDuration-before.WaitDuration)
}

func TestIsolatedConsumer(t *testing.T) {
	if os.Getenv("CRONKIT_ISOLATED_CONSUMER")!="1" {t.Skip("opt-in")}
	db,ctx:=benchmarkDB(t)
	n:=perfInt(t,"QUEUE_REQUESTS",100,10000)
	key:=os.Getenv("BENCHMARK_BATCH")
	if key=="" {t.Fatal("missing batch")}
	for {
		var total,active int
		err:=db.QueryRowContext(ctx,"SELECT COUNT(*),COALESCE(SUM(state IN ('pending','claimed')),0) FROM cron_triggers WHERE namespace='cronkit-benchmark' AND job_name='bench_noop' AND requested_by=?",key).Scan(&total,&active)
		if err!=nil {t.Fatal(err)}
		if total!=n {t.Fatalf("expected %d triggers got %d",n,total)}
		if active==0 {break}
		select{case <-ctx.Done():t.Fatal("drain timeout");case <-time.After(250*time.Millisecond):}
	}
	rows,err:=db.QueryContext(ctx,"SELECT t.id,t.state,e.state,e.started_at,e.finished_at,e.instance_id FROM cron_triggers t JOIN cron_executions e ON e.trigger_id=t.id WHERE t.namespace='cronkit-benchmark' AND t.job_name='bench_noop' AND t.requested_by=?",key)
	if err!=nil {t.Fatal(err)}
	defer rows.Close()
	seen:=map[string]bool{};workers:=map[string]int{}
	var first,last time.Time
	var durations []time.Duration
	for rows.Next(){
		var id,ts,es,worker string
		var start time.Time
		var finish sql.NullTime
		if err=rows.Scan(&id,&ts,&es,&start,&finish,&worker);err!=nil {t.Fatal(err)}
		if seen[id]||ts!="completed"||es!="success"||!finish.Valid||finish.Time.Before(start){t.Fatalf("invalid execution %s %s %s",id,ts,es)}
		seen[id]=true;workers[worker]++
		if first.IsZero()||start.Before(first){first=start}
		if finish.Time.After(last){last=finish.Time}
		durations=append(durations,finish.Time.Sub(start))
	}
	if err=rows.Err();err!=nil {t.Fatal(err)}
	if len(seen)!=n||!last.After(first){t.Fatalf("invalid completion count/window: %d",len(seen))}
	if os.Getenv("BENCHMARK_INSTANCES") != "" {
		want := perfInt(t,"BENCHMARK_INSTANCES",2,8)
		if len(workers)!=want {t.Fatalf("expected %d participating instances, got %v",want,workers)}
	}
	sort.Slice(durations,func(i,j int)bool{return durations[i]<durations[j]})
	t.Logf("CONSUMER triggers=%d success=%d workers=%v execution_window=%s success_tps=%.2f attempt_p50=%s attempt_p99=%s",n,len(seen),workers,last.Sub(first),float64(n)/last.Sub(first).Seconds(),durations[(n*50+99)/100-1],durations[(n*99+99)/100-1])
}
