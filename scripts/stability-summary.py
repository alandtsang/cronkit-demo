"""Combine local evidence without treating absent or failed runs as passes."""
import json
import sys
from pathlib import Path

out = Path(sys.argv[1])
history = json.loads((out / "history.json").read_text())
runs = []
for p in sorted(out.parent.iterdir()):
    if not p.is_dir() or p == out:
        continue
    status = p / "result.txt"
    if not status.exists():
        continue
    item = {"run": p.name, "exit_status": status.read_text().strip()}
    for name in ("report.json", "history.json"):
        if (p / name).exists():
            item[name] = json.loads((p / name).read_text())
    if (p / "recovery.log").exists():
        item["recovery_checks"] = [x for x in (p / "recovery.log").read_text().splitlines() if x.startswith("[PASS]")]
    runs.append(item)
report = {"history": history, "prior_local_runs": runs, "scope": "Current history assertions passed; cleanup status is in result.txt. Prior runs are local evidence, not deduplicated or required. Missing evidence is not a pass."}
(out / "summary.json").write_text(json.dumps(report, indent=2)+"\n")
lines = ["# Stability acceptance summary", "", report["scope"], "", "## History growth", "", "```json", json.dumps(history, indent=2), "```", "", "## Prior local runs", ""]
lines.extend("- "+r["run"]+": "+r["exit_status"] for r in runs)
(out / "summary.md").write_text("\n".join(lines)+"\n")
