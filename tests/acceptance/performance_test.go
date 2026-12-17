package acceptance

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"
	"testing"
	"time"
)

type perfSample struct {
	id      string
	elapsed time.Duration
	err     error
}

func perfInt(t *testing.T, name string, fallback, max int) int {
	t.Helper()
	if os.Getenv(name) == "" {
		return fallback
	}
	n, err := strconv.Atoi(os.Getenv(name))
	if err != nil || n < 1 || n > max {
		t.Fatalf("%s must be between 1 and %d", name, max)
	}
	return n
}

func perfRequest(client *http.Client, method, path, role, password, key string) (string, error) {
	req, err := http.NewRequest(method, "http://localhost:8080/cron/api/v1"+path, nil)
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(role, password)
	if key != "" {
		req.Header.Set("Origin", "http://localhost:8080")
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return "", err
	}
	want := 200
	if method == "POST" {
		want = 202
	}
	if res.StatusCode != want {
		return "", fmt.Errorf("HTTP %d want %d: %s", res.StatusCode, want, data)
	}
	if method == "POST" {
		var tr struct {
			ID string `json:"trigger_id"`
		}
		if err := json.Unmarshal(data, &tr); err != nil {
			return "", err
		}
		if tr.ID == "" {
			return "", fmt.Errorf("empty trigger ID")
		}
		return tr.ID, nil
	}
	if !json.Valid(data) {
		return "", fmt.Errorf("invalid JSON")
	}
	return "", nil
}

func perfBurst(n, concurrency int, fn func(int) (string, error)) ([]perfSample, time.Duration) {
	out := make([]perfSample, n)
	work := make(chan int)
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range work {
				at := time.Now()
				id, err := fn(j)
				out[j] = perfSample{id: id, elapsed: time.Since(at), err: err}
			}
		}()
	}
	for i := 0; i < n; i++ {
		work <- i
	}
	close(work)
	wg.Wait()
	return out, time.Since(start)
}

func perfReport(t *testing.T, name string, samples []perfSample, wall time.Duration) {
	t.Helper()
	var lat []time.Duration
	failures := 0
	for _, s := range samples {
		if s.err != nil {
			failures++
			if failures <= 5 {
				t.Log(s.err)
			}
			continue
		}
		lat = append(lat, s.elapsed)
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	if len(lat) > 0 {
		p := func(q int) time.Duration { return lat[(len(lat)*q+99)/100-1] }
		t.Logf("PERF %s requests=%d errors=%d wall=%s successful_rps=%.2f p50=%s p95=%s p99=%s max=%s", name, len(samples), failures, wall, float64(len(lat))/wall.Seconds(), p(50), p(95), p(99), lat[len(lat)-1])
	}
	if failures != 0 {
		t.Fatalf("%s: %d failed requests", name, failures)
	}
}

func TestPerformance(t *testing.T) {
	if os.Getenv("CRONKIT_PERFORMANCE") != "1" {
		t.Skip("opt-in disposable demo performance test")
	}
	n := perfInt(t, "PERF_REQUESTS", 100, 1000)
	c := perfInt(t, "PERF_CONCURRENCY", 10, 100)
	client := &http.Client{Timeout: 15 * time.Second}
	defer client.CloseIdleConnections()
	s := suite{base: "http://localhost:8080/cron/api/v1", client: client, passwords: map[string]string{}}
	for _, role := range []string{"admin", "operator", "viewer"} {
		switch role {
		case "admin":
			s.passwords[role] = os.Getenv("ADMIN_PASSWORD")
		case "operator":
			s.passwords[role] = os.Getenv("OPERATOR_PASSWORD")
		case "viewer":
			s.passwords[role] = os.Getenv("VIEWER_PASSWORD")
		}
		if s.passwords[role] == "" {
			t.Fatal("missing password for " + role)
		}
	}
	key := fmt.Sprintf("perf-%d", time.Now().UnixNano())
	// Warm up the read endpoint before measuring.
	for i := 0; i < 5; i++ {
		if _, err := perfRequest(client, "GET", "/jobs", "viewer", s.passwords["viewer"], ""); err != nil {
			t.Fatal(err)
		}
	}
	samples, wall := perfBurst(n, c, func(i int) (string, error) {
		return perfRequest(client, "GET", "/jobs", "viewer", s.passwords["viewer"], "")
	})
	perfReport(t, "jobs_read", samples, wall)
	// Repeated key measures audited HTTP admission, not unique job throughput.
	samples, wall = perfBurst(n, c, func(i int) (string, error) {
		return perfRequest(client, "POST", "/jobs/daily_report/trigger", "operator", s.passwords["operator"], key)
	})
	perfReport(t, "idempotent_trigger", samples, wall)
	id := samples[0].id
	for _, sample := range samples {
		if sample.id != id {
			t.Fatal("idempotency mismatch")
		}
	}
	s.wait(t, id, 1, "success")
	t.Log("PERF correctness: one trigger and one successful execution")
}
