# Distributed acceptance

Use a disposable stack, with no concurrent manual changes or other tests.

```sh
docker compose -f compose.yaml -f compose.acceptance.yaml up -d --build
bash scripts/smoke-test.sh
bash scripts/acceptance-test.sh
bash scripts/distributed-test.sh
```

The override exposes app-1 and app-2 on loopback ports 18081 and 18082, respectively. Both retain the configured mutation Origin http://localhost:8080. The suite checks online registration, 20 concurrent same-key requests across both API endpoints, shared history, contention after the initial 30-second lease TTL, overlapping Allow execution intervals and shared configuration/pause/resume. It restores changed settings on normal cleanup and retains history. Expect roughly 80–120 seconds.

Limitations: requests to separate API endpoints do not pin workers; the holder and contender may execute on the same instance. Running/finished timestamps represent claim/execution records, not precise Handler entry/exit. Skipped is not a typed lock-contention reason in the API. Shared config reads do not prove scheduler reconciliation. Scheduled-slot deduplication, scheduler pause/reconcile, restart persistence and explicit cross-worker Handler instrumentation remain follow-up work. Do not treat this as exactly-once or failover certification.
