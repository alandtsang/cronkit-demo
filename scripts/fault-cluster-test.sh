#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
compose=(docker compose -f compose.yaml -f compose.acceptance.yaml)
base=http://localhost:18081/cron/api/v1
api(){ curl --max-time 10 -fsS -u "admin:$ADMIN_PASSWORD" "$@"; }
instance(){ api "$base/instances" | python3 -c 'import json,sys; rows=[x["id"] for x in json.load(sys.stdin)["items"] if not x["offline"] and x["state"]=="online" and x["id"].startswith(sys.argv[1]+"-")]; assert len(rows)==1,rows; print(rows[0])' "$1"; }
key="fault-cluster-$(date +%s)-$$"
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
container=$("${compose[@]}" ps -q app-2)
test -n "$container"
network=$(docker inspect "$container" --format '{{range $k, $v := .NetworkSettings.Networks}}{{println $k}}{{end}}')
test -n "$network"
test "$(printf '%s\n' "$network" | wc -l | tr -d ' ')" = 1
reconnect(){
  if docker inspect "$container" --format '{{json .NetworkSettings.Networks}}' | python3 -c 'import json,sys; sys.exit(0 if sys.argv[1] in json.load(sys.stdin) else 1)' "$network"; then return 0; fi
  docker network connect --alias app-2 "$network" "$container"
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
  reconnect || rc=1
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
# Isolate app-2 from both providers while app-1 remains connected.
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
id=$(target long_running "$b" partition)
wait_state "$id" "$b" running 20
wait_log app-2 handler_start 15
docker network disconnect "$network" "$container"
wait_log app-2 handler_cancelled 45
wait_state "$id" "$b" lost 100
test "$("${compose[@]}" logs --no-color --since "$since" app-2 | awk '/job=long_running .*event=handler_success/{n++} END{print n+0}')" = 0
id2=$(target daily_report "$a" partition-survivor)
wait_state "$id2" "$a" success 40
reconnect
ready http://localhost:18082/cron/api/v1
id3=$(target daily_report "$b" partition-restored)
wait_state "$id3" "$b" success 90
echo "[PASS] isolated worker cancels, peer survives, network reconnect restores worker"
# Preserve a completed record and enqueue an untargeted trigger while both workers are stopped.
before=$(api "$base/executions?trigger_id=$id3")
job_before=$(api "$base/jobs/long_running")
"${compose[@]}" stop app-1 app-2
# Run the existing store-backed CLI in a one-shot container; no scheduler runs there.
pending=$("${compose[@]}" run --rm --no-deps -T -e CRONKIT_ACCEPTANCE_MODE=1 app-1 acceptance-trigger daily_report "" "$key-backlog")
"${compose[@]}" start app-1 app-2
ready "$base"
ready http://localhost:18082/cron/api/v1
new_a=""; new_b=""
for ((i=0;i<45;i++)); do
  if new_a=$(instance app-1 2>/dev/null) && new_b=$(instance app-2 2>/dev/null) && [[ "$new_a" != "$a" && "$new_b" != "$b" ]]; then break; fi
  sleep 2
done
test -n "$new_a"; test -n "$new_b"
test "$new_a" != "$a"
test "$new_b" != "$b"
after=$(api "$base/executions?trigger_id=$id3")
python3 -c 'import json,sys; assert json.loads(sys.argv[1])==json.loads(sys.argv[2])' "$before" "$after"
python3 -c 'import json,sys; assert json.loads(sys.argv[1])==json.loads(sys.argv[2])' "$job_before" "$(api "$base/jobs/long_running")"
wait_any(){
  local id=$1 data
  for ((i=0;i<90;i++)); do
    data=$(api "$base/executions?trigger_id=$id")
    if python3 -c 'import json,sys; r=json.loads(sys.argv[1])["items"]; sys.exit(0 if len(r)==1 and r[0]["state"]=="success" and r[0]["instance_id"] in sys.argv[2:] else 1)' "$data" "$new_a" "$new_b"; then return 0; fi
    sleep 1
  done
  echo "backlog not completed: $data" >&2; return 1
}
wait_any "$pending"
echo "[PASS] full worker restart preserves config/history and drains pending trigger"
# Repeated Redis outages: distinct trigger IDs and exact single execution per trigger.
for cycle in 1 2 3; do
  since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  "${compose[@]}" stop redis
  failed=$(target long_running "$new_a" "cycle-$cycle-down")
  wait_state "$failed" "$new_a" failed 60
  test "$("${compose[@]}" logs --no-color --since "$since" app-1 | awk '/job=long_running .*event=handler_start/{n++} END{print n+0}')" = 0
  "${compose[@]}" start redis
  redis_ready
  recovered=$(target daily_report "$new_b" "cycle-$cycle-up")
  wait_state "$recovered" "$new_b" success 60
  wait_state "$failed" "$new_a" failed 1
  echo "[PASS] Redis fault/recovery cycle $cycle"
done
