# Known limitations and production considerations

- Local demonstration only. Basic Auth over HTTP is not suitable for public deployment. Use TLS, production identity and authorization, secret management, network isolation and appropriate mutation protection.
- MySQL and Redis are single services in the demo, not HA clusters. Redis lease behavior during failover is not certified. Handler cancellation is cooperative; external side effects need business idempotency or fencing. No exactly-once guarantee.
- Healthz is process liveness, not full dependency readiness. Diagnostic endpoints and acceptance CLI are opt-in and must not be exposed publicly.
- Acceptance scripts mutate configuration and may stop containers or disconnect networks. Use disposable isolated environments, serially. Normal cleanup is not guaranteed after forced termination. Preserve volumes unless intentionally deleting history.
- Browser UI behavior has not been independently validated by automated browser tests. API metrics checks are limited.
- Performance observations depend on hardware, history, workload, polling and connection settings. No production SLA. Five history page samples are not a deep-pagination or concurrent-query benchmark.
- One-hour low-load resource trends are not proof of absence of leaks. Eight- and twenty-four-hour tests are optional. Targeted fault probes are not continuous high-load fault tests.
- History retention, lock contention, polling and SQL instrumentation remain SDK follow-up work. See [backlog](sdk-v0.4-backlog.md).
