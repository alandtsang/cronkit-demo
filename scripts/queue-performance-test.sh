#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
export BENCHMARK_DSN="demo:${MYSQL_PASSWORD}@tcp(127.0.0.1:13306)/cronkit?parseTime=true&loc=UTC"
CRONKIT_QUEUE_PERFORMANCE=1 go test -count=1 -v -timeout=25m ./tests/acceptance -run '^TestQueuePerformance$'
