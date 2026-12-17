package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/alandtsang/cronkit"
	"github.com/alandtsang/cronkit-demo/internal/jobs"
	"github.com/alandtsang/cronkit-demo/internal/server"
	rl "github.com/alandtsang/cronkit/locker/redis"
	"github.com/alandtsang/cronkit/store"
	ms "github.com/alandtsang/cronkit/store/mysql"
	driver "github.com/go-sql-driver/mysql"
	redis "github.com/redis/go-redis/v9"
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := sql.Open("mysql", os.Getenv("MYSQL_DSN"))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	startup, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if err = db.PingContext(startup); err != nil {
		return err
	}
	if len(os.Args) > 1 {
		if os.Args[1] == "migrate" {
			return ms.Migrate(startup, db)
		}
		if os.Args[1] == "acceptance-trigger" && os.Getenv("CRONKIT_ACCEPTANCE_MODE") == "1" && len(os.Args) == 5 {
			s, err := ms.NewWithDeadlockClassifier(db, func(err error) bool { var e *driver.MySQLError; return errors.As(err, &e) && e.Number == 1213 })
			if err != nil {
				return err
			}
			job := store.JobKey{Namespace: env("CRONKIT_NAMESPACE", "cronkit-demo"), Name: os.Args[2]}
			j, err := s.GetJob(startup, job)
			if err != nil {
				return err
			}
			key, err := store.ManualDedupKey(job, os.Args[4])
			if err != nil {
				return err
			}
			var id [16]byte
			if _, err := rand.Read(id[:]); err != nil {
				return err
			}
			tr, err := s.Enqueue(startup, store.Trigger{ID: hex.EncodeToString(id[:]), Job: job, Type: store.Manual, DedupKey: key, ConfigVersion: j.Version, TargetInstance: os.Args[3], RequestedBy: "acceptance"})
			if err != nil {
				return err
			}
			fmt.Println(tr.ID)
			return nil
		}
		return fmt.Errorf("unknown command %s", os.Args[1])
	}
	creds := server.Credentials{"admin": os.Getenv("ADMIN_PASSWORD"), "operator": os.Getenv("OPERATOR_PASSWORD"), "viewer": os.Getenv("VIEWER_PASSWORD")}
	for u, p := range creds {
		if p == "" {
			return fmt.Errorf("missing password for %s", u)
		}
	}
	client := redis.NewClient(&redis.Options{Addr: env("REDIS_ADDR", "localhost:6379")})
	defer client.Close()
	if err = client.Ping(startup).Err(); err != nil {
		return err
	}
	s, err := ms.NewWithDeadlockClassifier(db, func(err error) bool { var e *driver.MySQLError; return errors.As(err, &e) && e.Number == 1213 })
	if err != nil {
		return err
	}
	ns := env("CRONKIT_NAMESPACE", "cronkit-demo")
	l, err := rl.New(client, "cronkit:"+ns+":")
	if err != nil {
		return err
	}
	var id [16]byte
	if _, err = rand.Read(id[:]); err != nil {
		return err
	}
	instance := env("INSTANCE_NAME", "local") + "-" + hex.EncodeToString(id[:])
	workers := 4
	if os.Getenv("CRONKIT_BENCHMARK_MODE") == "1" {
		workers, err = strconv.Atoi(env("BENCHMARK_WORKERS", "4"))
		if err != nil || workers < 1 || workers > 16 {
			return fmt.Errorf("invalid BENCHMARK_WORKERS")
		}
	}
	m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: ns, InstanceID: instance, Workers: workers, LeaseTTL: 30 * time.Second, OnError: func(e error) { log.Printf("cronkit: %v", e) }})
	if err != nil {
		return err
	}
	if err = jobs.Register(startup, m, instance); err != nil {
		return err
	}
	h, err := server.New(m, db, ns, env("TRUSTED_ORIGIN", "http://localhost:8080"), creds)
	if err != nil {
		return err
	}
	if err = m.Start(ctx); err != nil {
		return err
	}
	if os.Getenv("CRONKIT_SOAK_MODE") == "1" {
		mux := http.NewServeMux()
		mux.Handle("/", h)
		mux.HandleFunc("/internal/soak", func(w http.ResponseWriter, req *http.Request) {
			if req.Method != http.MethodGet {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			var mem runtime.MemStats
			runtime.ReadMemStats(&mem)
			var rss uint64
			if raw, e := os.ReadFile("/proc/self/statm"); e == nil {
				var pages uint64
				if _, e = fmt.Sscan(string(raw), &pages, &rss); e == nil {
					rss *= uint64(os.Getpagesize())
				} else {
					rss = 0
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"instance": instance, "rss_bytes": rss, "heap_alloc": mem.HeapAlloc, "heap_inuse": mem.HeapInuse, "sys": mem.Sys, "num_gc": mem.NumGC, "last_gc": mem.LastGC, "next_gc": mem.NextGC, "goroutines": runtime.NumGoroutine(), "mysql": db.Stats(), "redis": client.PoolStats()})
		})
		h = mux
	}
	srv := &http.Server{Addr: env("HTTP_ADDR", ":8080"), Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	errs := make(chan error, 1)
	go func() { errs <- srv.ListenAndServe() }()
	log.Printf("instance=%s listening %s", instance, srv.Addr)
	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-errs:
		stop()
	}
	shutdown, c := context.WithTimeout(context.Background(), 35*time.Second)
	defer c()
	httpErr := srv.Shutdown(shutdown)
	managerErr := m.Shutdown(shutdown)
	if managerErr != nil {
		log.Printf("manager shutdown: %v", managerErr)
		os.Exit(1)
	}
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	return httpErr
}
