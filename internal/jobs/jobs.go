package jobs

import (
	"context"
	"errors"
	"github.com/alandtsang/cronkit"
	"log"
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
	for _, d := range defs {
		if err := m.Register(ctx, d); err != nil {
			return err
		}
	}
	return nil
}
