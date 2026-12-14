#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
compose=(docker compose -p cronkit-soak -f compose.yaml -f compose.soak.yaml)
out="soak-results/$(date -u +%Y%m%dT%H%M%SZ)-$$"
mkdir -p "$out"
cleanup(){
 rc=$?
 trap - EXIT
 "${compose[@]}" logs --no-color >"$out/containers.log" 2>&1 || true
 "${compose[@]}" down >>"$out/cleanup.log" 2>&1 || { if [[ "$rc" == 0 ]]; then rc=1; fi; }
 printf 'exit_code=%s\n' "$rc" >"$out/result.txt"
 exit "$rc"
}
trap cleanup EXIT
"${compose[@]}" up -d --build --wait app-1 app-2
export SOAK_DSN="demo:${MYSQL_PASSWORD}@tcp(127.0.0.1:23306)/cronkit?parseTime=true&loc=UTC"
export CRONKIT_SOAK=1
go test -count=1 -v -timeout=26h ./tests/acceptance -run '^TestSoak$' | tee "$out/soak.log"
echo "Results: $out"
