# Fault acceptance — phase 1

Run only against the disposable demo stack, serially, with both apps and the acceptance port override enabled.

```bash
docker compose -f compose.yaml -f compose.acceptance.yaml up -d --build
bash scripts/fault-acceptance-test.sh
```

The script stops app-2 and verifies a targeted execution on app-1, stops Redis before a Forbid claim and checks failed execution plus no handler entry, restores Redis and verifies execution, then stops Redis during a long-running handler and checks cooperative cancellation and eventual lost claim recovery. It verifies a subsequent successful execution. Cleanup attempts to restart services and restore the original long_running configuration (version increases). No volumes are deleted. Logs are scoped by time, job and container, not trigger ID; no unrelated executions may occur. The survivor test uses manual targeted execution, not scheduled-slot continuity. SIGKILL, MySQL outage, network partition and full-cluster recovery are deferred to phase 2. No exactly-once guarantee is asserted.
