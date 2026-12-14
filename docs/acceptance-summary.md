# v0.1.0 acceptance summary

Scope: CronKit SDK v0.3.0 integration, local reported observations and repository acceptance guides. Results are not production certification.

| PR | Scope | Evidence |
|---|---|---|
| 2 | Functional API, RBAC, CAS, retry, timeout, panic, audit | [guide](functional-acceptance.md) |
| 3 | Distributed deduplication, scheduling, worker placement, leases | [guide](distributed-acceptance.md) |
| 4 | Redis/MySQL outages, crash, partition, restart | [guide](fault-acceptance.md) |
| 5 | HTTP, queue, isolated producer/consumer, scaling | [report](performance-final-report.md) |
| 6 | Resource trends, backlog, recovery, history | [guide](stability-acceptance.md) |

## Performance observations

D1 single-job producer 84.85 TPS vs 384.10 TPS across 100 jobs; consumer 119.38 vs 137.10 TPS. D2 observer polling 250 vs 2000 ms: consumer 120.70 vs 116.45 TPS. See [baseline](performance-baseline.md) and [scaling](performance-scaling.md). These are workload-specific measurements, not SLA targets.

## Stability observations

Eight phase-1 runs: 79,743 accepted triggers with expected terminal states. One-hour Allow: 34,471 successes, 9.58 TPS, queue P99 976.30 ms. One-hour Forbid: 35,448 accepted, 10,975 successes and 24,473 skips, 9.85 TPS, queue P99 984.73 ms. No reported resource trend warnings or pool timeouts. Phase 2: 100 backlog successes, three consecutive scheduler slots, two Redis cycles and two rolling restarts. Phase 3 (reported local results): 80,166 to 80,266 trigger and execution rows, 100 new successes, five pages of 20 unique records, observed HTTP latency 2.39–3.70 ms. Approximate core table/index size 106.5 MiB. First phase-3 run failed report writing; corrected rerun passed.

## Release gate

PRs 1–6 merged; PR 7 documentation review and CI remain release gates. No mandatory additional long local soak. Tag and release only after merge and successful main CI. See [limitations](known-limitations.md).
