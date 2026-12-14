#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
compose=(docker compose -p cronkit-soak -f compose.yaml -f compose.soak.yaml)
out="$(pwd)/soak-results/history-$(date -u +%Y%m%dT%H%M%SZ)-$$"
mkdir -p "$out"
cleanup(){
 local rc=$?
 trap - EXIT
 "${compose[@]}" logs --no-color >"$out/containers.log" 2>&1 || true
 "${compose[@]}" down >"$out/cleanup.log" 2>&1 || { if [[ "$rc" == 0 ]]; then rc=1; fi; }
 printf 'exit_code=%s\n' "$rc" >"$out/result.txt"
 exit "$rc"
}
trap cleanup EXIT
build=--build
if [[ "${SOAK_SKIP_BUILD:-0}" == 1 ]]; then
 build=--no-build
 echo "Reusing local images: caller must verify they match the tested application code."
fi
"${compose[@]}" up -d "$build" --wait app-1 app-2
for port in 28081 28082; do
 for ((i=0;i<45;i++)); do
  if curl -fsS --max-time 5 -u "admin:$ADMIN_PASSWORD" "http://127.0.0.1:$port/cron/api/v1/jobs" >/dev/null 2>&1; then break; fi
  sleep 1
 done
 curl -fsS --max-time 5 -u "admin:$ADMIN_PASSWORD" "http://127.0.0.1:$port/cron/api/v1/jobs" >/dev/null
done
export SOAK_DSN="demo:${MYSQL_PASSWORD}@tcp(127.0.0.1:23306)/cronkit?parseTime=true&loc=UTC"
export CRONKIT_HISTORY=1 HISTORY_REPORT="$out/history.json"
go test -count=1 -v -timeout=3m ./tests/acceptance -run '^TestHistoryGrowth$' | tee "$out/history.log"
python3 scripts/stability-summary.py "$out"
echo "Results: $out"
