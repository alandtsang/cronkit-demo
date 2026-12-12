# Experiment D

Use disposable benchmark stack only. Start benchmark compose first. All 100 noop jobs are registered in benchmark mode regardless of selected workload, keeping Claim job-list size constant within D (different from A/B/C). Run serially:

    for jobs in 1 10 100; do
      BENCHMARK_DIAGNOSTICS=1 BENCHMARK_JOBS=$jobs QUEUE_REQUESTS=10000 QUEUE_CONCURRENCY=20 bash scripts/scaling-performance-test.sh || break
    done

Repeat with BENCHMARK_POLL_MS=2000 versus default 250 to estimate observer impact. Compare digest rows examined for COUNT/SUM requested_by queries and Claim/Recovery. No schema changes, no reset of global counters. Digests scoped to cronkit schema, may omit statements with no default schema; evictions/resets invalidate deltas. Lock samples are opportunistic and can miss short waits. EXPLAIN is a representative single-job query, not the exact runtime projection or full IN list. No EXPLAIN ANALYZE or execution of locking query. Docker summary spans both phases; Redis counters global. Statement SUM_LOCK_TIME is not equivalent to InnoDB row lock time. No Store method instrumentation yet. Keep raw diagnostics local; inspect before sharing. Repeat and control historical data size. No SDK changes.
