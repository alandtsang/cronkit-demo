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
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	pool := perfInt(t, "BENCHMARK_POOL", 20, 80)
	db.SetMaxOpenConns(pool)
	db.SetMaxIdleConns(pool)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	t.Cleanup(cancel)
	if err = db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	return db, ctx
}

func TestIsolatedProducer(t *testing.T) {
	if os.Getenv("CRONKIT_ISOLATED_PRODUCER") != "1" {
		t.Skip("opt-in")
	}
	db, ctx := benchmarkDB(t)
	n := perfInt(t, "QUEUE_REQUESTS", 100, 10000)
	c := perfInt(t, "QUEUE_CONCURRENCY", 10, 100)
	s, err := ms.NewWithDeadlockClassifier(db, func(err error) bool { var e *driver.MySQLError; return errors.As(err, &e) && e.Number == 1213 })
	if err != nil {
		t.Fatal(err)
	}
	jobCount := perfInt(t, "BENCHMARK_JOBS", 1, 100)
	jobs := make([]store.JobKey, jobCount)
	versions := make([]uint64, jobCount)
	for i := range jobs {
		name := "bench_noop"
		if i > 0 {
			name = fmt.Sprintf("bench_noop_%03d", i)
		}
		jobs[i] = store.JobKey{Namespace: "cronkit-benchmark", Name: name}
		j, e := s.GetJob(ctx, jobs[i])
		if e != nil {
			t.Fatal(e)
		}
		if !j.Enabled {
			t.Fatal("benchmark job disabled")
		}
		versions[i] = j.Version
	}
	var backlog int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_triggers WHERE namespace='cronkit-benchmark' AND job_name LIKE 'bench_noop%' AND state IN ('pending','claimed')").Scan(&backlog); err != nil || backlog != 0 {
		t.Fatalf("existing backlog=%d err=%v", backlog, err)
	}
	key := os.Getenv("BENCHMARK_BATCH")
	if key == "" {
		t.Fatal("missing batch")
	}
	before := db.Stats()
	enqueueDurations := make([]time.Duration, n)
	t.Logf("PRODUCER max_open=%d", before.MaxOpenConnections)
	samples, wall := perfBurst(n, c, func(i int) (string, error) {
		job := jobs[i%jobCount]
		k, e := store.ManualDedupKey(job, fmt.Sprintf("%s-%d", key, i))
		if e != nil {
			return "", e
		}
		var id [16]byte
		if _, e = rand.Read(id[:]); e != nil {
			return "", e
		}
		started := time.Now()
		tr, e := s.Enqueue(ctx, store.Trigger{ID: hex.EncodeToString(id[:]), Job: job, Type: store.Manual, DedupKey: k, ConfigVersion: versions[i%jobCount], RequestedBy: key})
		enqueueDurations[i] = time.Since(started)
		return tr.ID, e
	})
	perfReport(t, "store_enqueue_only", samples, wall)
	sort.Slice(enqueueDurations, func(i, j int) bool { return enqueueDurations[i] < enqueueDurations[j] })
	t.Logf("STORE operation=Enqueue calls=%d p50=%s p99=%s", n, enqueueDurations[(n*50+99)/100-1], enqueueDurations[(n*99+99)/100-1])
	ids := map[string]bool{}
	for _, v := range samples {
		if v.id == "" || ids[v.id] {
			t.Fatal("invalid trigger ID")
		}
		ids[v.id] = true
	}
	var total, pending int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(state='pending'),0) FROM cron_triggers WHERE namespace='cronkit-benchmark' AND requested_by=?", key).Scan(&total, &pending); err != nil || total != n || pending != n {
		t.Fatalf("expected %d pending, total=%d pending=%d err=%v", n, total, pending, err)
	}
	after := db.Stats()
	t.Logf("PRODUCER pending=%d pool_wait_count=%d pool_wait_duration=%s", pending, after.WaitCount-before.WaitCount, after.WaitDuration-before.WaitDuration)
}

func TestIsolatedConsumer(t *testing.T) {
	if os.Getenv("CRONKIT_ISOLATED_CONSUMER") != "1" {
		t.Skip("opt-in")
	}
	db, ctx := benchmarkDB(t)
	n := perfInt(t, "QUEUE_REQUESTS", 100, 10000)
	key := os.Getenv("BENCHMARK_BATCH")
	if key == "" {
		t.Fatal("missing batch")
	}
	pollInterval := time.Duration(perfInt(t, "BENCHMARK_POLL_MS", 2000, 10000)) * time.Millisecond
	var pollCalls int
	var pollTime time.Duration
	for {
		var total, active int
		started := time.Now()
		err := db.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(state IN ('pending','claimed')),0) FROM cron_triggers WHERE namespace='cronkit-benchmark' AND requested_by=?", key).Scan(&total, &active)
		pollCalls++
		pollTime += time.Since(started)
		if err != nil {
			t.Fatal(err)
		}
		if total != n {
			t.Fatalf("expected %d triggers got %d", n, total)
		}
		if active == 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("drain timeout")
		case <-time.After(pollInterval):
		}
	}
	t.Logf("OBSERVER poll_calls=%d cumulative_time=%s", pollCalls, pollTime)
	rows, err := db.QueryContext(ctx, "SELECT t.id,t.job_name,t.state,e.state,e.started_at,e.finished_at,e.instance_id FROM cron_triggers t JOIN cron_executions e ON e.trigger_id=t.id WHERE t.namespace='cronkit-benchmark' AND t.requested_by=?", key)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	workers := map[string]int{}
	var first, last time.Time
	var durations []time.Duration
	jobCounts := map[string]int{}
	for rows.Next() {
		var id, name, ts, es, worker string
		var start time.Time
		var finish sql.NullTime
		if err = rows.Scan(&id, &name, &ts, &es, &start, &finish, &worker); err != nil {
			t.Fatal(err)
		}
		if seen[id] || ts != "completed" || es != "success" || !finish.Valid || finish.Time.Before(start) {
			t.Fatalf("invalid execution %s %s %s", id, ts, es)
		}
		seen[id] = true
		workers[worker]++
		jobCounts[name]++
		if first.IsZero() || start.Before(first) {
			first = start
		}
		if finish.Time.After(last) {
			last = finish.Time
		}
		durations = append(durations, finish.Time.Sub(start))
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(seen) != n || !last.After(first) {
		t.Fatalf("invalid completion count/window: %d", len(seen))
	}
	if os.Getenv("BENCHMARK_INSTANCES") != "" {
		want := perfInt(t, "BENCHMARK_INSTANCES", 2, 8)
		if len(workers) != want {
			t.Fatalf("expected %d participating instances, got %v", want, workers)
		}
	}
	jobCount := perfInt(t, "BENCHMARK_JOBS", 1, 100)
	if len(jobCounts) != jobCount {
		t.Fatalf("unexpected job distribution: %v", jobCounts)
	}
	for i := 0; i < jobCount; i++ {
		name := "bench_noop"
		if i > 0 {
			name = fmt.Sprintf("bench_noop_%03d", i)
		}
		want := n / jobCount
		if i < n%jobCount {
			want++
		}
		if jobCounts[name] != want {
			t.Fatalf("job %s got %d want %d", name, jobCounts[name], want)
		}
	}
	t.Logf("JOBS distinct=%d", len(jobCounts))
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	t.Logf("CONSUMER triggers=%d success=%d workers=%v execution_window=%s success_tps=%.2f attempt_p50=%s attempt_p99=%s", n, len(seen), workers, last.Sub(first), float64(n)/last.Sub(first).Seconds(), durations[(n*50+99)/100-1], durations[(n*99+99)/100-1])
}
