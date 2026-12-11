#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
compose=(docker compose -f compose.yaml -f compose.acceptance.yaml)
base=http://localhost:18081/cron/api/v1
api(){ curl --max-time 10 -fsS -u "admin:$ADMIN_PASSWORD" "$@"; }
instance(){ api "$base/instances" | python3 -c 'import json,sys; rows=[x["id"] for x in json.load(sys.stdin)["items"] if not x["offline"] and x["state"]=="online" and x["id"].startswith(sys.argv[1]+"-")]; assert len(rows)==1,rows; print(rows[0])' "$1"; }
key="fault-storage-$(date +%s)-$$"
target(){ "${compose[@]}" exec -T -e CRONKIT_ACCEPTANCE_MODE=1 app-1 /usr/local/bin/demo acceptance-trigger "$1" "$2" "$key-$3"; }
wait_state(){
  local id=$1 owner=$2 state=$3 limit=$4 data
  for ((i=0;i<limit;i++)); do
    if ! data=$(api "$base/executions?trigger_id=$id" 2>/dev/null); then sleep 1; continue; fi
    if python3 -c 'import json,sys; r=json.loads(sys.argv[1])["items"]; sys.exit(0 if len(r)==1 and r[0]["instance_id"]==sys.argv[2] and r[0]["state"]==sys.argv[3] else 1)' "$data" "$owner" "$state"; then return 0; fi
    sleep 1
  done
  echo "expected $state: ${data:-unavailable}" >&2; return 1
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
mysql_ready(){
  for ((i=0;i<60;i++)); do
    if "${compose[@]}" exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -h 127.0.0.1 -u demo cronkit -N -e "SELECT 1"' >/dev/null 2>&1; then return 0; fi
    sleep 2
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
  "${compose[@]}" start mysql redis || rc=1
  mysql_ready || rc=1
  redis_ready || rc=1
  "${compose[@]}" start app-1 app-2 || rc=1
  ready "$base" && restore || rc=1
  exit "$rc"
}
trap cleanup EXIT
version=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["version"])' "$original")
api -H 'Origin: http://localhost:8080' -H 'Content-Type: application/json' -X PATCH -d "{\"expected_version\":\"$version\",\"schedule\":\"0 0 1 1 *\",\"timezone\":\"UTC\",\"enabled\":true}" "$base/jobs/long_running" >/dev/null
wait_log(){
  local app=$1 event=$2 limit=$3
  for ((i=0;i<limit;i++)); do
    if "${compose[@]}" logs --no-color --since "$since" "$app" | grep "job=long_running .*event=$event" >/dev/null; then return 0; fi
    sleep 1
  done
  echo "missing $event in $app" >&2; return 1
}
a=$(instance app-1)
b=$(instance app-2)
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
id=$(target long_running "$b" crash)
wait_state "$id" "$b" running 20
wait_log app-2 handler_start 15
# Compose kill sends SIGKILL, bypassing the graceful shutdown path.
"${compose[@]}" kill -s SIGKILL app-2
wait_state "$id" "$b" lost 100
test "$("${compose[@]}" logs --no-color --since "$since" app-2 | awk '/job=long_running .*event=handler_success/{n++} END{print n+0}')" = 0
echo "[PASS] SIGKILL leaves claim recoverable as lost"
id2=$(target long_running "$a" after-crash)
wait_state "$id2" "$a" success 100
echo "[PASS] surviving worker reacquires crashed worker lock"
"${compose[@]}" start app-2
ready http://localhost:18082/cron/api/v1
new_b=""
for ((i=0;i<45;i++)); do
  if new_b=$(instance app-2 2>/dev/null) && [[ "$new_b" != "$b" ]]; then break; fi
  sleep 2
done
test -n "$new_b"
test "$new_b" != "$b"
api "$base/instances" | python3 -c 'import json,sys; rows=json.load(sys.stdin)["items"]; assert any(x["id"]==sys.argv[1] and x["offline"] for x in rows)' "$b"
echo "[PASS] restarted worker has new identity and old instance is offline"
# A live handler must cancel when the durable claim cannot be renewed.
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
id=$(target long_running "$a" mysql-loss)
wait_state "$id" "$a" running 20
wait_log app-1 handler_start 15
"${compose[@]}" stop mysql
wait_log app-1 handler_cancelled 45
# Keep database unavailable across a full claim TTL.
sleep 35
test "$("${compose[@]}" logs --no-color --since "$since" app-1 | awk '/job=long_running .*event=handler_start/{n++} END{print n+0}')" = 1
test "$("${compose[@]}" logs --no-color --since "$since" app-1 | awk '/job=long_running .*event=handler_success/{n++} END{print n+0}')" = 0
# The direct enqueue command must fail while MySQL is down.
if target long_running "$a" mysql-unavailable; then
  echo "unexpected successful enqueue while MySQL is stopped" >&2; exit 1
fi
echo "[PASS] MySQL outage cancels active handler and rejects new enqueue"
"${compose[@]}" start mysql
mysql_ready
ready "$base"
wait_state "$id" "$a" lost 100
# Wait for heartbeat and worker polling to recover without restarting apps.
id=$(target daily_report "$a" mysql-restored)
wait_state "$id" "$a" success 90
id=$(target daily_report "$new_b" mysql-restored-peer)
wait_state "$id" "$new_b" success 90
echo "[PASS] MySQL recovery restores both workers and lost claim history"
