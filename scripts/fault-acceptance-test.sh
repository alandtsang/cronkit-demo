#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
compose=(docker compose -f compose.yaml -f compose.acceptance.yaml)
base=http://localhost:18081/cron/api/v1
api(){ curl --max-time 10 -fsS -u "admin:$ADMIN_PASSWORD" "$@"; }
instance(){ api "$base/instances" | python3 -c 'import json,sys; rows=[x["id"] for x in json.load(sys.stdin)["items"] if not x["offline"] and x["state"]=="online" and x["id"].startswith(sys.argv[1]+"-")]; assert len(rows)==1,rows; print(rows[0])' "$1"; }
key="fault-$(date +%s)-$$"
target(){ "${compose[@]}" exec -T -e CRONKIT_ACCEPTANCE_MODE=1 app-1 /usr/local/bin/demo acceptance-trigger "$1" "$2" "$key-$3"; }
wait_state(){
  local id=$1 owner=$2 state=$3 limit=$4 data
  for ((i=0;i<limit;i++)); do
    data=$(api "$base/executions?trigger_id=$id")
    if python3 -c 'import json,sys; r=json.loads(sys.argv[1])["items"]; sys.exit(0 if len(r)==1 and r[0]["instance_id"]==sys.argv[2] and r[0]["state"]==sys.argv[3] else 1)' "$data" "$owner" "$state"; then return 0; fi
    sleep 1
  done
  echo "expected $state: $data" >&2; return 1
}
ready(){
  for ((i=0;i<60;i++)); do
    if api "$1/jobs" >/dev/null 2>&1; then return 0; fi
    sleep 2
  done
  return 1
}
redis_ready(){
  for ((i=0;i<30;i++)); do
    if [[ $("${compose[@]}" exec -T redis redis-cli ping 2>/dev/null) == PONG ]]; then return 0; fi
    sleep 1
  done
  return 1
}
original=$(api "$base/jobs/long_running")
restore(){
  local current payload
  current=$(api "$base/jobs/long_running") || return 1
  payload=$(python3 -c 'import json,sys; o=json.loads(sys.argv[1]); c=json.loads(sys.argv[2]); print(json.dumps(dict(expected_version=c["version"],schedule=o["schedule"],timezone=o["timezone"],enabled=o["enabled"])))' "$original" "$current") || return 1
  api -H 'Origin: http://localhost:8080' -H 'Content-Type: application/json' -X PATCH -d "$payload" "$base/jobs/long_running" >/dev/null
}
cleanup(){
  local rc=$?
  trap - EXIT
  "${compose[@]}" start redis || rc=1
  redis_ready || rc=1
  "${compose[@]}" start app-1 app-2 || rc=1
  ready "$base" && restore || rc=1
  exit "$rc"
}
trap cleanup EXIT
version=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["version"])' "$original")
api -H 'Origin: http://localhost:8080' -H 'Content-Type: application/json' -X PATCH -d "{\"expected_version\":\"$version\",\"schedule\":\"0 0 1 1 *\",\"timezone\":\"UTC\",\"enabled\":true}" "$base/jobs/long_running" >/dev/null
a=$(instance app-1)
"${compose[@]}" stop app-2
id=$(target daily_report "$a" survivor)
wait_state "$id" "$a" success 30
echo "[PASS] surviving instance executes while peer is stopped"
"${compose[@]}" start app-2
ready http://localhost:18082/cron/api/v1
# Redis unavailable before claim: Forbid must fail without entering handler.
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
"${compose[@]}" stop redis
id=$(target long_running "$a" redis-down)
wait_state "$id" "$a" failed 60
test "$("${compose[@]}" logs --no-color --since "$since" app-1 | awk '/job=long_running .*event=handler_start/{n++} END{print n+0}')" = 0
echo "[PASS] Redis outage prevents Forbid handler entry"
"${compose[@]}" start redis
redis_ready
id=$(target daily_report "$a" redis-restored)
wait_state "$id" "$a" success 40
echo "[PASS] execution resumes after Redis recovery"
# Observe actual handler entry before interrupting its lease renewals.
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
id=$(target long_running "$a" renew-loss)
wait_state "$id" "$a" running 20
entered=0
for ((i=0;i<15;i++)); do
  if "${compose[@]}" logs --no-color --since "$since" app-1 | grep 'job=long_running .*event=handler_start' >/dev/null; then entered=1; break; fi
  sleep 1
done
test "$entered" = 1
"${compose[@]}" stop redis
cancelled=0
for ((i=0;i<40;i++)); do
  if "${compose[@]}" logs --no-color --since "$since" app-1 | grep 'job=long_running .*event=handler_cancelled' >/dev/null; then cancelled=1; break; fi
  sleep 1
done
test "$cancelled" = 1
test "$("${compose[@]}" logs --no-color --since "$since" app-1 | awk '/job=long_running .*event=handler_success/{n++} END{print n+0}')" = 0
# Lost is recovered from the expired durable claim; do not assume immediate finalization.
wait_state "$id" "$a" lost 90
echo "[PASS] lease renewal failure cancels handler and claim recovers as lost"
"${compose[@]}" start redis
redis_ready
id=$(target daily_report "$a" final)
wait_state "$id" "$a" success 40
echo "[PASS] worker executes after repeated Redis recovery"
