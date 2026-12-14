# CronKit Demo v0.1.0 — release candidate notes

First independent reference application and acceptance suite for CronKit SDK v0.3.0.

Highlights: dual Go instances, shared durable queue and Redis leases, embedded management UI, functional and distributed acceptance, fault recovery, performance experiments and one-hour resource trend tests. See [quick start](../README.md), [acceptance summary](acceptance-summary.md) and [limitations](known-limitations.md).

## Maintainer checklist

- Review and merge documentation PR after CI passes.
- Confirm main CI passes for the merged commit.
- Ensure working tree is clean and local main matches origin/main.
- Verify v0.1.0 does not already exist, then create an annotated tag on the verified commit and push it.
- Create GitHub Release from that tag using these highlights. Do not publish from an unverified branch.

```sh
git checkout main
git pull --ff-only origin main
git status --short
git log -1 --oneline
git tag -l v0.1.0
# Only after confirming the checks above:
git tag -a v0.1.0 -m "CronKit Demo v0.1.0"
git push origin v0.1.0
```

No new mandatory long-duration local tests. This document is preparation, not evidence of a published release.
