package acceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"testing"
	"time"
)

type job struct {
	Name     string
	Schedule string
	Timezone string
	Enabled  bool
	Version  string
}
type execution struct {
	ID         string
	TriggerID  string `json:"trigger_id"`
	JobName    string `json:"job_name"`
	Attempt    int
	State      string
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Error      string
}
type page struct {
	Items []execution
	Next  string
}
type suite struct {
	base      string
	client    *http.Client
	passwords map[string]string
}

func (s suite) call(t *testing.T, role, method, path string, body interface{}, key, origin string, status int, out interface{}) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, s.base+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if role != "" {
		req.SetBasicAuth(role, s.passwords[role])
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	res, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		t.Fatalf("%s %s: status %d want %d: %s", method, path, res.StatusCode, status, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatal(err)
		}
	}
}
func (s suite) get(t *testing.T, name string) job {
	t.Helper()
	var j job
	s.call(t, "admin", "GET", "/jobs/"+name, nil, "", "", 200, &j)
	return j
}
func (s suite) patch(t *testing.T, name string, fields map[string]interface{}, status int) job {
	t.Helper()
	var j job
	s.call(t, "admin", "PATCH", "/jobs/"+name, fields, "", "http://localhost:8080", status, &j)
	return j
}
func (s suite) action(t *testing.T, name, action string, status int) {
	t.Helper()
	s.call(t, "operator", "POST", "/jobs/"+name+"/"+action, nil, "", "http://localhost:8080", status, nil)
}
func (s suite) trigger(t *testing.T, name, key string, status int) string {
	t.Helper()
	var tr struct {
		ID string `json:"trigger_id"`
	}
	s.call(t, "operator", "POST", "/jobs/"+name+"/trigger", nil, key, "http://localhost:8080", status, &tr)
	if status == 202 && tr.ID == "" {
		t.Fatal("empty trigger ID")
	}
	return tr.ID
}
func (s suite) history(t *testing.T, id string) page {
	t.Helper()
	var p page
	s.call(t, "viewer", "GET", "/executions?trigger_id="+url.QueryEscape(id), nil, "", "", 200, &p)
	return p
}
func (s suite) wait(t *testing.T, id string, count int, state string) []execution {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		p := s.history(t, id)
		if len(p.Items) > count {
			t.Fatalf("unexpected attempts: %+v", p.Items)
		}
		if len(p.Items) == count {
			sort.Slice(p.Items, func(i, j int) bool { return p.Items[i].Attempt < p.Items[j].Attempt })
			ready := true
			for i, e := range p.Items {
				if e.Attempt != i+1 || e.TriggerID != id || e.ID == "" {
					t.Fatalf("bad execution: %+v", e)
				}
				if e.FinishedAt == nil {
					ready = false
					break
				}
				if e.State != state {
					t.Fatalf("state %s want %s: %+v", e.State, state, e)
				}
			}
			if ready {
				return p.Items
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s: %+v", id, s.history(t, id))
	return nil
}
func TestFunctional(t *testing.T) {
	if os.Getenv("CRONKIT_ACCEPTANCE") != "1" {
		t.Skip("set CRONKIT_ACCEPTANCE=1 against a disposable demo")
	}
	s := suite{base: "http://localhost:8080/cron/api/v1", client: &http.Client{Timeout: 10 * time.Second}, passwords: map[string]string{}}
	for _, r := range []string{"admin", "operator", "viewer"} {
		s.passwords[r] = os.Getenv(strings.ToUpper(r) + "_PASSWORD")
		if s.passwords[r] == "" {
			t.Fatalf("missing %s password", r)
		}
	}
	key := fmt.Sprintf("acceptance-%d", time.Now().UnixNano())
	t.Run("jobs_and_auth", func(t *testing.T) {
		var p struct{ Items []job }
		s.call(t, "", "GET", "/jobs", nil, "", "", 401, nil)
		s.call(t, "viewer", "GET", "/jobs", nil, "", "", 200, &p)
		if len(p.Items) != 8 {
			t.Fatalf("jobs: %+v", p.Items)
		}
		for _, n := range []string{"heartbeat", "data_sync", "daily_report", "retry_demo", "timeout_demo", "panic_demo", "long_running", "parallel_demo"} {
			if s.get(t, n).Name != n {
				t.Fatal(n)
			}
		}
		s.call(t, "admin", "GET", "/jobs/missing-job", nil, "", "", 404, nil)
		s.call(t, "viewer", "POST", "/jobs/daily_report/trigger", nil, key, "http://localhost:8080", 403, nil)
		s.call(t, "operator", "POST", "/jobs/daily_report/trigger", nil, key, "", 403, nil)
		s.call(t, "operator", "PATCH", "/jobs/daily_report", map[string]interface{}{"enabled": false}, "", "http://localhost:8080", 403, nil)
		s.call(t, "viewer", "GET", "/audit-logs", nil, "", "", 403, nil)
	})
	t.Run("configuration_and_trigger", func(t *testing.T) {
		name := "daily_report"
		original := s.get(t, name)
		t.Cleanup(func() {
			j := s.get(t, name)
			s.patch(t, name, map[string]interface{}{"expected_version": j.Version, "schedule": original.Schedule, "timezone": original.Timezone, "enabled": original.Enabled}, 200)
		})
		s.action(t, name, "pause", 200)
		if s.get(t, name).Enabled {
			t.Fatal("pause not persisted")
		}
		s.trigger(t, name, key+"-paused", 409)
		s.action(t, name, "resume", 200)
		j := s.get(t, name)
		if !j.Enabled {
			t.Fatal("resume not persisted")
		}
		next := s.patch(t, name, map[string]interface{}{"expected_version": j.Version, "schedule": "0 0 1 1 *", "timezone": "UTC"}, 200)
		if next.Version == j.Version || next.Timezone != "UTC" || next.Schedule != "0 0 1 1 *" {
			t.Fatalf("patch: %+v", next)
		}
		s.patch(t, name, map[string]interface{}{"expected_version": j.Version, "enabled": false}, 409)
		s.patch(t, name, map[string]interface{}{"expected_version": next.Version, "schedule": "invalid"}, 400)
		id := s.trigger(t, name, key+"-manual", 202)
		if s.trigger(t, name, key+"-manual", 202) != id {
			t.Fatal("idempotency mismatch")
		}
		e := s.wait(t, id, 1, "success")[0]
		var detail execution
		s.call(t, "viewer", "GET", "/executions/"+e.ID, nil, "", "", 200, &detail)
		if detail.ID != e.ID || detail.JobName != name {
			t.Fatalf("detail: %+v", detail)
		}
		var p page
		s.call(t, "viewer", "GET", "/jobs/"+name+"/executions?trigger_id="+url.QueryEscape(id), nil, "", "", 200, &p)
		if len(p.Items) != 1 || p.Items[0].ID != e.ID {
			t.Fatalf("history: %+v", p)
		}
	})
	t.Run("preview", func(t *testing.T) {
		var p struct {
			Items    []time.Time
			Complete bool
		}
		s.call(t, "viewer", "POST", "/schedules/preview", map[string]interface{}{"schedule": "0 9 * * *", "timezone": "Asia/Shanghai", "from": "2026-01-01T00:00:00Z", "count": 2}, "", "", 200, &p)
		if !p.Complete || len(p.Items) != 2 || p.Items[0].Format(time.RFC3339) != "2026-01-01T01:00:00Z" || p.Items[1].Sub(p.Items[0]) != 24*time.Hour {
			t.Fatalf("preview: %+v", p)
		}
	})
	for _, tc := range []struct {
		name, state string
		count       int
	}{{"retry_demo", "failed", 3}, {"timeout_demo", "timeout", 1}, {"panic_demo", "failed", 1}} {
		t.Run(tc.name, func(t *testing.T) {
			j := s.get(t, tc.name)
			if !j.Enabled {
				s.action(t, tc.name, "resume", 200)
				t.Cleanup(func() { s.action(t, tc.name, "pause", 200) })
			}
			id := s.trigger(t, tc.name, key+"-"+tc.name, 202)
			rows := s.wait(t, id, tc.count, tc.state)
			for _, e := range rows {
				if e.Error != "execution error recorded" {
					t.Fatalf("error not redacted: %+v", e)
				}
			}
			if tc.count == 3 {
				for i := 1; i < len(rows); i++ {
					if rows[i].StartedAt.Before(rows[i-1].FinishedAt.Add(time.Second)) {
						t.Fatal("retry backoff too short")
					}
				}
			}
		})
	}
	t.Run("worker_survives_and_observability", func(t *testing.T) {
		id := s.trigger(t, "daily_report", key+"-after-panic", 202)
		s.wait(t, id, 1, "success")
		var p page
		s.call(t, "viewer", "GET", "/executions?limit=1", nil, "", "", 200, &p)
		if len(p.Items) != 1 || p.Next == "" {
			t.Fatalf("pagination: %+v", p)
		}
		var next page
		s.call(t, "viewer", "GET", "/executions?limit=1&after="+url.QueryEscape(p.Next), nil, "", "", 200, &next)
		if len(next.Items) != 1 || next.Items[0].ID == p.Items[0].ID {
			t.Fatalf("next page: %+v", next)
		}
		s.call(t, "viewer", "GET", "/executions?namespace=other", nil, "", "", 400, nil)
		var audit struct {
			Items []struct {
				RequestID string `json:"request_id"`
				Actor     string
				Outcome   string
				JobName   string `json:"job_name"`
			}
		}
		s.call(t, "admin", "GET", "/audit-logs?limit=100", nil, "", "", 200, &audit)
		pairs := map[string]map[string]bool{}
		for _, a := range audit.Items {
			if a.Actor == "operator" && a.JobName == "daily_report" && a.RequestID != "" {
				if pairs[a.RequestID] == nil {
					pairs[a.RequestID] = map[string]bool{}
				}
				pairs[a.RequestID][a.Outcome] = true
			}
		}
		found := false
		for _, v := range pairs {
			if v["attempted"] && v["accepted"] {
				found = true
			}
		}
		if !found {
			t.Fatal("missing audit pair")
		}
		var d struct {
			Jobs      int
			Instances int
			Attempts  map[string]int
		}
		s.call(t, "viewer", "GET", "/dashboard", nil, "", "", 200, &d)
		if d.Jobs != 8 || d.Instances < 2 || d.Attempts["success"] < 1 {
			t.Fatalf("dashboard: %+v", d)
		}
		s.call(t, "viewer", "GET", "/metrics", nil, "", "", 200, nil)
	})
}
