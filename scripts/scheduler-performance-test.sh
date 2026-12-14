#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
compose=(docker compose -f compose.yaml -f compose.acceptance.yaml -f compose.performance.yaml)
base=http://localhost:18081/cron/api/v1
job=bench_noop
api(){ curl -fsS --max-time 10 -u "admin:$ADMIN_PASSWORD" "$@"; }
sql(){ "${compose[@]}" exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -N -B -u demo cronkit -e "$1"' sh "$1"; }
patch(){ api -X PATCH -H 'Origin: http://localhost:8080' -H 'Content-Type: application/json' -d "$1" "$base/jobs/$job"; }
for ((i=0;i<60;i++)); do if original=$(api "$base/jobs/$job" 2>/dev/null); then break; fi; sleep 2; done
test -n "${original:-}"
test "$(sql "SELECT COUNT(*) FROM cron_triggers WHERE namespace='cronkit-benchmark' AND job_name='$job' AND state IN ('pending','claimed')")" = 0
restore(){
 local current payload
 current=$(api "$base/jobs/$job") || return 1
 payload=$(python3 -c 'import json,sys; o=json.loads(sys.argv[1]); c=json.loads(sys.argv[2]); print(json.dumps(dict(expected_version=c["version"],schedule=o["schedule"],timezone=o["timezone"],enabled=o["enabled"])))' "$original" "$current") || return 1
 patch "$payload" >/dev/null
}
cleanup(){ local rc=$?; trap - EXIT; restore || rc=1; exit "$rc"; }
trap cleanup EXIT
version=$(python3 -c 'import json,sys;print(json.loads(sys.argv[1])["version"])' "$original")
updated=$(patch "{\"expected_version\":\"$version\",\"schedule\":\"* * * * *\",\"timezone\":\"UTC\",\"enabled\":true}")
version=$(python3 -c 'import json,sys;print(json.loads(sys.argv[1])["version"])' "$updated")
[[ "$version" =~ ^[0-9]+$ ]]
where="namespace='cronkit-benchmark' AND job_name='$job' AND config_version=$version AND trigger_type='scheduled'"
for ((i=0;i<200;i++)); do
 count=$(sql "SELECT COUNT(*) FROM cron_triggers WHERE $where AND state='completed'")
 if ((count>=3)); then break; fi
 sleep 1
done
test "$count" -ge 3
data=$(sql "SELECT t.scheduled_at,TIMESTAMPDIFF(MICROSECOND,t.scheduled_at,t.created_at),TIMESTAMPDIFF(MICROSECOND,t.created_at,e.started_at),e.state FROM cron_triggers t JOIN cron_executions e ON e.trigger_id=t.id WHERE t.namespace='cronkit-benchmark' AND t.job_name='$job' AND t.config_version=$version AND t.trigger_type='scheduled' AND t.state='completed' ORDER BY t.scheduled_at")
python3 - "$data" <<'PY'
import sys, math, datetime
rows=[r.split('\t') for r in sys.argv[1].splitlines()]
assert len(rows)>=3
slots=[datetime.datetime.fromisoformat(r[0]) for r in rows]
assert len(set(slots))==len(slots)
assert all((b-a).total_seconds()==60 for a,b in zip(slots,slots[1:])), slots
assert all(r[3]=='success' for r in rows)
for label,index in [('schedule_to_enqueue',1),('enqueue_to_claim',2)]:
    vals=sorted(int(r[index])/1000 for r in rows)
    assert min(vals)>=0, vals
    print(f'SCHEDULER {label} samples={len(vals)} p50_ms={vals[math.ceil(len(vals)*.5)-1]:.3f} max_ms={max(vals):.3f}')
print('[PASS] consecutive scheduled slots unique and successful')
PY
