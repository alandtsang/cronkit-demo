#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
compose=(docker compose -p cronkit-soak -f compose.yaml -f compose.soak.yaml)
out="soak-results/$(date -u +%Y%m%dT%H%M%SZ)-$$"
mkdir -p "$out"
sampler=""
cleanup(){
 rc=$?
 trap - EXIT
 if [[ -n "$sampler" ]]; then kill "$sampler" 2>/dev/null || true; wait "$sampler" 2>/dev/null || true; fi
 "${compose[@]}" logs --no-color >"$out/containers.log" 2>&1 || true
 "${compose[@]}" down >>"$out/cleanup.log" 2>&1 || { if [[ "$rc" == 0 ]]; then rc=1; fi; }
 printf 'exit_code=%s\n' "$rc" >"$out/result.txt"
 exit "$rc"
}
trap cleanup EXIT
build_flag=--build
if [[ "${CI_REUSE_IMAGE:-0}" == 1 ]]; then build_flag=--no-build; fi
"${compose[@]}" up -d "$build_flag" --wait app-1 app-2
export SOAK_DSN="demo:${MYSQL_PASSWORD}@tcp(127.0.0.1:23306)/cronkit?parseTime=true&loc=UTC"
export CRONKIT_SOAK=1
(
 while true; do
  printf "SAMPLE %s\n" "$(date -u +%FT%TZ)"
  ids=$("${compose[@]}" ps -q app-1 app-2 mysql redis)
  if [[ -n "$ids" ]]; then docker stats --no-stream --format '{{json .}}' $ids; fi
  "${compose[@]}" exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -u root -N -B -e "SHOW GLOBAL STATUS LIKE \"Threads_connected\"; SHOW GLOBAL STATUS LIKE \"Threads_running\";"'
  "${compose[@]}" exec -T redis redis-cli INFO clients | tr -d '\r' | grep -E "^(connected_clients|blocked_clients):"
  sleep 10
 done
) >"$out/resources.log" 2>&1 &
sampler=$!
go test -count=1 -v -timeout=26h ./tests/acceptance -run '^TestSoak$' | tee "$out/soak.log"
kill -0 "$sampler"
kill "$sampler" 2>/dev/null || true
wait "$sampler" 2>/dev/null || true
sampler=""
python3 scripts/soak-report.py "$out"
echo "Results: $out"
