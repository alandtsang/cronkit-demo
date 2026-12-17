package jobs

import (
	"context"
	"errors"
	"fmt"
	"github.com/alandtsang/cronkit"
	"log"
	"os"
	"time"
)

func Register(ctx context.Context, m *cronkit.DurableManager, instance string) error {
	work := func(name string, duration time.Duration) func(context.Context) error {
		return func(ctx context.Context) error {
			startedAt := time.Now()
			log.Printf("job=%s instance=%s event=handler_start", name, instance)
			timer := time.NewTimer(duration)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				log.Printf("job=%s instance=%s event=handler_cancelled duration=%s error=%v", name, instance, time.Since(startedAt), ctx.Err())
				return ctx.Err()
			case <-timer.C:
				log.Printf("job=%s instance=%s event=handler_success duration=%s", name, instance, time.Since(startedAt))
				return nil
			}
		}
	}
	defs := []cronkit.JobDefinition{
		{Name: "heartbeat", Schedule: "* * * * *", Timezone: "UTC", Enabled: true, Timeout: 10 * time.Second, Handler: work("heartbeat", time.Second)},
		{Name: "data_sync", Schedule: "*/2 * * * *", Timezone: "UTC", Enabled: true, Timeout: 10 * time.Second, Handler: work("data_sync", 3*time.Second)},
		{Name: "daily_report", Schedule: "0 9 * * *", Timezone: "Asia/Shanghai", Enabled: true, Timeout: 10 * time.Second, Handler: work("daily_report", 2*time.Second)},
		{Name: "retry_demo", Schedule: "0 0 1 1 *", Timezone: "UTC", Timeout: 10 * time.Second, Retry: cronkit.RetryPolicy{MaxAttempts: 3, InitialBackoff: 2 * time.Second}, Handler: func(context.Context) error { return errors.New("simulated failure") }},
		{Name: "timeout_demo", Schedule: "0 0 1 1 *", Timezone: "UTC", Timeout: 5 * time.Second, Handler: work("timeout_demo", 30*time.Second)},
		{Name: "panic_demo", Schedule: "0 0 1 1 *", Timezone: "UTC", Handler: func(context.Context) error { panic("demo panic") }},
		{Name: "long_running", Schedule: "0 0 1 1 *", Timezone: "UTC", Timeout: 90 * time.Second, Handler: work("long_running", 60*time.Second)},
		{Name: "parallel_demo", Schedule: "0 0 1 1 *", Timezone: "UTC", Timeout: 30 * time.Second, Concurrency: cronkit.Allow, Handler: work("parallel_demo", 15*time.Second)},
	}
	if os.Getenv("CRONKIT_BENCHMARK_MODE") == "1" {
		for i := 1; i < 100; i++ {
			defs = append(defs, cronkit.JobDefinition{Name: fmt.Sprintf("bench_noop_%03d", i), Schedule: "0 0 1 1 *", Timezone: "UTC", Enabled: true, Timeout: 10 * time.Second, Concurrency: cronkit.Allow, Handler: func(ctx context.Context) error { return ctx.Err() }})
		}
		for _, bench := range []struct {
			name   string
			delay  time.Duration
			policy cronkit.ConcurrencyPolicy
		}{{"bench_noop", 0, cronkit.Allow}, {"bench_fast", 10 * time.Millisecond, cronkit.Allow}, {"bench_medium", 100 * time.Millisecond, cronkit.Allow}, {"bench_lock", 10 * time.Millisecond, cronkit.Forbid}} {
			delay := bench.delay
			defs = append(defs, cronkit.JobDefinition{Name: bench.name, Schedule: "0 0 1 1 *", Timezone: "UTC", Enabled: true, Timeout: 10 * time.Second, Concurrency: bench.policy, Handler: func(ctx context.Context) error {
				if delay == 0 {
					return ctx.Err()
				}
				timer := time.NewTimer(delay)
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-timer.C:
					return nil
				}
			}})
		}
	}
	for _, d := range defs {
		if err := m.Register(ctx, d); err != nil {
			return err
		}
	}
	return nil
}
