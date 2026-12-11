#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a
source .env
set +a
compose=(docker compose -f compose.yaml -f compose.acceptance.yaml)
a=http://localhost:18081/cron/api/v1
b=http://localhost:18082/cron/api/v1
job=daily_report
api() { curl --max-time 10 -fsS -u "admin:$ADMIN_PASSWORD" "$@"; }
read_job() { api "$1/jobs/$job"; }
patch() {
  api -H 'Origin: http://localhost:8080' -H 'Content-Type: application/json' -X PATCH -d "$2" "$1/jobs/$job"
}
sql() {
  "${compose[@]}" exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -N -B -u demo cronkit -e "$1"' sh "$1"
}
original=$(read_job "$a")
restore() {
  local current payload
  current=$(read_job "$a") || return 1
  payload=$(python3 -c 'import json,sys; o=json.loads(sys.argv[1]); c=json.loads(sys.argv[2]); print(json.dumps(dict(expected_version=c["version"],schedule=o["schedule"],timezone=o["timezone"],enabled=o["enabled"])))' "$original" "$current") || return 1
  patch "$a" "$payload" >/dev/null
}
cleanup() {
  local rc=$?
  trap - EXIT
  if ! restore; then echo "ERROR: configuration restoration failed; restore daily_report manually" >&2; rc=1; fi
  exit "$rc"
}
trap cleanup EXIT
version=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["version"])' "$original")
updated=$(patch "$a" "{\"expected_version\":\"$version\",\"schedule\":\"* * * * *\",\"timezone\":\"UTC\",\"enabled\":true}")
version=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["version"])' "$updated")
[[ "$version" =~ ^[0-9]+$ ]]
where="namespace='cronkit-demo' AND job_name='daily_report' AND trigger_type='scheduled' AND config_version=$version"
# Observe two distinct nominal slots, not merely execution timestamps.
echo "[INFO] waiting for two scheduled slots"
for ((i=0;i<155;i++)); do
  count=$(sql "SELECT COUNT(DISTINCT scheduled_at) FROM cron_triggers WHERE $where")
  if (( count >= 2 )); then break; fi
  sleep 1
done
test "$count" -ge 2
# Allow both schedulers to finish processing the latest slot.
sleep 6
duplicates=$(sql "SELECT COUNT(*) FROM (SELECT scheduled_at FROM cron_triggers WHERE $where GROUP BY scheduled_at HAVING COUNT(*) <> 1) d")
test "$duplicates" = 0
completed=$(sql "SELECT COUNT(*) FROM cron_triggers t JOIN cron_executions e ON e.trigger_id=t.id WHERE t.namespace='cronkit-demo' AND t.job_name='daily_report' AND t.trigger_type='scheduled' AND t.config_version=$version AND e.state='success'")
test "$completed" -ge 1
echo "[PASS] scheduled slots unique and executed under updated configuration"
paused=$(api -H 'Origin: http://localhost:8080' -X POST "$b/jobs/$job/pause")
paused_version=$(python3 -c 'import json,sys; j=json.loads(sys.argv[1]); assert not j["enabled"]; print(j["version"])' "$paused")
# Ignore slots nominally due before pause; observe a full future minute.
cutoff=$(sql "SELECT DATE_FORMAT(UTC_TIMESTAMP(6) + INTERVAL 5 SECOND,'%Y-%m-%d %H:%i:%s.%f')")
sleep 70
test "$(sql "SELECT COUNT(*) FROM cron_triggers WHERE namespace='cronkit-demo' AND job_name='daily_report' AND trigger_type='scheduled' AND scheduled_at > '$cutoff'")" = 0
echo "[PASS] no new scheduled slots after pause"
history_id=$(sql "SELECT e.id FROM cron_executions e JOIN cron_triggers t ON t.id=e.trigger_id WHERE t.namespace='cronkit-demo' AND t.job_name='daily_report' AND t.config_version=$version AND e.state='success' LIMIT 1")
test -n "$history_id"
before=$(api "$a/executions/$history_id")
"${compose[@]}" restart app-1 app-2
for endpoint in "$a" "$b"; do
  ready=0
  for ((i=0;i<60;i++)); do
    if current=$(read_job "$endpoint" 2>/dev/null); then ready=1; break; fi
    sleep 2
  done
  test "$ready" = 1
  python3 -c 'import json,sys; j=json.loads(sys.argv[1]); p=json.loads(sys.argv[2]); assert all(j[k]==p[k] for k in ("name","schedule","timezone","enabled","version"))' "$current" "$paused"
  after=$(api "$endpoint/executions/$history_id")
  python3 -c 'import json,sys; assert json.loads(sys.argv[1])==json.loads(sys.argv[2])' "$before" "$after"
done
echo "[PASS] config version and execution history survive both app restarts"
