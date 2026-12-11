# Fault acceptance — phase 1

Run only against the disposable demo stack, serially, with both apps and the acceptance port override enabled.

```bash
docker compose -f compose.yaml -f compose.acceptance.yaml up -d --build
bash scripts/fault-acceptance-test.sh
```

The script stops app-2 and verifies a targeted execution on app-1, stops Redis before a Forbid claim and checks failed execution plus no handler entry, restores Redis and verifies execution, then stops Redis during a long-running handler and checks cooperative cancellation and eventual lost claim recovery. It verifies a subsequent successful execution. Cleanup attempts to restart services and restore the original long_running configuration (version increases). No volumes are deleted. Logs are scoped by time, job and container, not trigger ID; no unrelated executions may occur. The survivor test uses manual targeted execution, not scheduled-slot continuity. Network partition and full-worker recovery are covered by phase 3. No exactly-once guarantee is asserted.

## Phase 2 — worker crash and MySQL outage

```bash
bash scripts/fault-storage-test.sh
```

Uses SIGKILL on app-2 after observed handler entry, waits for the old execution to become lost, verifies app-1 can execute the same job, then checks the new app-2 identity and old offline identity. Stops MySQL during a running handler, checks cancellation and failed enqueue, restores MySQL and checks lost history and targeted success on both original live workers without restarting them. Cleanup starts MySQL, Redis and both apps and restores the long_running configuration. No data volumes are removed. Run serially on a disposable stack; expect several minutes. This does not prove arbitrary external side effects are exactly once or test a pending backlog during a network partition.

## Phase 3 — network isolation, worker restart and repeated faults

```bash
bash scripts/fault-cluster-test.sh
```

Requires Docker network connect/disconnect permissions and a single Compose network. Disconnects app-2 from its network during a handler, checks cancellation and lost recovery, verifies app-1 still executes, reconnects app-2 and verifies the same instance can execute. Stops both workers (providers remain up), enqueues an untargeted trigger via a one-shot store CLI, restarts workers and verifies configuration/history and backlog completion. Runs three Redis stop/start cycles, checking failed Forbid attempts without handler entry and subsequent successful execution. Cleanup attempts network reconnection, service restart and config restoration. Run only on a disposable isolated stack. This is full worker restart, not simultaneous provider crash; network isolation is total disconnection, not latency or asymmetric packet loss. Single execution assertions apply to sampled triggers, not arbitrary side effects or exactly-once semantics.
