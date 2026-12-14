"""Summarize a completed soak run; trend warnings are not leak diagnoses."""
import json
import re
import statistics
import sys
from pathlib import Path

def analyze(samples):
    n = len(samples)
    if n < 10:
        return {"samples": n, "trend": "insufficient samples"}
    width = max(3, n // 4)
    early, late = samples[width:2*width], samples[-width:]
    result = {"samples": n, "warnings": []}
    for key in ("heap_alloc", "rss_bytes", "goroutines"):
        a = statistics.median(s[key] for s in early)
        b = statistics.median(s[key] for s in late)
        result[key] = {"early_median": a, "late_median": b, "peak": max(s[key] for s in samples)}
        threshold = 5 if key == "goroutines" else max(2*1024*1024, a*0.5)
        if b-a > threshold:
            result["warnings"].append(key+" increased; investigate")
    # Lowest sampled heap per window is a proxy, not a post-GC measurement.
    result["heap_floor_proxy"] = [min(s["heap_alloc"] for s in early), min(s["heap_alloc"] for s in late)]
    for pool, keys in (("mysql", ("OpenConnections","WaitCount")), ("redis", ("TotalConns","Timeouts"))):
        result[pool] = {k: {"first":samples[0][pool][k],"last":samples[-1][pool][k],"peak":max(s[pool][k] for s in samples)} for k in keys}
    return result

def main():
    root = Path(sys.argv[1])
    log = (root/"soak.log").read_text()
    groups = {}
    for line in log.splitlines():
        m = re.search(r"SOAK_SAMPLE at=\S+ port=(\d+) (\{.*\})", line)
        if m:
            groups.setdefault(m[1], []).append(json.loads(m[2]))
    if len(groups)!=2 or "SOAK_RESULT" not in log:
        raise SystemExit("incomplete soak samples")
    report = {"instances": {k:analyze(v) for k,v in groups.items()}, "results":[line.strip() for line in log.splitlines() if re.search(r"SOAK_(ADMISSION|RESULT|LATENCY|DRAIN|QUEUE) ",line)]}
    resources = (root/"resources.log").read_text()
    for key in ("Threads_connected","Threads_running","connected_clients","blocked_clients"):
        values = [int(v) for v in re.findall(r"^"+key+r"[:\t ]+(\d+)",resources,re.M)]
        if not values:
            raise SystemExit("missing server metric "+key)
        report[key] = {"samples":len(values),"peak":max(values),"last":values[-1]}
    report["container_samples"] = sum(line.startswith("{") for line in resources.splitlines())
    if not report["container_samples"]:
        raise SystemExit("missing container samples")
    (root/"report.json").write_text(json.dumps(report,indent=2)+"\n")
    (root/"report.md").write_text("# Soak report\n\nResource trends are screening indicators, not proof of leaks.\n\n```json\n"+json.dumps(report,indent=2)+"\n```\n")
if __name__=="__main__":
    main()
