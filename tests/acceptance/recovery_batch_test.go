package acceptance

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
	ms "github.com/alandtsang/cronkit/store/mysql"
	driver "github.com/go-sql-driver/mysql"
)

func TestRecoveryBatch(t *testing.T) {
	if os.Getenv("CRONKIT_RECOVERY") != "1" {
		t.Skip("opt-in")
	}
	batch := os.Getenv("RECOVERY_BATCH")
	if batch == "" {
		t.Fatal("missing RECOVERY_BATCH")
	}
	db, err := sql.Open("mysql", os.Getenv("SOAK_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	const n = 100
	job := store.JobKey{Namespace: "cronkit-soak", Name: "bench_fast"}
	switch os.Getenv("RECOVERY_PHASE") {
	case "seed":
		s, err := ms.NewWithDeadlockClassifier(db, func(err error) bool { var e *driver.MySQLError; return errors.As(err, &e) && e.Number == 1213 })
		if err != nil {
			t.Fatal(err)
		}
		j, err := s.GetJob(ctx, job)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < n; i++ {
			var id [16]byte
			if _, err = rand.Read(id[:]); err != nil {
				t.Fatal(err)
			}
			key, err := store.ManualDedupKey(job, fmt.Sprintf("%s-%d", batch, i))
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.Enqueue(ctx, store.Trigger{ID: hex.EncodeToString(id[:]), Job: job, Type: store.Manual, DedupKey: key, ConfigVersion: j.Version, RequestedBy: batch})
			if err != nil {
				t.Fatal(err)
			}
		}
		var total, pending int
		err = db.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(state='pending'),0) FROM cron_triggers WHERE namespace=? AND requested_by=?", job.Namespace, batch).Scan(&total, &pending)
		if err != nil || total != n || pending != n {
			t.Fatalf("seed total=%d pending=%d err=%v", total, pending, err)
		}
	case "verify":
		start := time.Now()
		for {
			var total, completed int
			err = db.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(state='completed'),0) FROM cron_triggers WHERE namespace=? AND requested_by=?", job.Namespace, batch).Scan(&total, &completed)
			if err != nil || total != n {
				t.Fatalf("total=%d err=%v", total, err)
			}
			if completed == n {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(time.Second):
			}
		}
		var count, distinct, success int
		err = db.QueryRowContext(ctx, "SELECT COUNT(*),COUNT(DISTINCT t.id),COALESCE(SUM(e.state='success' AND e.finished_at IS NOT NULL),0) FROM cron_triggers t JOIN cron_executions e ON t.id=e.trigger_id WHERE t.namespace=? AND t.requested_by=?", job.Namespace, batch).Scan(&count, &distinct, &success)
		if err != nil || count != n || distinct != n || success != n {
			t.Fatalf("count=%d distinct=%d success=%d err=%v", count, distinct, success, err)
		}
		t.Logf("RECOVERY_BATCH success=%d verification_elapsed=%s", success, time.Since(start))
	default:
		t.Fatal("invalid RECOVERY_PHASE")
	}
}
