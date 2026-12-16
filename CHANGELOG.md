# Changelog

## v0.2.0 — 2026-12-16

- Upgrade CronKit SDK from published v0.3.0 to published v0.4.0, with pinned module checksums and no replace directive.
- Adopt SDK MySQL Enqueue/Claim lock contention improvements and bounded transaction/scheduler-clock reliability fixes; optional operation telemetry remains disabled by default, with no newly enabled integration.
- Retain application handlers, authenticated management API, embedded UI, dual-instance Compose topology and existing acceptance harnesses without source changes.
- Carry forward historical D1 and SDK transaction/clock/provider evidence within its measured scope; validate the exact released dependency with a compact container functional acceptance, not a fresh large performance campaign.
- Known SDK residual risks remain: cooperative cancellation, bounded clock acceptance, business idempotency/fencing and accepted historical observer overhead. See [release sign-off](docs/release-v0.2.0.md).

- PR #9 merged via Merge Commit; exact main runtime tree passed the one-time release CI (seven required jobs, performance and stability deliberately skipped). The ordinary docs/quick/full policy is unchanged. See [main CI](https://github.com/alandtsang/cronkit-demo/actions/runs/49758812622).

[GitHub Release v0.2.0](https://github.com/alandtsang/cronkit-demo/releases/tag/v0.2.0).

## v0.1.0

- Independent Go reference application pinned to CronKit v0.3.0, with embedded management UI.
- Docker Compose deployment with two workers, MySQL, Redis and Nginx.
- Functional, distributed, fault recovery, performance and stability acceptance harnesses.
- Opt-in benchmark and soak modes, resource sampling, history regression and summary reports.
- Documentation of measured baselines, known limitations and SDK optimization candidates.

Initial [published release](https://github.com/alandtsang/cronkit-demo/releases/tag/v0.1.0). No production SLA or exactly-once guarantee.
