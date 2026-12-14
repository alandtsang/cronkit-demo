#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
CRONKIT_PERFORMANCE=1 go test -count=1 -v -timeout=10m ./tests/acceptance -run '^TestPerformance$'
