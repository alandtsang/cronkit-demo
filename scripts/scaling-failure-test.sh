#!/usr/bin/env bash
# Run the real scaling script with mocked Docker; no live services touched.
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/scripts" "$tmp/bin"
cp scripts/scaling-performance-test.sh "$tmp/scripts/"
printf 'MYSQL_PASSWORD=mock\n' >"$tmp/.env"
cat >"$tmp/bin/docker" <<'MOCK'
#!/usr/bin/env bash
case " $* " in
 *" build app-1 "*) exit 37;;
 *" up -d "*) exit "${MOCK_RESTORE_RC:-0}";;
 *) exit 0;;
esac
MOCK
chmod +x "$tmp/bin/docker"
for restore in 0 1; do
 rc=0
 PATH="$tmp/bin:$PATH" MOCK_RESTORE_RC=$restore BENCHMARK_OUTPUT="$tmp/results-$restore" bash "$tmp/scripts/scaling-performance-test.sh" || rc=$?
 [[ "$rc" == 37 ]]
 grep -qx 'exit_code=37' "$tmp/results-$restore"/scaling-*/result.txt
 grep -qx "restore_exit_code=$restore" "$tmp/results-$restore"/scaling-*/result.txt
done
echo "PASS scaling failure status"
