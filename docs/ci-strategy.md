# CI strategy

One workflow with three levels and a stable ci-gate. PRs to main and pushes to main run; branch pushes do not duplicate PR runs. Manual dispatch always runs full (including release candidates). Only README, CHANGELOG and Markdown under docs qualify as docs-only. Only internal/jobs Go changes in PRs qualify for quick; unknown paths, SDK dependencies, infrastructure, tests and workflow changes require full. Main code pushes always run full. Missing diff fails closed to full. PR supersession cancels old runs; main/manual runs are not cancelled by PRs.

Docs checks local Markdown targets; quality and functional run for quick/full. Full additionally runs distributed, fault, performance and stability on separate runners. Each retains existing scripts and parameters; history follows recovery on the same soak volume. Go cache uses go.sum; Docker BuildKit GHA cache is scoped by job. Each integration runner builds and loads the current source image once; CI_REUSE_IMAGE is only for that verified image. Local scripts default to build. Shared Compose image name can be overridden with DEMO_IMAGE; use distinct names for different checkouts.

Configure branch protection to require Demo / ci-gate (verify exact displayed check name); do not remove existing required checks until the new gate is verified. The gate requires success for selected jobs and skipped for unselected jobs. Manual full on the exact release commit is required before tagging if no full main run exists.

Baseline PR7 21m20s; targets docs 10–30s, quick 2–3m, full 6–9m are estimates, not measured. Parallel jobs may consume more aggregate runner minutes. No tests removed; no lease or scheduler waits shortened.
