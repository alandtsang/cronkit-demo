#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
compose=(docker compose -p cronkit-soak -f compose.yaml -f compose.soak.yaml)
out="soak-results/recovery-$(date -u +%Y%m%dT%H%M%SZ)-$$"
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
exec > >(tee "$out/recovery.log") 2>&1
build_flag=--build
if [[ "${CI_REUSE_IMAGE:-0}" == 1 ]]; then build_flag=--no-build; fi
"${compose[@]}" up -d "$build_flag" --wait app-1 app-2
export SOAK_DSN="demo:${MYSQL_PASSWORD}@tcp(127.0.0.1:23306)/cronkit?parseTime=true&loc=UTC"
export CRONKIT_RECOVERY=1
sql(){ "${compose[@]}" exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -N -B -u demo cronkit -e "$1"' sh "$1"; }
api(){ curl -fsS --max-time 5 -u "admin:$ADMIN_PASSWORD" "$@"; }
base=http://127.0.0.1:28081/cron/api/v1
ready(){ for ((i=0;i<45;i++)); do if api "$1/jobs" >/dev/null 2>&1; then return 0; fi; sleep 1; done; return 1; }
identity(){ curl -fsS --max-time 5 "http://127.0.0.1:$1/internal/soak" | python3 -c 'import json,sys;print(json.load(sys.stdin)["instance"])'; }
target(){ "${compose[@]}" exec -T -e CRONKIT_ACCEPTANCE_MODE=1 "$1" /usr/local/bin/demo acceptance-trigger "$2" "$3" "$4"; }
wait_state(){
 local id=$1 state=$2 owner=$3 data
 [[ "$id" =~ ^[a-f0-9]{32}$ ]]
 for ((i=0;i<60;i++)); do
  data=$(sql "SELECT CONCAT(t.state,':',e.state,':',e.instance_id) FROM cron_triggers t JOIN cron_executions e ON t.id=e.trigger_id WHERE t.namespace='cronkit-soak' AND t.id='$id'")
  if [[ "$data" == "completed:$state:$owner" ]]; then return 0; fi
  sleep 1
 done
 echo "unexpected terminal state: $data"; return 1
}
ready "$base"; ready http://127.0.0.1:28082/cron/api/v1
batch="recovery-$(date +%s)-$$"
export RECOVERY_BATCH="$batch"
# ST05: seed 100 durable triggers while both workers are offline.
"${compose[@]}" stop app-1 app-2
RECOVERY_PHASE=seed go test -count=1 -v -timeout=2m ./tests/acceptance -run '^TestRecoveryBatch$'
"${compose[@]}" start app-1 app-2
ready "$base"; ready http://127.0.0.1:28082/cron/api/v1
RECOVERY_PHASE=verify go test -count=1 -v -timeout=2m ./tests/acceptance -run '^TestRecoveryBatch$'
echo '[PASS] ST05 backlog drained'
# ST07: two Redis outages; Allow remains available, Forbid fails closed.
for cycle in 1 2; do
 a=$(identity 28081); b=$(identity 28082)
 "${compose[@]}" stop redis
 id=$(target app-1 bench_lock "$a" "$batch-down-$cycle")
 wait_state "$id" failed "$a"
 id2=$(target app-2 bench_fast "$b" "$batch-allow-$cycle")
 wait_state "$id2" success "$b"
 "${compose[@]}" start redis
 for ((i=0;i<30;i++)); do if [[ $("${compose[@]}" exec -T redis redis-cli ping 2>/dev/null || true) == PONG ]]; then break; fi; sleep 1; done
 test "$("${compose[@]}" exec -T redis redis-cli ping)" = PONG
 id3=$(target app-1 bench_lock "$a" "$batch-up-$cycle")
 wait_state "$id3" success "$a"
 wait_state "$id" failed "$a"
 echo "[PASS] ST07 Redis cycle $cycle"
done
# ST08: keep the peer online, verify its work during each restart.
for app in app-1 app-2; do
 if [[ "$app" == app-1 ]]; then port=28081; peer=app-2; peerport=28082; else port=28082; peer=app-1; peerport=28081; fi
 old=$(identity "$port"); survivor=$(identity "$peerport")
 "${compose[@]}" stop "$app"
 id=$(target "$peer" bench_fast "$survivor" "$batch-peer-$app")
 wait_state "$id" success "$survivor"
 "${compose[@]}" start "$app"
 ready "http://127.0.0.1:$port/cron/api/v1"
 new=$(identity "$port"); test "$new" != "$old"
 test "$(identity "$peerport")" = "$survivor"
 id2=$(target "$app" bench_fast "$new" "$batch-new-$app")
 wait_state "$id2" success "$new"
 wait_state "$id" success "$survivor"
 echo "[PASS] ST08 rolling restart $app"
done
# ST06: observe three consecutive slots of the existing heartbeat job.
# Use DB clock and start at the next full minute; no config mutation.
start=$(sql "SELECT DATE_FORMAT(DATE_ADD(DATE_FORMAT(UTC_TIMESTAMP(),'%Y-%m-%d %H:%i:00'),INTERVAL 1 MINUTE),'%Y-%m-%d %H:%i:%s')")
for ((i=0;i<200;i++)); do
 data=$(sql "SELECT t.scheduled_at,t.state,e.state,TIMESTAMPDIFF(MICROSECOND,t.scheduled_at,t.created_at) FROM cron_triggers t LEFT JOIN cron_executions e ON e.trigger_id=t.id WHERE t.namespace='cronkit-soak' AND t.job_name='heartbeat' AND t.trigger_type='scheduled' AND t.scheduled_at >= '$start' AND t.scheduled_at < DATE_ADD('$start',INTERVAL 3 MINUTE) ORDER BY t.scheduled_at")
 if python3 -c 'import sys; r=sys.argv[1].splitlines();sys.exit(0 if len(r)==3 and all(x.split("\t")[1:3]==["completed","success"] for x in r) else 1)' "$data"; then break; fi
 sleep 1
done
python3 - "$start" "$data" <<'PY'
import datetime,sys
start=datetime.datetime.fromisoformat(sys.argv[1])
rows=[r.split('\t') for r in sys.argv[2].splitlines()]
assert len(rows)==3,rows
for i,r in enumerate(rows):
    assert datetime.datetime.fromisoformat(r[0])==start+datetime.timedelta(minutes=i),r
    assert r[1:3]==['completed','success'],r
    assert 0<=int(r[3])<=5000000,r
print('[PASS] ST06 three exact scheduled slots, enqueue lag <=5s')
PY
echo '[PASS] phase 2 recovery acceptance'
