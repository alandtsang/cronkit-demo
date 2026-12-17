package acceptance

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"testing"
	"time"
)

func TestHistoryGrowth(t *testing.T) {
	if os.Getenv("CRONKIT_HISTORY") != "1" {
		t.Skip("opt-in")
	}
	db, err := sql.Open("mysql", os.Getenv("SOAK_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	snapshot := func() map[string]int64 {
		m := map[string]int64{}
		for _, table := range []string{"cron_triggers", "cron_executions", "cron_instances"} {
			var n int64
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE namespace=?", "cronkit-soak").Scan(&n); err != nil {
				t.Fatal(err)
			}
			m[table] = n
		}
		return m
	}
	before := snapshot()
	s := suite{base: "http://127.0.0.1:28081/cron/api/v1", client: &http.Client{Timeout: 10 * time.Second}, passwords: map[string]string{"viewer": os.Getenv("VIEWER_PASSWORD"), "operator": os.Getenv("OPERATOR_PASSWORD")}}
	batch := fmt.Sprintf("history-%d", time.Now().UnixNano())
	ids := map[string]bool{}
	for i := 0; i < 100; i++ {
		id := s.trigger(t, "bench_fast", fmt.Sprintf("%s-%d", batch, i), 202)
		if ids[id] {
			t.Fatal("duplicate trigger")
		}
		ids[id] = true
	}
	// Poll only this batch by its exact trigger IDs; existing history is untouched.
	for id := range ids {
		s.wait(t, id, 1, "success")
	}
	after := snapshot()
	if after["cron_triggers"]-before["cron_triggers"] < 100 || after["cron_executions"]-before["cron_executions"] < 100 {
		t.Fatal("history did not grow")
	}
	seen := map[string]bool{}
	cursor := ""
	var lat []float64
	for i := 0; i < 5; i++ {
		path := "/executions?job_name=bench_fast&limit=20"
		if cursor != "" {
			path += "&after=" + url.QueryEscape(cursor)
		}
		start := time.Now()
		var p page
		s.call(t, "viewer", "GET", path, nil, "", "", 200, &p)
		lat = append(lat, float64(time.Since(start))/float64(time.Millisecond))
		if len(p.Items) != 20 {
			t.Fatalf("short page %d: %d", i, len(p.Items))
		}
		for _, e := range p.Items {
			if e.ID == "" || seen[e.ID] || e.JobName != "bench_fast" {
				t.Fatalf("invalid page row: %+v", e)
			}
			seen[e.ID] = true
		}
		if i < 4 && (p.Next == "" || p.Next == cursor) {
			t.Fatal("missing or repeated cursor")
		}
		cursor = p.Next
	}
	sort.Float64s(lat)
	rows, err := db.QueryContext(ctx, "SELECT TABLE_NAME,COALESCE(DATA_LENGTH,0),COALESCE(INDEX_LENGTH,0) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME IN ('cron_triggers','cron_executions','cron_instances')")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	sizes := map[string]map[string]int64{}
	for rows.Next() {
		var name string
		var data, index int64
		if err := rows.Scan(&name, &data, &index); err != nil {
			t.Fatal(err)
		}
		sizes[name] = map[string]int64{"data_bytes": data, "index_bytes": index}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(sizes) != 3 {
		t.Fatal("missing table sizes")
	}
	report := map[string]interface{}{"before": before, "after": after, "new_success": len(ids), "unique_page_rows": len(seen), "page_latency_ms": lat, "page_max_ms": lat[len(lat)-1], "table_sizes_estimate": sizes}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("HISTORY_REPORT"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("HISTORY_RESULT %s", raw)
}
