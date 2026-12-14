#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
export BENCHMARK_JOBS="${BENCHMARK_JOBS:-1}"
export BENCHMARK_POLL_MS="${BENCHMARK_POLL_MS:-2000}"
[[ "$BENCHMARK_JOBS" =~ ^(1|10|100)$ ]]
export BENCHMARK_WORKERS="${BENCHMARK_WORKERS:-4}"
export BENCHMARK_POOL="${BENCHMARK_POOL:-20}"
export BENCHMARK_INSTANCES="${BENCHMARK_INSTANCES:-2}"
[[ "$BENCHMARK_INSTANCES" =~ ^(1|2|4|8)$ ]]
[[ "$BENCHMARK_WORKERS" =~ ^(1|2|4|8|16)$ ]]
[[ "$BENCHMARK_POOL" =~ ^(10|20|40|80)$ ]]
compose=(docker compose -f compose.yaml -f compose.acceptance.yaml -f compose.performance.yaml)
export BENCHMARK_DSN="demo:${MYSQL_PASSWORD}@tcp(127.0.0.1:13306)/cronkit?parseTime=true&loc=UTC"
export BENCHMARK_BATCH="scaling-$(date +%s)-$$"
out="${BENCHMARK_OUTPUT:-benchmark-results}/$BENCHMARK_BATCH"
mkdir -p "$out"
sampler=""
cleanup(){
 local rc=$1
 local restore_rc=0
 trap - EXIT
 rm -f "$override" || restore_rc=1
 compose=("${base[@]}")
 if [[ -n "$sampler" ]]; then kill "$sampler" 2>/dev/null || true; wait "$sampler" 2>/dev/null || true; fi
 "${compose[@]}" stop app-1 app-2 || restore_rc=1
 "${compose[@]}" rm -f app-1 app-2 || restore_rc=1
 BENCHMARK_WORKERS=4 docker compose -f compose.yaml -f compose.acceptance.yaml -f compose.performance.yaml up -d --no-build app-1 app-2 nginx || restore_rc=1
 if [[ "$rc" == 0 && "$restore_rc" != 0 ]]; then rc=$restore_rc; fi
 printf 'exit_code=%s\nrestore_exit_code=%s\n' "$rc" "$restore_rc" >"$out/result.txt"
 exit "$rc"
}
# Scale app-1 without its fixed acceptance port, using a temporary override
# with Compose !reset (requires recent Compose).
override=$(mktemp)
cat >"$override" <<'YAML'
services:
  app-1:
    ports: !reset []
YAML
base=("${compose[@]}")
compose+=(-f "$override")
trap 'cleanup "$?"' EXIT
"${base[@]}" stop nginx app-1 app-2
"${base[@]}" rm -f app-1 app-2
trap 'cleanup "$?"' EXIT
# Build before timing; keep MySQL and Redis running.
if [[ "${CI_REUSE_IMAGE:-0}" != 1 ]]; then "${compose[@]}" build app-1; fi
mysql_query(){
 "${compose[@]}" exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -u root -N -B -e "$1"' sh "$1"
}
snapshot(){
 local label=$1
 if [[ "${BENCHMARK_DIAGNOSTICS:-0}" == 1 ]]; then
  mysql_query "SELECT CONCAT(COALESCE(SCHEMA_NAME,'<none>'),':',DIGEST), COUNT_STAR, SUM_TIMER_WAIT, SUM_ROWS_EXAMINED, SUM_LOCK_TIME, DIGEST_TEXT FROM performance_schema.events_statements_summary_by_digest WHERE (SCHEMA_NAME='cronkit' OR SCHEMA_NAME IS NULL) AND DIGEST IS NOT NULL" >"$out/$label.digest.tsv" 2>>"$out/diagnostic-errors.log"
  if [[ ! -s "$out/$label.digest.tsv" ]]; then echo "Empty digest snapshot: $label" | tee -a "$out/diagnostic-errors.log" >&2; return 1; fi
 fi
 "${compose[@]}" exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -u root -N -B -e "SHOW GLOBAL STATUS"' >"$out/$label.mysql.tsv"
 "${compose[@]}" exec -T redis redis-cli INFO >"$out/$label.redis.txt"
}
printf 'instances=%s workers_per_instance=%s producer_pool=%s requests=%s concurrency=%s\n' "$BENCHMARK_INSTANCES" "$BENCHMARK_WORKERS" "$BENCHMARK_POOL" "${QUEUE_REQUESTS:-100}" "${QUEUE_CONCURRENCY:-10}" | tee "$out/config.txt"
printf "jobs=%s poll_ms=%s\n" "$BENCHMARK_JOBS" "$BENCHMARK_POLL_MS" >>"$out/config.txt"
docker version >"$out/docker-version.txt"
docker info --format 'CPUs={{.NCPU}} Memory={{.MemTotal}}' >"$out/resources.txt"
sample(){
 while true; do
  printf '%s\n' "$(date -u +%FT%TZ)"
  ids=$("${compose[@]}" ps -q --status running)
  if [[ -n "$ids" ]]; then docker stats --no-stream --format '{{json .}}' $ids; fi
  if [[ "${BENCHMARK_DIAGNOSTICS:-0}" == 1 ]]; then
   { date -u +%FT%TZ; mysql_query "SELECT r.OBJECT_NAME,r.INDEX_NAME,r.LOCK_MODE,b.LOCK_MODE,COUNT(*) FROM performance_schema.data_lock_waits w JOIN performance_schema.data_locks r ON r.ENGINE_LOCK_ID=w.REQUESTING_ENGINE_LOCK_ID JOIN performance_schema.data_locks b ON b.ENGINE_LOCK_ID=w.BLOCKING_ENGINE_LOCK_ID WHERE r.OBJECT_SCHEMA='cronkit' GROUP BY 1,2,3,4"; } >>"$out/locks.tsv" 2>&1
  fi
  sleep 2
 done
}
sample >"$out/docker-stats.jsonl" 2>&1 & sampler=$!
if [[ "${BENCHMARK_DIAGNOSTICS:-0}" == 1 ]]; then
 mysql_query "SELECT NAME, ENABLED, TIMED FROM performance_schema.setup_instruments WHERE NAME LIKE 'statement/%'; SELECT NAME, ENABLED FROM performance_schema.setup_consumers WHERE NAME LIKE '%statement%' OR NAME='statements_digest'" >"$out/instrumentation.tsv" 2>>"$out/diagnostic-errors.log"
fi
snapshot producer-before
CRONKIT_ISOLATED_PRODUCER=1 go test -count=1 -v -timeout=25m ./tests/acceptance -run '^TestIsolatedProducer$' | tee "$out/producer.log"
snapshot producer-after
if [[ "${BENCHMARK_DIAGNOSTICS:-0}" == 1 ]]; then
 mysql_query "USE cronkit; EXPLAIN FORMAT=JSON SELECT * FROM cron_triggers WHERE namespace='cronkit-benchmark' AND state='pending' AND available_at<=UTC_TIMESTAMP(6) AND (target_instance='' OR target_instance='diagnostic-instance') AND job_name IN ('bench_noop') ORDER BY available_at,id LIMIT 1 FOR UPDATE SKIP LOCKED" >"$out/claim-explain.txt" 2>>"$out/diagnostic-errors.log"
fi
snapshot consumer-before
"${compose[@]}" up -d --no-deps --no-build --scale "app-1=$BENCHMARK_INSTANCES" app-1
CRONKIT_ISOLATED_CONSUMER=1 go test -count=1 -v -timeout=25m ./tests/acceptance -run '^TestIsolatedConsumer$' | tee "$out/consumer.log"
snapshot consumer-after
if ! kill -0 "$sampler" 2>/dev/null; then echo "Resource sampler exited early" | tee -a "$out/diagnostic-errors.log" >&2; exit 1; fi
python3 - "$out" <<'PY'
import pathlib,sys
p=pathlib.Path(sys.argv[1])
keys=['Innodb_row_lock_waits','Innodb_row_lock_time','Innodb_deadlocks','Innodb_rows_read','Innodb_rows_inserted','Innodb_rows_updated','Innodb_buffer_pool_reads','Innodb_buffer_pool_read_requests','Com_commit','Com_rollback']
def read(name):
    return dict(line.split('\t',1) for line in (p/name).read_text().splitlines() if '\t' in line)
for phase in ['producer','consumer']:
    a,b=read(phase+'-before.mysql.tsv'),read(phase+'-after.mysql.tsv')
    for k in keys:
        if k in a and k in b:
            print('MYSQL',phase,k,int(b[k])-int(a[k]))
PY
if [[ "${BENCHMARK_DIAGNOSTICS:-0}" == 1 ]]; then
 [[ -s "$out/locks.tsv" && -s "$out/claim-explain.txt" ]]
 python3 scripts/diagnostic-summary.py "$out" | tee "$out/diagnostic-summary.txt"
fi
echo "Diagnostics: $out"
