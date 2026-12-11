#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a
base=http://localhost:8080/cron/api/v1
for i in $(seq 1 60); do if curl -fsS -u "admin:$ADMIN_PASSWORD" "$base/jobs" >/dev/null; then break; fi; sleep 2; done
curl -fsS -u "admin:$ADMIN_PASSWORD" "$base/jobs" | python3 -c 'import json,sys; assert len(json.load(sys.stdin)["items"])==8'
code=$(curl -s -o /dev/null -w '%{http_code}' -u "viewer:$VIEWER_PASSWORD" -H 'Origin: http://localhost:8080' -H 'Idempotency-Key: smoke' -X POST "$base/jobs/daily_report/trigger"); test "$code" = 403
code=$(curl -s -o /dev/null -w '%{http_code}' -u "operator:$OPERATOR_PASSWORD" -H 'Idempotency-Key: smoke' -X POST "$base/jobs/daily_report/trigger"); test "$code" = 403
key="smoke-$(date +%s)-$$"
trigger(){ curl -fsS -u "operator:$OPERATOR_PASSWORD" -H 'Origin: http://localhost:8080' -H "Idempotency-Key: $key" -X POST "$base/jobs/daily_report/trigger" | python3 -c 'import json,sys;print(json.load(sys.stdin)["trigger_id"])'; }
a=$(trigger); b=$(trigger); test "$a" = "$b"
for i in $(seq 1 30); do if curl -fsS -u "admin:$ADMIN_PASSWORD" "$base/executions?trigger_id=$a" | python3 -c 'import json,sys; sys.exit(0 if any(x["state"]=="success" for x in json.load(sys.stdin)["items"]) else 1)'; then echo "smoke passed: $a"; exit 0; fi; sleep 1; done
exit 1
