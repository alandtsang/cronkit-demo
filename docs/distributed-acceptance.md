# Distributed acceptance

Use a disposable stack, with no concurrent manual changes or other tests.

```sh
docker compose -f compose.yaml -f compose.acceptance.yaml up -d --build
bash scripts/smoke-test.sh
bash scripts/acceptance-test.sh
bash scripts/distributed-test.sh
bash scripts/distributed-lifecycle-test.sh
bash scripts/distributed-worker-test.sh
```

The override exposes app-1 and app-2 on loopback ports 18081 and 18082, respectively. Both retain the configured mutation Origin http://localhost:8080. The suite checks online registration, 20 concurrent same-key requests across both API endpoints, shared history, contention after the initial 30-second lease TTL, overlapping Allow execution intervals and shared configuration/pause/resume. It restores changed settings on normal cleanup and retains history. Expect roughly 80–120 seconds.

Limitations: requests to separate API endpoints do not pin workers; the holder and contender may execute on the same instance. Running/finished timestamps represent claim/execution records, not precise Handler entry/exit. Skipped is not a typed lock-contention reason in the API. Shared config reads do not prove scheduler reconciliation. The lifecycle script additionally queries MySQL read-only for two nominal scheduled slots under a new config version, checks uniqueness and successful execution, observes a full minute after pause, restarts both apps and compares persisted configuration and a completed execution. It takes approximately 2–4 minutes. This demonstrates aggregate scheduler behavior, not that both schedulers independently attempted each slot. Explicit cross-worker Handler instrumentation and deterministic worker placement remain follow-up work. Do not treat this as exactly-once or failover certification.

The worker script uses an opt-in container-local acceptance-trigger command backed by Store.Enqueue and TargetInstance, not the public HTTP API. It checks exact execution instance IDs, early/late lock contention, reacquisition and Allow overlap, plus container Handler log counts. Run serially on a disposable stack; logs are not durable per-trigger events and correlation assumes no unrelated executions of these jobs. Approximately 2–3 minutes. The command is disabled unless CRONKIT_ACCEPTANCE_MODE=1 is explicitly set for that process.
