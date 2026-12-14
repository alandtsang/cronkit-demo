# PR 5 performance acceptance report

SDK v0.3.0; see [baseline](performance-baseline.md) for measured data. D1 producer throughput 84.85 to 384.10 TPS (4.53x) when distributing the same 10000 triggers across 100 jobs; consumer 119.38 to 137.10 TPS. Source review identifies exclusive job locks in Enqueue and Claim and exclusive instance locks in Claim. Prior lock samples support these hypotheses. D2 consumer throughput 120.70 vs 116.45 TPS at 250 vs 2000 ms polling; default changed to 2000 ms to reduce observer queries, not as a throughput optimization. Preserve explicit 250 ms for baseline comparisons.

Digest collection now includes NULL schema and records instrumentation settings; prepared statement coverage still needs verification. No global instrumentation settings changed. Producer Enqueue timing excludes key generation, but includes connection acquisition and transaction; consumer Claim/Complete timing requires SDK instrumentation and is deferred. Observer poll timing is separate. Representative EXPLAIN is not actual rows examined. CPU samples span both phases; Allow workload does not exercise Redis locking. No SLA claims. Repeat matched runs with fixed history and resource settings.

## Release gate

Run CI and local queue tests for bench_fast, bench_medium, bench_lock (1000 requests, concurrency 20). Forbid accepts success and skipped, not 100% successful handlers. Check diagnostic coverage and failure regression. Do not merge until user verifies. Long stability remains PR 6.
