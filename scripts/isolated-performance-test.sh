#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
compose=(docker compose -f compose.yaml -f compose.acceptance.yaml -f compose.performance.yaml)
export BENCHMARK_DSN="demo:${MYSQL_PASSWORD}@tcp(127.0.0.1:13306)/cronkit?parseTime=true&loc=UTC"
export BENCHMARK_BATCH="isolated-$(date +%s)-$$"
cleanup(){ local rc=$?; trap - EXIT; "${compose[@]}" start app-1 app-2 || rc=1; exit "$rc"; }
trap cleanup EXIT
"${compose[@]}" stop app-1 app-2
CRONKIT_ISOLATED_PRODUCER=1 go test -count=1 -v -timeout=25m ./tests/acceptance -run '^TestIsolatedProducer$'
"${compose[@]}" start app-1 app-2
CRONKIT_ISOLATED_CONSUMER=1 go test -count=1 -v -timeout=25m ./tests/acceptance -run '^TestIsolatedConsumer$'
