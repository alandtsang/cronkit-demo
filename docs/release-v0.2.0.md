# CronKit Demo v0.2.0 — release preparation (2026-12-16)

Status: candidate; not tagged or released. The owner authorized preparation and upgrading the SDK to its stable published v0.4.0. Demo main baseline `2b7577119a8349b3d395f4e57facb607726ed331` represents the existing v0.3.0 SDK harness, also used by the historical D1 campaign. The existing Demo v0.1.0 remains the latest published Demo release.

## Changes and scope

- Pin `github.com/alandtsang/cronkit v0.4.0` in go.mod and go.sum, using the actual Go Module Proxy checksums from [SDK publication and module verification](https://github.com/alandtsang/cronkit/actions/runs/49713311630). The SDK tag points to `06701d416ad81aab2c388a33cd6a80b4f3306567`; no replace, pseudo-version or other module/version change is intended.
- SDK upgrades MySQL Enqueue/Claim lock contention, transaction/clock reliability test coverage and optional operation telemetry (disabled by default in the current Demo). No change to Demo handlers, startup configuration, API/authentication, Dockerfile, migrations, Compose topology or acceptance scripts; verify the actual candidate diff.
- Historical D1 [acceptance](https://github.com/alandtsang/cronkit/actions/runs/49526465545) and [SDK release notes](https://github.com/alandtsang/cronkit/releases/tag/v0.4.0) are workload-specific evidence, not measurements of this tagged Demo.
- Prior [exact combined SDK candidate smoke](https://github.com/alandtsang/cronkit-demo/actions/runs/49707734761) passed using this Demo harness and the SDK pre-publication pseudo-version. Repeat only the compact smoke with the *published* v0.4.0 module and exact new Demo candidate commit.

## Release gates

| Gate | Requirement |
| --- | --- |
| DR01 | Verify Demo baseline, SDK Tag and checksums; exact dependency diff |
| DR02 | Validate documentation links, script/classifier checks, go mod tidy (no diff), go mod verify, vet, race, build |
| DR03 | Build fresh Docker image and check both host and container binaries use v0.4.0 with no replacement |
| DR04 | Disposable dual-instance MySQL/Redis/Nginx stack: existing smoke + TestFunctional (auth/RBAC, Origin, configuration, trigger dedup, preview, retry, timeout, panic, worker survival/observability) |
| DR05 | Record CI/log pointers, scope, omissions, risks and candidate tree; confirm Demo main unchanged |
| DR06 | Separate owner confirmation before merging. Review actual CI policy: default dependency-change PR/main CI is full, so do not trigger it in this preparation step or silently weaken the classifier. Use an explicitly reviewed compact merge gate if full experiments are not to be repeated. Verify main tree and CI after merge. |
| DR07 | Separate owner publication authorization; verify main SHA, absent tag/release, finalize metadata, tag and release. Not authorized in current step. |

DR01–DR05 are preparation targets; observed evidence must be recorded separately after runs complete. DR06–DR07 are HOLD. Do not trigger full default Demo CI or create a merge PR merely to run candidate tests. Use a read-only, branch/path-scoped compact workflow on a separate verification branch checking out the exact candidate SHA. No performance/soak/fault/distributed campaign replay; SDK ordinary distributed CI and historical Demo results remain separately scoped. Retain the existing general CI classification and do not claim skipped tests passed.

## Upgrade and rollback

For this local reference app, start with disposable volumes first, follow [quick start](../README.md). On a populated non-production deployment, take a backup, drain/stop both application instances, preserve MySQL data and migration ledger, Redis provider prefix and job identities, rebuild from the new dependency and verify the local API and task status before resuming both workers. Never use down -v on a retained database. The SDK has no new schema migration; validate existing ledger. If an incident occurs, stop affected instances, reconcile uncertain external outcomes and revert to the prior v0.1.0 application/SDK v0.3.0 pin retaining data; not a claim of live mixed-version rollout support.

Risks accepted for SDK v0.4.0 remain scoped: R01 cancellation-grace deferred; R02 bounded clock scenarios; R03 SDK handler idempotency, fencing where supported and unknown outcomes; PR43 historical observer overhead misses (not PASS). Demo is local-only; no production SLA, Exactly-Once or arbitrary failover/clock certification. See [known limitations](known-limitations.md) and [SDK sign-off](https://github.com/alandtsang/cronkit/blob/v0.4.0/docs/v0.4.0/release-sign-off.md).


## DR01–DR05 observed checkpoint — 2026-12-16

**Technical candidate PASS; merge and publication remain HOLD.** Exact tested candidate [6c5c90dcd78127ec163a196cf4eaefe349ec7a77](https://github.com/alandtsang/cronkit-demo/commit/6c5c90dcd78127ec163a196cf4eaefe349ec7a77); compared to main `2b7577119a8349b3d395f4e57facb607726ed331`: one commit, five files (go.mod, go.sum, README, CHANGELOG, this report); no application source, Compose, Dockerfile or general workflow changes.

- DR01 PASS: actual SDK tag v0.4.0 resolved to `06701d416ad81aab2c388a33cd6a80b4f3306567`; Go proxy downloaded stable v0.4.0 with expected module and go.mod checksums, no replacement; tidy produced no dependency diff.
- DR02 PASS: go mod verify, Markdown links, classifier tests, mock-only scaling failure status, shell syntax, Python compile, vet, race and build.
- DR03 PASS: host binary and fresh Docker image both report `dep github.com/alandtsang/cronkit v0.4.0 h1:ZDRJ43Ji9vLa0FI5IDnumi//EPer1GTHLXKFx6yxO5U=`.
- DR04 PASS: disposable MySQL/Redis/Nginx/two instance environment; smoke verified eight jobs, RBAC/Origin, idempotency and successful execution. TestFunctional PASS (17.71s), all seven subtests: jobs_and_auth, configuration_and_trigger, preview, retry_demo, timeout_demo, panic_demo, worker_survives_and_observability. Explicit skips: TestDistributed, TestHistoryGrowth, TestIsolatedProducer, TestIsolatedConsumer, TestPerformance, TestQueuePerformance, TestRecoveryBatch, TestSoak. No new fault, soak or large performance experiments; do not represent skipped tests as passed.
- DR05 PASS: [compact CI run 49738208753](https://github.com/alandtsang/cronkit-demo/actions/runs/49738208753), [job 153220332124](https://github.com/alandtsang/cronkit-demo/actions/runs/49738208753/job/153220332124); branch `acceptance/v0.2.0-release-prepare` workflow-only successor [4a4640d](https://github.com/alandtsang/cronkit-demo/commit/4a4640d822a276ec7b368abffcd276e7417efa16) explicitly checked out tested candidate. Cleanup and [candidate-evidence 16970543565](https://github.com/alandtsang/cronkit-demo/actions/runs/49738208753/artifacts/16970543565) upload succeeded (expires 2027-01-15 UTC). Candidate report-only successor retains identical dependency/application tree; this is not a fresh run of that documentation successor. Demo main unchanged, no PR/full CI triggered, no tag/release v0.2.0.
- DR06/DR07 HOLD: before opening the merge PR agree a narrowly scoped merge and main CI plan that preserves the conservative general classifier; the normal dependency-change gate would run full CI. Do not merge, publish or deploy without separate owner confirmation.

Historical D1/SDK results and R01–R03/PR43 residuals retain their original scopes. The compact candidate evidence establishes SDK integration/functional compatibility, not new throughput or production SLA.
