package acceptance

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
	ms "github.com/alandtsang/cronkit/store/mysql"
	driver "github.com/go-sql-driver/mysql"
)

func soakDuration(t *testing.T, key string, fallback time.Duration) time.Duration {
	t.Helper()
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, e := time.ParseDuration(v)
	if e != nil || d <= 0 || d > 24*time.Hour {
		t.Fatalf("invalid %s", key)
	}
	return d
}

func TestSoak(t *testing.T) {
	if os.Getenv("CRONKIT_SOAK") != "1" {
		t.Skip("opt-in")
	}
	duration := soakDuration(t, "SOAK_DURATION", time.Hour)
	interval := soakDuration(t, "SOAK_SAMPLE_INTERVAL", 10*time.Second)
	drain := soakDuration(t, "SOAK_DRAIN_TIMEOUT", 5*time.Minute)
	rate := perfInt(t, "SOAK_RATE", 10, 50)
	// Use a separate context: benchmarkDB has a 20-minute deadline.
	db, err := sql.Open("mysql", os.Getenv("SOAK_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	ctx, cancel := context.WithTimeout(context.Background(), duration+drain+time.Minute)
	defer cancel()
	s, err := ms.NewWithDeadlockClassifier(db, func(err error) bool { var e *driver.MySQLError; return errors.As(err, &e) && e.Number == 1213 })
	if err != nil {
		t.Fatal(err)
	}
	job := store.JobKey{Namespace: "cronkit-soak", Name: "bench_fast"}
	if v := os.Getenv("SOAK_JOB"); v != "" {
		if v != "bench_fast" && v != "bench_lock" {
			t.Fatal("invalid SOAK_JOB")
		}
		job.Name = v
	}
	j, err := s.GetJob(ctx, job)
	if err != nil {
		t.Fatal(err)
	}
	if !j.Enabled {
		t.Fatal("soak job disabled")
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	batch := "soak-" + hex.EncodeToString(nonce[:])
	client := &http.Client{Timeout: 5 * time.Second}
	sample := func() {
		var pending, claimed int
		if e := db.QueryRowContext(ctx, "SELECT COALESCE(SUM(state='pending'),0),COALESCE(SUM(state='claimed'),0) FROM cron_triggers WHERE namespace=? AND state IN ('pending','claimed')", job.Namespace).Scan(&pending, &claimed); e != nil {
			t.Fatal(e)
		}
		t.Logf("SOAK_QUEUE pending=%d claimed=%d", pending, claimed)
		for _, port := range []int{28081, 28082} {
			req, e := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/internal/soak", port), nil)
			if e != nil {
				t.Fatal(e)
			}
			resp, e := client.Do(req)
			if e != nil {
				t.Fatal(e)
			}
			var data map[string]interface{}
			e = json.NewDecoder(resp.Body).Decode(&data)
			resp.Body.Close()
			if e != nil || resp.StatusCode != 200 || data["instance"] == nil {
				t.Fatalf("invalid resource sample port=%d status=%d err=%v", port, resp.StatusCode, e)
			}
			raw, e := json.Marshal(data)
			if e != nil {
				t.Fatal(e)
			}
			t.Logf("SOAK_SAMPLE at=%s port=%d %s", time.Now().UTC().Format(time.RFC3339Nano), port, raw)
		}
	}
	sample()
	start := time.Now()
	deadline := start.Add(duration)
	ticker := time.NewTicker(time.Second / time.Duration(rate))
	defer ticker.Stop()
	nextSample := start.Add(interval)
	accepted := 0
	ids := map[string]bool{}
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
		if !time.Now().Before(deadline) {
			break
		}
		var id [16]byte
		if _, err = rand.Read(id[:]); err != nil {
			t.Fatal(err)
		}
		key, e := store.ManualDedupKey(job, fmt.Sprintf("%s-%d", batch, accepted))
		if e != nil {
			t.Fatal(e)
		}
		tr, e := s.Enqueue(ctx, store.Trigger{ID: hex.EncodeToString(id[:]), Job: job, Type: store.Manual, DedupKey: key, ConfigVersion: j.Version, RequestedBy: batch})
		if e != nil {
			t.Fatal(e)
		}
		if tr.ID == "" || ids[tr.ID] {
			t.Fatal("duplicate or empty trigger ID")
		}
		ids[tr.ID] = true
		accepted++
		if time.Now().After(nextSample) {
			sample()
			nextSample = time.Now().Add(interval)
		}
	}
	if accepted == 0 {
		t.Fatal("no accepted triggers")
	}
	t.Logf("SOAK_ADMISSION batch=%s accepted=%d elapsed=%s actual_rate=%.2f", batch, accepted, time.Since(start), float64(accepted)/time.Since(start).Seconds())
	actualRate := float64(accepted) / time.Since(start).Seconds()
	drainStart := time.Now()
	drainDeadline := drainStart.Add(drain)
	for {
		var total, active int
		err = db.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(state IN ('pending','claimed')),0) FROM cron_triggers WHERE namespace=? AND requested_by=?", job.Namespace, batch).Scan(&total, &active)
		if err != nil || total != accepted {
			t.Fatalf("batch total=%d expected=%d err=%v", total, accepted, err)
		}
		if active == 0 {
			break
		}
		if time.Now().After(drainDeadline) {
			t.Fatalf("drain timeout active=%d", active)
		}
		time.Sleep(2 * time.Second)
	}
	t.Logf("SOAK_DRAIN elapsed=%s", time.Since(drainStart))
	rows, err := db.QueryContext(ctx, "SELECT t.id,t.state,e.state,e.instance_id,e.started_at,e.finished_at,t.created_at FROM cron_triggers t JOIN cron_executions e ON e.trigger_id=t.id WHERE t.namespace=? AND t.requested_by=?", job.Namespace, batch)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	instances := map[string]int{}
	success, skipped := 0, 0
	waits := make([]time.Duration, 0, accepted)
	attempts := make([]time.Duration, 0, accepted)
	for rows.Next() {
		var id, ts, es, instance string
		var started, created time.Time
		var finished sql.NullTime
		if err = rows.Scan(&id, &ts, &es, &instance, &started, &finished, &created); err != nil {
			t.Fatal(err)
		}
		if !ids[id] || seen[id] || ts != "completed" || (es != "success" && !(job.Name == "bench_lock" && es == "skipped")) || !finished.Valid || finished.Time.Before(started) {
			t.Fatalf("invalid execution %s %s %s", id, ts, es)
		}
		if started.Before(created) {
			t.Fatal("negative queue wait")
		}
		waits = append(waits, started.Sub(created))
		attempts = append(attempts, finished.Time.Sub(started))
		if es == "success" {
			success++
		} else {
			skipped++
		}
		seen[id] = true
		instances[instance]++
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(seen) != accepted || len(instances) != 2 {
		t.Fatalf("success=%d accepted=%d instances=%v", len(seen), accepted, instances)
	}
	rows.Close()
	sample()
	sort.Slice(waits, func(i, j int) bool { return waits[i] < waits[j] })
	sort.Slice(attempts, func(i, j int) bool { return attempts[i] < attempts[j] })
	t.Logf("SOAK_LATENCY queue_p99_ms=%.3f attempt_p99_ms=%.3f", float64(waits[(len(waits)*99+99)/100-1])/float64(time.Millisecond), float64(attempts[(len(attempts)*99+99)/100-1])/float64(time.Millisecond))
	t.Logf("SOAK_RESULT accepted=%d success=%d skipped=%d instances=%v", accepted, success, skipped, instances)
	if success == 0 || actualRate < float64(rate)*0.95 {
		t.Fatalf("admission or success gate: rate=%.2f target=%d success=%d", actualRate, rate, success)
	}
}
