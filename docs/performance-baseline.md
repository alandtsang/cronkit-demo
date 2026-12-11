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
