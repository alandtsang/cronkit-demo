# Stability acceptance phase 1

Run bash scripts/soak-test.sh (default 1h, 10 triggers/s, two instances with four workers each). CI uses 30s. SOAK_DURATION=8h or 24h, SOAK_SAMPLE_INTERVAL=10s, SOAK_DRAIN_TIMEOUT=5m. Dedicated Compose project cronkit-soak, namespace cronkit-soak, loopback ports 23306/28081/28082, separate persistent volume. Do not run multiple soak scripts concurrently. Cleanup stops project but retains history. Do not expose the opt-in diagnostic endpoint publicly.

ST01: serial paced Store.Enqueue of bench_fast, unique batch and IDs, actual admission rate reported (not guaranteed target), drain and verify exactly one successful execution record per accepted trigger, both instances participate. No exactly-once guarantee. Resource sampling pauses admission briefly.

ST02–04: per-instance Go HeapAlloc, HeapInuse, Sys, NumGC, goroutines, database/sql Stats and Redis PoolStats sampled as JSON in logs. Sys is not RSS. Phase 1 collects evidence, not automated leak thresholds; inspect trends after warmup. Container RSS and server-side connection sampling and automated trend analysis remain follow-up. Allow workload does not exercise per-task Redis locks. No fault injection in phase 1.

Artifacts: soak-results/<run>/soak.log, containers.log, cleanup.log, result.txt. CI smoke validates harness, not long-duration stability. Retained data can affect subsequent runs. Review logs before sharing.

## Phase 1 supplement

SOAK_JOB=bench_fast (default) or bench_lock. Forbid accepts success/skipped with at least one success; no handler-overlap proof. Admission must reach 95% of target. Queue samples cover active namespace, final latency percentiles cover batch. RSS from Linux statm (zero if unavailable); Docker stats and server connection metrics in resources.log. report.json and report.md summarize samples and warnings. Heap floor is a sampled proxy, not guaranteed post-GC heap; no forced GC. Resource warnings are advisory. Container CPU/memory raw samples retained, not aggregated yet. Default drain timeout remains 5m; use SOAK_DRAIN_TIMEOUT=60s for formal phase 1. Sampling overhead may affect admission. No fault injection yet.

Local initial baseline (user-provided results): 30s 295/295, 5m 2969/2969, final goroutines 21 each, MySQL open 6 each, no pool waits. Redis Allow coverage limited.

## Phase 2 compact acceptance

Run `bash scripts/soak-recovery-test.sh` serially, with no other soak run active. Target 10–15 minutes including startup, not a hard wall-clock limit. ST05 seeds 100 pending triggers offline and verifies exact successful execution records after restart. ST07 two Redis stop/start cycles check targeted Forbid failed and Allow success during outage, then Forbid success after recovery. ST08 stops each worker in turn, verifies peer execution and new instance identity and execution after start. ST06 observes three exact consecutive heartbeat slots after restarts, enqueue lag <=5s. These are targeted sequential probes, not continuous fault-load soak; existing PR4 covers lease loss and partition. No volume deletion. 8h/24h optional, not release gates; phase 3 target 5–10m and final regression 5m. Long-term leak assurance remains limited.

## Phase 3: compact history regression

Run bash scripts/soak-history-test.sh. Set SOAK_SKIP_BUILD=1 only when existing images match the application code (phase 3 changes host tests/docs only). Keep the existing soak volume; do not run concurrently. Exact namespace counts before/after, 100 new unique successful triggers, five cursor pages of 20 unique bench_fast executions, observed HTTP latency (five samples, no SLA), and approximate InnoDB table/index bytes. Fresh CI volumes are supported; a small history is not evidence of large-history performance. The report lists prior local run status without deduplication or assuming missing evidence passed. Cleanup status is separate. No mandatory 8h/24h tests.

## Recorded local baseline (prior conversation test results)

Phase 1: eight runs, 79,743 accepted triggers with expected terminal states. One-hour Allow 34,471 success, 9.58 TPS, queue p99 976.30ms, attempt p99 284.50ms. One-hour Forbid 35,448 accepted, 10,975 success, 24,473 skipped, 9.85 TPS, queue p99 984.73ms, attempt p99 165.72ms. No resource trend warnings, MySQL pool waits or Redis pool timeouts reported. Forbid skips and tail latency require controlled investigation. Phase 2: ST05 100/100 success, ST06 three consecutive heartbeat slots, ST07 two Redis recovery cycles, ST08 two rolling restarts, exit 0. Approx 6m39s before cleanup. These are reported local observations, not independent CI evidence or exactly-once guarantees. Long-term resource stability beyond one hour remains unverified.
