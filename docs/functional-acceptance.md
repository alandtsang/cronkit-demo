# Functional acceptance

Run only against a disposable, fresh Demo stack with both app instances running. The suite mutates job configuration, triggers jobs and writes persistent execution/audit history. Do not run concurrently with another suite or manual changes. It restores changed job settings on normal test cleanup, not after a process kill. Use a fresh stack if interrupted.

```bash
cp .env.example .env
docker compose up -d --build
bash scripts/smoke-test.sh
bash scripts/acceptance-test.sh
```

The Go black-box suite is opt-in (CRONKIT_ACCEPTANCE=1), uses only the HTTP API and standard library, polls execution history with bounded deadlines, and uses unique trigger keys. CI runs it after smoke. It checks job discovery, RBAC, Origin, pause/resume, CAS, invalid schedules, preview, manual idempotency, retry, timeout, panic recovery, execution details/pagination, audit pairs and dashboard basics. Metrics currently checks HTTP availability only. No browser test, restart persistence assertion, exact metrics validation, distributed exclusivity or fault injection is included in this PR. Those require separate lifecycle or distributed tests.
