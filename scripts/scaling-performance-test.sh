#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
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
 local rc=$?
 trap - EXIT
 if [[ -n "$sampler" ]]; then kill "$sampler" 2>/dev/null || true; wait "$sampler" 2>/dev/null || true; fi
 "${compose[@]}" stop app-1 app-2 || rc=1
 "${compose[@]}" rm -f app-1 app-2 || rc=1
 BENCHMARK_WORKERS=4 docker compose -f compose.yaml -f compose.acceptance.yaml -f compose.performance.yaml up -d --no-build app-1 app-2 nginx || rc=1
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
trap 'rm -f "$override"; compose=("${base[@]}"); cleanup' EXIT
"${base[@]}" stop nginx app-1 app-2
"${base[@]}" rm -f app-1 app-2
trap 'rm -f "$override"; compose=("${base[@]}"); cleanup' EXIT
# Build before timing; keep MySQL and Redis running.
"${compose[@]}" build app-1
snapshot(){
 local label=$1
 "${compose[@]}" exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -u root -N -B -e "SHOW GLOBAL STATUS"' >"$out/$label.mysql.tsv"
 "${compose[@]}" exec -T redis redis-cli INFO >"$out/$label.redis.txt"
}
printf 'instances=%s workers_per_instance=%s producer_pool=%s requests=%s concurrency=%s\n' "$BENCHMARK_INSTANCES" "$BENCHMARK_WORKERS" "$BENCHMARK_POOL" "${QUEUE_REQUESTS:-100}" "${QUEUE_CONCURRENCY:-10}" | tee "$out/config.txt"
docker version >"$out/docker-version.txt"
docker info --format 'CPUs={{.NCPU}} Memory={{.MemTotal}}' >"$out/resources.txt"
sample(){
 while true; do
  printf '%s\n' "$(date -u +%FT%TZ)"
  ids=$("${compose[@]}" ps -q --status running)
  if [[ -n "$ids" ]]; then docker stats --no-stream --format '{{json .}}' $ids; fi
  sleep 2
 done
}
sample >"$out/docker-stats.jsonl" 2>&1 & sampler=$!
snapshot producer-before
CRONKIT_ISOLATED_PRODUCER=1 go test -count=1 -v -timeout=25m ./tests/acceptance -run '^TestIsolatedProducer$' | tee "$out/producer.log"
snapshot producer-after
snapshot consumer-before
"${compose[@]}" up -d --no-deps --no-build --scale "app-1=$BENCHMARK_INSTANCES" app-1
CRONKIT_ISOLATED_CONSUMER=1 go test -count=1 -v -timeout=25m ./tests/acceptance -run '^TestIsolatedConsumer$' | tee "$out/consumer.log"
snapshot consumer-after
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
echo "Diagnostics: $out"
