package acceptance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type distributedExecution struct {
	ID         string
	State      string
	InstanceID string     `json:"instance_id"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

func distributedRow(t *testing.T, s suite, id string) distributedExecution {
	t.Helper()
	var p struct{ Items []distributedExecution }
	s.call(t, "viewer", "GET", "/executions?trigger_id="+id, nil, "", "", 200, &p)
	if len(p.Items) > 1 {
		t.Fatalf("duplicate attempts: %+v", p.Items)
	}
	if len(p.Items) == 1 {
		return p.Items[0]
	}
	return distributedExecution{}
}

func awaitDistributed(t *testing.T, s suite, id, state string, timeout time.Duration) distributedExecution {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		e := distributedRow(t, s, id)
		if e.State == state {
			return e
		}
		if e.FinishedAt != nil {
			t.Fatalf("trigger %s: unexpected terminal state %+v", id, e)
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("trigger %s did not reach %s", id, state)
	return distributedExecution{}
}

func TestDistributed(t *testing.T) {
	if os.Getenv("CRONKIT_DISTRIBUTED") != "1" {
		t.Skip("requires disposable two-instance acceptance stack")
	}
	passwords := map[string]string{}
	for _, role := range []string{"admin", "operator", "viewer"} {
		passwords[role] = os.Getenv(strings.ToUpper(role) + "_PASSWORD")
		if passwords[role] == "" {
			t.Fatalf("missing %s password", role)
		}
	}
	a := suite{base: "http://localhost:18081/cron/api/v1", client: &http.Client{Timeout: 10 * time.Second}, passwords: passwords}
	b := a
	b.base = "http://localhost:18082/cron/api/v1"
	key := fmt.Sprintf("distributed-%d", time.Now().UnixNano())
	t.Run("instances", func(t *testing.T) {
		for _, s := range []suite{a, b} {
			var p struct {
				Items []struct {
					ID      string
					Offline bool
					State   string
					Jobs    []string
				}
			}
			s.call(t, "viewer", "GET", "/instances", nil, "", "", 200, &p)
			seen := map[string]bool{}
			for _, i := range p.Items {
				if !i.Offline && i.State == "online" && len(i.Jobs) == 8 {
					for _, prefix := range []string{"app-1-", "app-2-"} {
						if strings.HasPrefix(i.ID, prefix) {
							seen[prefix] = true
						}
					}
				}
			}
			if len(seen) != 2 {
				t.Fatalf("expected two online instances: %+v", p.Items)
			}
		}
	})
	t.Run("concurrent_idempotency", func(t *testing.T) {
		const n = 20
		type result struct {
			id  string
			err error
		}
		results := make(chan result, n)
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			s := a
			if i%2 == 1 {
				s = b
			}
			wg.Add(1)
			go func(s suite) {
				defer wg.Done()
				req, err := http.NewRequest("POST", s.base+"/jobs/daily_report/trigger", nil)
				if err != nil {
					results <- result{err: err}
					return
				}
				req.SetBasicAuth("operator", passwords["operator"])
				req.Header.Set("Origin", "http://localhost:8080")
				req.Header.Set("Idempotency-Key", key+"-same")
				resp, err := s.client.Do(req)
				if err != nil {
					results <- result{err: err}
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != 202 {
					results <- result{err: fmt.Errorf("status %d", resp.StatusCode)}
					return
				}
				var v struct {
					ID string `json:"trigger_id"`
				}
				err = json.NewDecoder(resp.Body).Decode(&v)
				results <- result{id: v.ID, err: err}
			}(s)
		}
		wg.Wait()
		close(results)
		id := ""
		for r := range results {
			if r.err != nil || r.id == "" {
				t.Fatalf("trigger: %+v", r)
			}
			if id == "" {
				id = r.id
			}
			if id != r.id {
				t.Fatal("different trigger IDs")
			}
		}
		e := awaitDistributed(t, a, id, "success", 30*time.Second)
		other := distributedRow(t, b, id)
		if e.ID != other.ID || other.State != "success" || e.InstanceID != other.InstanceID {
			t.Fatalf("history mismatch: %+v %+v", e, other)
		}
	})
	t.Run("lease_renewal", func(t *testing.T) {
		name := "long_running"
		original := a.get(t, name)
		if !original.Enabled {
			a.action(t, name, "resume", 200)
			t.Cleanup(func() { a.action(t, name, "pause", 200) })
		}
		id := a.trigger(t, name, key+"-long", 202)
		start := awaitDistributed(t, a, id, "running", 20*time.Second)
		// Running is recorded at claim, not handler entry. Allow acquisition time.
		time.Sleep(35 * time.Second)
		if e := distributedRow(t, b, id); e.State != "running" {
			t.Fatalf("first task no longer running: %+v", e)
		}
		second := b.trigger(t, name, key+"-contender", 202)
		if second == id {
			t.Fatal("distinct keys returned same trigger")
		}
		skipped := awaitDistributed(t, b, second, "skipped", 15*time.Second)
		if skipped.FinishedAt == nil {
			t.Fatal("missing completion")
		}
		first := awaitDistributed(t, a, id, "success", 45*time.Second)
		if first.FinishedAt == nil || !skipped.StartedAt.Before(*first.FinishedAt) || skipped.StartedAt.Sub(start.StartedAt) < 30*time.Second {
			t.Fatalf("invalid contention window: %+v %+v", first, skipped)
		}
		t.Logf("holder=%s contender=%s", first.InstanceID, skipped.InstanceID)
	})
	t.Run("allow_overlap", func(t *testing.T) {
		name := "parallel_demo"
		if !a.get(t, name).Enabled {
			a.action(t, name, "resume", 200)
			t.Cleanup(func() { a.action(t, name, "pause", 200) })
		}
		id1 := a.trigger(t, name, key+"-allow1", 202)
		awaitDistributed(t, a, id1, "running", 15*time.Second)
		id2 := b.trigger(t, name, key+"-allow2", 202)
		e1 := awaitDistributed(t, a, id1, "success", 40*time.Second)
		e2 := awaitDistributed(t, b, id2, "success", 40*time.Second)
		if e1.FinishedAt == nil || e2.FinishedAt == nil || !e1.StartedAt.Before(*e2.FinishedAt) || !e2.StartedAt.Before(*e1.FinishedAt) {
			t.Fatalf("no execution overlap: %+v %+v", e1, e2)
		}
	})
	t.Run("shared_config", func(t *testing.T) {
		name := "daily_report"
		old := a.get(t, name)
		t.Cleanup(func() {
			j := a.get(t, name)
			a.patch(t, name, map[string]interface{}{"expected_version": j.Version, "schedule": old.Schedule, "timezone": old.Timezone, "enabled": old.Enabled}, 200)
		})
		j := a.patch(t, name, map[string]interface{}{"expected_version": old.Version, "schedule": "0 0 1 1 *", "timezone": "UTC", "enabled": false}, 200)
		if got := b.get(t, name); got != j {
			t.Fatalf("shared config mismatch: %+v %+v", j, got)
		}
		b.trigger(t, name, key+"-paused", 409)
		b.action(t, name, "resume", 200)
		if !a.get(t, name).Enabled {
			t.Fatal("resume not visible")
		}
	})
}
