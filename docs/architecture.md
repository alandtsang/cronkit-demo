# Architecture

## Deployment

Nginx publishes only 127.0.0.1:8080 and forwards to two Go application instances. MySQL 8.0 stores persistent configuration, triggers, executions and instance state; Redis 7 provides distributed job leases. The one-shot migrate service must finish before applications start. The normal stack uses namespace cronkit-demo. Benchmark and soak modes use separate namespaces; the soak project also has its own volume and loopback ports.

## Integration

The application registers business handlers with CronKit v0.3.0 DurableManager, then starts scheduler and workers. The embedded management UI and HTTP API are mounted at /cron/. The host supplies Basic Auth, roles and exact Origin checks for mutations. The SDK handles scheduling and execution; the demo supplies simulated handlers and infrastructure wiring.

## Lifecycle

1. A scheduled slot or manual request creates a durable trigger, deduplicated by the relevant key.
2. A worker claims a pending trigger and creates an execution record.
3. The worker checks configuration and, for Forbid, acquires the job lease. Contention may produce skipped.
4. The handler runs with a cancellable context. Completion records a terminal state; configured retry may create another attempt.
5. Lease loss or worker failure can lead to lost recovery. A new trigger is not equivalent to replaying arbitrary external side effects.

Persisted configuration overrides defaults. Instance identities change on process restart. Claim and job leases serve different purposes. No exactly-once guarantee.

## Source map

- cmd/demo/main.go: wiring, migration, startup/shutdown and opt-in diagnostics.
- internal/jobs/jobs.go: simulated handlers.
- internal/server/server.go: authentication and management mount.
- compose.yaml and deploy/nginx/nginx.conf: topology.
- tests/acceptance and scripts: opt-in acceptance harnesses.
