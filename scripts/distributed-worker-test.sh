#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
compose=(docker compose -f compose.yaml -f compose.acceptance.yaml)
base=http://localhost:18081/cron/api/v1
api(){ curl --max-time 10 -fsS -u "admin:$ADMIN_PASSWORD" "$@"; }
action(){ api -H 'Origin: http://localhost:8080' -X POST "$base/jobs/$1/$2" >/dev/null; }
instance(){ api "$base/instances" | python3 -c 'import json,sys; rows=[x["id"] for x in json.load(sys.stdin)["items"] if not x["offline"] and x["state"]=="online" and x["id"].startswith(sys.argv[1]+"-")]; assert len(rows)==1,rows; print(rows[0])' "$1"; }
a=$(instance app-1)
b=$(instance app-2)
key="worker-$(date +%s)-$$"
target(){ "${compose[@]}" exec -T -e CRONKIT_ACCEPTANCE_MODE=1 app-1 /usr/local/bin/demo acceptance-trigger "$1" "$2" "$key-$3"; }
row(){ api "$base/executions?trigger_id=$1"; }
wait_state(){
  local id=$1 owner=$2 state=$3 limit=$4 data
  for ((i=0;i<limit;i++)); do
    data=$(row "$id")
    if python3 -c 'import json,sys; rows=json.loads(sys.argv[1])["items"]; assert len(rows)<=1; assert not rows or rows[0]["instance_id"]==sys.argv[2]; sys.exit(0 if rows and rows[0]["state"]==sys.argv[3] else 1)' "$data" "$owner" "$state"; then return 0; fi
    sleep 1
  done
  echo "unexpected execution: $data" >&2; return 1
}
logs(){ "${compose[@]}" logs --no-color --since "$since" "$1"; }
count_event(){ logs "$1" | awk -v job="job=$2 " -v event="event=$3" 'index($0,job)&&index($0,event){n++} END{print n+0}'; }
wait_entry(){
  for ((i=0;i<15;i++)); do
    if [[ $(count_event "$1" "$2" handler_start) == "$3" ]]; then return 0; fi
    sleep 1
  done
  return 1
}
original_long=$(api "$base/jobs/long_running")
original_parallel=$(api "$base/jobs/parallel_demo")
restore(){
  local job=$1 original=$2 current payload
  current=$(api "$base/jobs/$job") || return 1
  payload=$(python3 -c 'import json,sys; o=json.loads(sys.argv[1]); c=json.loads(sys.argv[2]); print(json.dumps(dict(expected_version=c["version"],schedule=o["schedule"],timezone=o["timezone"],enabled=o["enabled"])))' "$original" "$current") || return 1
  api -H 'Origin: http://localhost:8080' -H 'Content-Type: application/json' -X PATCH -d "$payload" "$base/jobs/$job" >/dev/null
}
cleanup(){ local rc=$?; trap - EXIT; restore long_running "$original_long" || rc=1; restore parallel_demo "$original_parallel" || rc=1; exit "$rc"; }
trap cleanup EXIT
# Disable automatic interference, then enable both jobs with a rare schedule.
for job in long_running parallel_demo; do
  current=$(api "$base/jobs/$job")
  version=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["version"])' "$current")
  api -H 'Origin: http://localhost:8080' -H 'Content-Type: application/json' -X PATCH -d "{\"expected_version\":\"$version\",\"schedule\":\"0 0 1 1 *\",\"timezone\":\"UTC\",\"enabled\":true}" "$base/jobs/$job" >/dev/null
done
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
first=$(target long_running "$a" first)
wait_state "$first" "$a" running 20
wait_entry app-1 long_running 1
early=$(target long_running "$b" early)
wait_state "$early" "$b" skipped 15
sleep 35
wait_state "$first" "$a" running 1
late=$(target long_running "$b" late)
wait_state "$late" "$b" skipped 15
test "$(count_event app-2 long_running handler_start)" = 0
wait_state "$first" "$a" success 45
test "$(count_event app-1 long_running handler_success)" = 1
echo "[PASS] cross-instance contention before and after initial TTL"
next=$(target long_running "$b" next)
wait_state "$next" "$b" running 20
wait_entry app-2 long_running 1
wait_state "$next" "$b" success 85
test "$(count_event app-2 long_running handler_success)" = 1
echo "[PASS] other instance acquires released lock"
p=$(target parallel_demo "$a" parallel-a)
wait_entry app-1 parallel_demo 1
q=$(target parallel_demo "$b" parallel-b)
wait_entry app-2 parallel_demo 1
wait_state "$p" "$a" success 40
wait_state "$q" "$b" success 40
python3 -c 'import json,sys; a=json.loads(sys.argv[1])["items"][0]; b=json.loads(sys.argv[2])["items"][0]; from datetime import datetime; d=lambda x:datetime.fromisoformat(x.replace("Z","+00:00")); assert d(a["started_at"])<d(b["finished_at"]) and d(b["started_at"])<d(a["finished_at"])' "$(row "$p")" "$(row "$q")"
for app in app-1 app-2; do
  test "$(count_event "$app" parallel_demo handler_start)" = 1
  test "$(count_event "$app" parallel_demo handler_success)" = 1
done
echo "[PASS] Allow execution overlaps across two distinct workers"
