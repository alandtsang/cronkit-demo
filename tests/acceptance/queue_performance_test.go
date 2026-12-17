package acceptance

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"sort"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

func TestQueuePerformance(t *testing.T) {
	if os.Getenv("CRONKIT_QUEUE_PERFORMANCE") != "1" {
		t.Skip("opt-in benchmark stack")
	}
	n := perfInt(t, "QUEUE_REQUESTS", 100, 10000)
	c := perfInt(t, "QUEUE_CONCURRENCY", 10, 100)
	name := os.Getenv("QUEUE_JOB")
	if name == "" {
		name = "bench_noop"
	}
	switch name {
	case "bench_noop", "bench_fast", "bench_medium", "bench_lock":
	default:
		t.Fatal("invalid QUEUE_JOB")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	defer client.CloseIdleConnections()
	s := suite{base: "http://localhost:8080/cron/api/v1", client: client, passwords: map[string]string{"admin": os.Getenv("ADMIN_PASSWORD"), "operator": os.Getenv("OPERATOR_PASSWORD"), "viewer": os.Getenv("VIEWER_PASSWORD")}}
	db, err := sql.Open("mysql", os.Getenv("BENCHMARK_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	j := s.get(t, name)
	if !j.Enabled {
		t.Fatal("benchmark job disabled")
	}
	// Isolate each run by a new persisted config version. Do not run concurrently.
	j = s.patch(t, name, map[string]interface{}{"expected_version": j.Version, "schedule": "0 0 1 1 *", "timezone": "UTC"}, 200)
	var pendingBefore int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_triggers WHERE namespace='cronkit-benchmark' AND job_name=? AND state IN ('pending','claimed')", name).Scan(&pendingBefore); err != nil || pendingBefore != 0 {
		t.Fatalf("existing backlog=%d err=%v", pendingBefore, err)
	}
	key := fmt.Sprintf("queue-%d", time.Now().UnixNano())
	type snapshot struct{ total, pending, claimed, completed int }
	read := func() (snapshot, error) {
		var v snapshot
		err := db.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(state='pending'),0),COALESCE(SUM(state='claimed'),0),COALESCE(SUM(state='completed'),0) FROM cron_triggers WHERE namespace='cronkit-benchmark' AND job_name=? AND config_version=? AND trigger_type='manual'", name, j.Version).Scan(&v.total, &v.pending, &v.claimed, &v.completed)
		return v, err
	}
	type observation struct {
		peak int
		err  error
	}
	stop := make(chan struct{})
	observed := make(chan observation, 1)
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		o := observation{}
		for {
			select {
			case <-stop:
				observed <- o
				return
			case <-ticker.C:
				v, e := read()
				if e != nil {
					o.err = e
					observed <- o
					return
				}
				if v.pending > o.peak {
					o.peak = v.pending
				}
			}
		}
	}()
	start := time.Now()
	samples, wall := perfBurst(n, c, func(i int) (string, error) {
		return perfRequest(client, "POST", "/jobs/"+name+"/trigger", "operator", s.passwords["operator"], fmt.Sprintf("%s-%d", key, i))
	})
	admitted := time.Now()
	// Stop sampler on every exit, including failed assertions.
	stopped := false
	defer func() {
		if !stopped {
			close(stop)
			<-observed
		}
	}()
	perfReport(t, "unique_enqueue", samples, wall)
	ids := map[string]bool{}
	for _, sample := range samples {
		if ids[sample.id] {
			t.Fatal("duplicate trigger ID")
		}
		ids[sample.id] = true
	}
	var v snapshot
	for {
		v, err = read()
		if err != nil {
			t.Fatal(err)
		}
		if v.total == n && v.pending == 0 && v.claimed == 0 {
			break
		}
		if v.total > n {
			t.Fatal("unexpected extra triggers")
		}
		select {
		case <-ctx.Done():
			t.Fatalf("queue drain timeout: %+v", v)
		case <-time.After(250 * time.Millisecond):
		}
	}
	drained := time.Now()
	close(stop)
	o := <-observed
	stopped = true
	if o.err != nil {
		t.Fatal(o.err)
	}
	t.Logf("QUEUE sampled_peak_pending=%d sample_interval=250ms", o.peak)
	rows, err := db.QueryContext(ctx, "SELECT t.id,t.created_at,e.id,e.state,e.started_at,e.finished_at,e.instance_id FROM cron_triggers t JOIN cron_executions e ON e.trigger_id=t.id WHERE t.namespace='cronkit-benchmark' AND t.job_name=? AND t.config_version=? AND t.trigger_type='manual'", name, j.Version)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	states := map[string]int{}
	workers := map[string]int{}
	var waits, attempts []time.Duration

	for rows.Next() {
		var id, eid, state, worker string
		var created, started time.Time
		var finished sql.NullTime
		if err = rows.Scan(&id, &created, &eid, &state, &started, &finished, &worker); err != nil {
			t.Fatal(err)
		}
		if !ids[id] || seen[id] || eid == "" || !finished.Valid {
			t.Fatalf("invalid execution for %s", id)
		}
		seen[id] = true
		states[state]++
		workers[worker]++
		waits = append(waits, started.Sub(created))
		attempts = append(attempts, finished.Time.Sub(started))

	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(seen) != n || v.completed != n {
		t.Fatalf("expected %d completed triggers, got %d executions and %d completed", n, len(seen), v.completed)
	}
	if name == "bench_lock" {
		if states["success"] < 1 || states["success"]+states["skipped"] != n {
			t.Fatalf("unexpected lock states: %v", states)
		}
	} else if states["success"] != n {
		t.Fatalf("unexpected states: %v", states)
	}
	report := func(label string, values []time.Duration) {
		sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
		p := func(q int) time.Duration { return values[(len(values)*q+99)/100-1] }
		t.Logf("QUEUE %s p50=%s p95=%s p99=%s max=%s", label, p(50), p(95), p(99), values[len(values)-1])
	}
	report("queue_wait", waits)
	report("attempt_duration", attempts)
	t.Logf("QUEUE job=%s triggers=%d states=%v workers=%v drain_after_admission=%s end_to_end=%s terminal_tps=%.2f success_tps=%.2f", name, n, states, workers, drained.Sub(admitted), drained.Sub(start), float64(n)/drained.Sub(start).Seconds(), float64(states["success"])/drained.Sub(start).Seconds())
}
