# Initial HTTP baseline (2026-12-11)

User-reported local results, CronKit v0.3.0, demo PR #5 phase 1. Hardware and Docker resource limits unknown; one run per setting. All 5200 measured requests succeeded; each repeated-key burst produced one successful execution. Latencies in ms.

| Endpoint | Requests | Concurrency | RPS | P50 | P95 | P99 | Max |
|---|---:|---:|---:|---:|---:|---:|---:|
| jobs_read |100|10|1308.53|5.70|17.64|18.30|18.63|
| jobs_read |500|20|1407.01|10.67|32.80|58.31|68.27|
| jobs_read |1000|50|1825.65|21.70|59.28|102.28|199.42|
| jobs_read |1000|100|1758.49|46.08|113.70|147.34|223.83|
| idempotent_trigger |100|10|346.91|27.23|38.55|47.80|53.30|
| idempotent_trigger |500|20|472.07|40.85|58.78|69.78|70.65|
| idempotent_trigger |1000|50|368.11|85.33|387.42|633.43|738.91|
| idempotent_trigger |1000|100|667.12|138.41|234.61|289.97|329.33|

Not sustained capacity or unique execution throughput. Repeat runs before attributing tail latency to any component.

## Mixed producer/consumer baseline — bench_noop

User-reported local results; two instances, eight workers, one run per setting. All 16,100 unique triggers succeeded with exactly one execution per trigger.

| Triggers | Concurrency | Admission TPS | E2E TPS | Peak pending | Admission s | Drain s | Total s | Queue P50 s | Queue P99 s | Attempt P99 ms | App-1 / App-2 |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|100|10|44.08|32.74|62|2.269|0.785|3.054|1.231|1.661|360.202|50 / 50|
|1000|20|82.91|54.58|693|12.061|6.260|18.321|7.234|7.702|510.949|500 / 500|
|5000|50|123.77|68.72|4245|40.399|32.357|72.756|33.753|35.675|434.723|2496 / 2504|
|10000|100|136.50|70.47|9257|73.260|68.640|141.900|66.215|69.093|780.872|4997 / 5003|

Peak pending sampled every 250ms. Mixed workload is not isolated consumer capacity. Hardware and resource limits unknown.

## Isolated baseline (20 producer connections, 2 instances / 8 workers)

| N | Concurrency | Producer TPS | Producer P99 ms | Pool waits | Cumulative wait s | Consumer TPS | Consumer window s | Attempt P99 ms |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|100|10|77.36|169.085|0|0|85.16|1.174|103.805|
|1000|20|74.09|812.518|0|0|106.00|9.434|220.027|
|5000|50|66.11|4401.438|4980|2251.691|102.29|48.881|168.852|
|10000|100|68.96|13877.633|9980|11542.468|78.55|127.308|228.065|

All 16,100 triggers succeeded with one execution each. Scheduler smoke (3 samples): schedule-to-enqueue P50 13.275 ms, max 24.007 ms; enqueue-to-claim P50 135.286 ms, max 735.892 ms. Mixed and isolated tests differ in pool capacity and network path. No root cause established.

## Scaling A/B/C (user local runs)

A: 5000 triggers, concurrency 100, 2x4 workers. Pool / TPS / P99 seconds / pool wait seconds / row lock wait seconds:

| Pool | TPS | P99 s | Pool wait s | Row lock wait s |
|---:|---:|---:|---:|---:|
|10|82.04|11.356|5437.439|521.394|
|20|75.43|12.880|5255.085|1227.775|
|40|65.77|7.377|4512.919|2920.028|
|80|100.01|2.643|977.862|3881.596|

Each had 4999 global row lock waits and 5000 successful executions.

B/C: 10000 triggers each, producer pool/concurrency 20. All successful.

| Experiment | Instances | Workers/instance | TPS | P50 ms | P99 ms | Row waits | Row wait s | Rows read | Rollbacks |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|B|1|4|53.35|21.637|98.161|29968|445.232|22511520|5|
|B|2|4|96.25|27.712|130.376|30024|556.508|14732420|13|
|B|4|4|126.71|42.770|162.040|30034|1008.185|12104551|15|
|C|2|1|102.83|7.751|29.277|13732|32.957|17207962|1|
|C|2|2|99.90|14.438|60.651|26625|214.770|18509023|11|
|C|2|4|98.60|27.199|124.001|30028|545.343|18798753|13|
|C|2|8|123.96|41.717|199.741|30052|1037.396|15235581|47|
|C|2|16|123.44|79.863|331.121|30092|2288.040|14715343|92|

Global counters include benchmark polling and background activity. Rollbacks are not deadlock counts. History grew across runs; hardware unknown. SDK v0.3.0 Enqueue and Claim use exclusive job locks, Claim also exclusive instance lock; causal contribution needs controlled tests. B/C total 80000 distinct tasks (B repeated in C output excluded).

## Experiment D (local archive, 2026-12-14)

All six runs exited 0, restore 0, 50100 successful tasks. Two instances, four workers each, producer pool 20; concurrency 20 except smoke 10. Docker Desktop 4.24.2, Engine 24.0.6, ARM64, 12 CPUs, 8232427520 bytes RAM. Historical A/B/C environment not independently confirmed.

| Run | Jobs | N | Poll ms | Producer TPS | Producer P99 ms | Consumer TPS | Attempt P99 ms |
|---|---:|---:|---:|---:|---:|---:|---:|
| Smoke |10|100|250|211.82|92.608|109.61|68.206|
| D1 |1|10000|250|84.85|481.954|119.38|95.318|
| D1 |10|10000|250|344.47|142.329|139.17|55.707|
| D1 |100|10000|250|384.10|136.107|137.10|52.725|
| D2 |1|10000|250|94.17|495.940|120.70|91.187|
| D2 |1|10000|2000|95.03|401.944|116.45|116.890|

All producer pool wait counts zero. D registers 100 noop jobs even in single-job runs; not directly comparable to A/B/C. Single runs, growing history, no causal estimate of each lock's contribution. Cumulative success count across mixed, isolated, A/B/C/D: 182300; execution-record assertions are not exactly-once guarantees.
