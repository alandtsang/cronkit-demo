# Stability acceptance phase 1

Run bash scripts/soak-test.sh (default 1h, 10 triggers/s, two instances with four workers each). CI uses 30s. SOAK_DURATION=8h or 24h, SOAK_SAMPLE_INTERVAL=10s, SOAK_DRAIN_TIMEOUT=5m. Dedicated Compose project cronkit-soak, namespace cronkit-soak, loopback ports 23306/28081/28082, separate persistent volume. Do not run multiple soak scripts concurrently. Cleanup stops project but retains history. Do not expose the opt-in diagnostic endpoint publicly.

ST01: serial paced Store.Enqueue of bench_fast, unique batch and IDs, actual admission rate reported (not guaranteed target), drain and verify exactly one successful execution record per accepted trigger, both instances participate. No exactly-once guarantee. Resource sampling pauses admission briefly.

ST02–04: per-instance Go HeapAlloc, HeapInuse, Sys, NumGC, goroutines, database/sql Stats and Redis PoolStats sampled as JSON in logs. Sys is not RSS. Phase 1 collects evidence, not automated leak thresholds; inspect trends after warmup. Container RSS and server-side connection sampling and automated trend analysis remain follow-up. Allow workload does not exercise per-task Redis locks. No fault injection in phase 1.

Artifacts: soak-results/<run>/soak.log, containers.log, cleanup.log, result.txt. CI smoke validates harness, not long-duration stability. Retained data can affect subsequent runs. Review logs before sharing.

## Phase 1 supplement

SOAK_JOB=bench_fast (default) or bench_lock. Forbid accepts success/skipped with at least one success; no handler-overlap proof. Admission must reach 95% of target. Queue samples cover active namespace, final latency percentiles cover batch. RSS from Linux statm (zero if unavailable); Docker stats and server connection metrics in resources.log. report.json and report.md summarize samples and warnings. Heap floor is a sampled proxy, not guaranteed post-GC heap; no forced GC. Resource warnings are advisory. Container CPU/memory raw samples retained, not aggregated yet. Default drain timeout remains 5m; use SOAK_DRAIN_TIMEOUT=60s for formal phase 1. Sampling overhead may affect admission. No fault injection yet.

Local initial baseline (user-provided results): 30s 295/295, 5m 2969/2969, final goroutines 21 each, MySQL open 6 each, no pool waits. Redis Allow coverage limited.
