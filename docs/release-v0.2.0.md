# CronKit Demo v0.2.0 — release sign-off (2026-12-16)

**Owner publication authorization received; release metadata finalized.** The final release and tagged commit are tracked by the [v0.2.0 GitHub Release](https://github.com/alandtsang/cronkit-demo/releases/tag/v0.2.0). Publication and post-tag build verification are separate recorded actions; this document does not claim their completion in advance.

## Final release decision

| Gate | Decision and evidence |
| --- | --- |
| DR01–DR05 | PASS — stable SDK pin and compact candidate CI [49738208753](https://github.com/alandtsang/cronkit-demo/actions/runs/49738208753). |
| DR06 | PASS — owner-approved [PR #9](https://github.com/alandtsang/cronkit-demo/pull/9) merged via Merge Commit after [PR CI](https://github.com/alandtsang/cronkit-demo/actions/runs/49752411913). Final main [CI 49758812622](https://github.com/alandtsang/cronkit-demo/actions/runs/49758812622) passed on the exact merge commit. |
| DR07 | GO for publication on owner authorization 2026-12-16; finalization is documentation-only, must pass ordinary docs CI before Tag/Release creation. Confirm exact tag and post-tag SDK/Docker verification in the publication run. |

- Approved merge commit: `d8f79ee3f758ef3725e78ec14037220f74a095db`, parents `2b7577119a8349b3d395f4e57facb607726ed331` and `8a6f17b2e9fbfdd9ebaf33085efbf043863c4634`. PR synthetic merge and actual merge tree match `6f6a25b94be9187a4ecec335abfef76c75113548`. [Post-merge verification](https://github.com/alandtsang/cronkit-demo/pull/9#issuecomment-7765050725).
- PR and main release CI: classify, docs, quality, functional, distributed, fault and ci-gate all PASS; performance and stability SKIPPED by the explicit one-time release mode. Main logs confirm `CI gate PASS: release`. 20 classifier regression tests passed. Exact stable SDK, host and container binary pin, 7 functional and 5 distributed subtests, scheduler uniqueness/pause, persistence, cross-worker contention, Redis/MySQL failure/recovery, lease loss, process/partition recovery and repeated recovery passed. No fresh large performance or soak campaign and no new capacity claim.
- The final metadata commit changes only README.md, CHANGELOG.md and this report; retain all previously tested runtime and dependency blobs and the existing CI policy. The pinned original main BASE means the one-time exception is spent for future normal main pushes. Manual full CI remains available.
- SDK tag v0.4.0: `06701d416ad81aab2c388a33cd6a80b4f3306567`. go.mod blob `0e8a57bc8f560dbe5aa3a774554cc0d8dbd151e1`, go.sum blob `cca9343a56094210b551b59f1d8d1d8d8f04db1e`. Module checksum `h1:ZDRJ43Ji9vLa0FI5IDnumi//EPer1GTHLXKFx6yxO5U=`; GoMod checksum `h1:OqbrFzNP3tJXlLtCwPREo+vAL1d3RZpt079FqCM4MEg=`. No replace.
- R01 optimization deferred, R02 bounded acceptance, R03 SDK handler contract accepted, PR43 historical observer overhead risk accepted and optimization deferred. No production SLA, exactly-once or live mixed-version upgrade guarantee. Follow the upgrade/rollback guidance below. Branch protection summary reports no required checks; detailed administration endpoint inaccessible (403); actual CI was checked and protection settings unchanged.
- Tag the exact final main commit only after all document checks and comparison against the approved merge pass. Use a stable GitHub Release and verify a clean checkout of the official tag, dependency checksums, fresh Docker build and compact smoke. Do not publish a registry image as part of this source release.

---

## Historical preparation record (before DR06/DR07 authorization)

The remaining text preserves the staged historical decisions, HOLD states and evidence as they existed at each checkpoint. The final decision above supersedes those earlier HOLD statements.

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


## DR06 Merge Gate design review — 2026-12-16

**Candidate tree and existing evidence revalidated. Technical readiness GO for gate implementation review; merge and publication HOLD.**

### Verified evidence and immutable scope

- Main remains `2b7577119a8349b3d395f4e57facb607726ed331`; [baseline main CI 49292229892](https://github.com/alandtsang/cronkit-demo/actions/runs/49292229892) completed successfully with all nine jobs (including full distributed, fault, performance and stability, on the old v0.3.0 SDK). Do not treat that old run as current-module performance proof.
- Candidate at review `e1136401985a6628367156524a4d55511dfdd71f` is two commits ahead, zero behind; the diff has exactly go.mod, go.sum, README, CHANGELOG and this report. Compared to exact tested `6c5c90dcd78127ec163a196cf4eaefe349ec7a77` it changes this report only. This design-review entry is another documentation-only successor.
- Stable SDK tag still resolves to `06701d416ad81aab2c388a33cd6a80b4f3306567`; exact candidate module blobs: go.mod `0e8a57bc8f560dbe5aa3a774554cc0d8dbd151e1`; go.sum `cca9343a56094210b551b59f1d8d1d8d8f04db1e`. Compare the entire blobs, not just the module version string.
- Rechecked successful [D1 historical experiment](https://github.com/alandtsang/cronkit/actions/runs/49526465545), [prepublication SDK candidate smoke](https://github.com/alandtsang/cronkit-demo/actions/runs/49707734761), [SDK final distributed integration](https://github.com/alandtsang/cronkit/actions/runs/49712973143), [SDK official module consumer](https://github.com/alandtsang/cronkit/actions/runs/49713311630), and [exact released dependency compact Demo validation](https://github.com/alandtsang/cronkit-demo/actions/runs/49738208753). The last artifact is not expired. Distinct workload/commit scopes retained; no new performance claim.
- Main branch summary reports protected=false, required contexts empty and rulesets empty; classic detailed protection API returns 403. Do not infer unobserved settings or change protections. Explicit owner approvals and actual success checks remain mandatory in this release process. No open PR, no v0.2.0 tag or release.

### Proposed one-time, fail-closed release classification (requires owner approval before implementation)

The existing classifier returns full for any dependency change, on pull_request and push. Do not disable workflows, use a skip-CI commit, force merge, modify required-check settings or introduce a general dependency-only quick rule. Instead propose a reviewed, narrowly scoped fourth classification `release` for **this one upgrade only**. The rest of docs/quick/full behavior stays unchanged; workflow_dispatch remains full, and unknown/unreadable scope remains full.

- Require canonical repository `alandtsang/cronkit-demo`, exact old main BASE `2b7577119a8349b3d395f4e57facb607726ed331`, existing approved predecessor `e1136401985a6628367156524a4d55511dfdd71f` in ancestry, and head tree equal to the PR test merge checkout tree. On PR, require same-repository head `release/v0.2.0` and target main, merge base and actual base equal the pinned BASE. On main push, require main ref and exact before SHA, verified two-parent Merge Commit (first parent BASE, second parent the reviewed release branch) for the exception. Do not use labels or a mutable input alone to enable it.
- Require exact go.mod/go.sum blobs above (no replace/other module changes) and strict diff allowlist: the existing five release files and only reviewed CI files `.github/workflows/ci.yml`, `scripts/ci/classify.py`, `scripts/ci/test_classify.py` (or another specifically reviewed guard file if needed). Fail closed to full if any other tracked path, unexpected file type/mode, deletion, rename, dependency hash, base, repository, ref or ancestry differs; verify raw diff and exact approved candidate tree/CI definitions before opening PR and merging. No handler, API, Compose, Dockerfile, migrations or acceptance-script change.
- In release mode run existing classify, docs, quality, functional, distributed, fault and ci-gate jobs. Only performance and stability are explicitly skipped; retain all existing distributed/fault correctness scripts in disposable environments, no large D1/pool/queue/soak replay. Add exact SDK release/tag/module verification and host/container build proof if practical without unrelated workflow changes. The existing full mode still runs all nine jobs; ordinary docs/quick paths unchanged. ci-gate must check exact success/skip expectations and reject failed, cancelled or missing required jobs. No false PASS for skipped jobs.
- Unit/regression test the single allowed PR and main merge case; wrong branch/fork, base drift, unrelated dependency, unexpected path, file mode/deletion/rename, untrusted or missing ancestry, wrong module hash, malformed/missing inputs and manual dispatch all retain full when relevant. Test existing docs and quick cases unchanged and full gate still requires perf/stability. Verify syntax and isolated classifier tests before opening PR. Compare reviewed main base + candidate with actual synthetic PR merge; inspect exact workflow/CI logs and confirm level=release. If unexpected full selection, do not bypass; inspect and ask for decision.
- Owner approves actual merge separately after PR CI is all required success; use Merge Commit with expected head guard and compare actual main commit's ordered parents and tree to approved synthetic merge. Main CI must run the same release gate on the exact merge SHA, then verify actual job statuses. If main advances or the release tree changes, expire this exception and reopen review. After successful main CI, the pinned before/base cannot match any subsequent ordinary main push, so the exception is spent. Keep manual full CI available; review cleanup separately rather than silently changing policy again. Tag only after new owner release authorization.

| Mode | classify/docs | quality/functional | distributed/fault | performance/stability | ci-gate |
| --- | --- | --- | --- | --- | --- |
| docs (existing) | run | skip | skip | skip | run |
| quick (existing) | run | run | skip | skip | run |
| release (proposed, one-time) | run | run | run | skip | run |
| full (existing) | run | run | run | run | run |

The proposed exception is a deliberate, release-specific change of scope; it is not an unchanged full CI on this upgrade. Owner must approve it before implementation and PR creation. No code or workflow modification, PR, main update, tag or release in this design-review step.
