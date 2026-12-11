#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a
source .env
set +a
CRONKIT_DISTRIBUTED=1 go test -race -count=1 -v -timeout=8m ./tests/acceptance -run '^TestDistributed$'
