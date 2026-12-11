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
