# SDK v0.4 performance backlog

P0: Enqueue shared job read lock research; preserve duplicate-key idempotency including stale/disabled configuration and transaction isolation. Claim shared instance read lock research; preserve online/draining exclusion. Claim shared job read lock research; preserve config version and pause semantics. Test concurrent configuration changes, duplicate requests, recovery, lease loss, lock ordering and deadlocks before adopting changes.

P1: Store operation/transaction timing (Claim, Complete, Renew, Recover, Enqueue), connection pool and retry metrics; reduce redundant SQL round trips; inspect actual statement coverage and Claim scan counts before index changes. P2: batch operations, adaptive polling, history retention.

Candidate targets (not promises): single-job producer >=300 TPS vs 84.85, consumer >=300 vs 119.38, producer P99 <=150 ms vs 481.954, attempt P99 <=50 ms vs 95.318; 100-job producer >=500 and consumer >=300 TPS. Compare identical D1 workload, poll 250ms, two instances/four workers, pool/concurrency 20, controlled history, repeated runs. No correctness or fault recovery regression. No durability relaxation.

Stability follow-up: compare PollInterval 1s/100ms/50ms under controlled history and same arrival rate; investigate Forbid skips and queue latency before changing semantics. Investigate long-run SQL tail latency and observer query cost; measure GC allocation and pause cost. These are hypotheses, not confirmed defects.

## Release handoff

Prioritize controlled lock-contention and polling experiments before changes; add operation-level instrumentation, then evaluate retention and batching. Use the existing demo baselines and repeat matched experiments. Preserve durable state, idempotency, config CAS and recovery semantics. See [acceptance summary](acceptance-summary.md).
