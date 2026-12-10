#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
trap 'docker compose start redis app-2' EXIT
docker compose stop app-2
sleep 35
docker compose logs --tail=20 app-1
docker compose start app-2
docker compose stop redis
sleep 65
docker compose logs --tail=30 app-1 app-2
echo 'Manual fault exercise: inspect execution states and instances in UI; not an automated assertion.'
