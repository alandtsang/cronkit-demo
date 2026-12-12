import pathlib
import sys
import json
import re

p = pathlib.Path(sys.argv[1])
def digest(label):
    result = {}
    for line in (p / (label + ".digest.tsv")).read_text().splitlines():
        parts = line.split("\t", 5)
        if len(parts) == 6:
            result[parts[0]] = ([int(x) for x in parts[1:5]], parts[5])
    return result

for phase in ("producer", "consumer"):
    a, b = digest(phase+"-before"), digest(phase+"-after")
    rows = []
    for key, (values, sql) in b.items():
        old = a.get(key, ([0]*4, ""))[0]
        d = [x-y for x,y in zip(values,old)]
        if d[0] > 0 and min(d) >= 0:
            rows.append((d,sql))
    for metric, idx in (("time",1),("rows",2)):
        print("DIGEST",phase,"ranked_by",metric)
        for d,sql in sorted(rows,key=lambda x:x[0][idx],reverse=True)[:15]:
            print(f"calls={d[0]} total_ms={d[1]/1e9:.3f} rows_examined={d[2]} lock_ms={d[3]/1e9:.3f} {sql}")
    if not rows:
        print("WARNING no digest deltas; check performance_schema")
    def redis(label):
        return dict(line.split(":",1) for line in (p/(label+".redis.txt")).read_text().splitlines() if ":" in line and not line.startswith("#"))
    a,b=redis(phase+"-before"),redis(phase+"-after")
    for k in ("total_commands_processed","total_connections_received","keyspace_hits","keyspace_misses"):
        if k in a and k in b:
            print("REDIS",phase,k,int(b[k])-int(a[k]))
stats={}
for line in (p/"docker-stats.jsonl").read_text().splitlines():
    try:
        x=json.loads(line)
        cpu=float(x["CPUPerc"].rstrip("%"))
        mem=x["MemUsage"].split("/")[0].strip()
        m=re.fullmatch(r"([\d.]+)\s*(B|KiB|MiB|GiB|TiB)",mem)
        if not m: continue
        mib=float(m[1])*1024**(["B","KiB","MiB","GiB","TiB"].index(m[2])-2)
        stats.setdefault(x["Name"],[]).append((cpu,mib))
    except (ValueError,KeyError,TypeError): continue
for name, samples in sorted(stats.items()):
    print("DOCKER",name,"samples",len(samples),"cpu_mean_pct",round(sum(x[0] for x in samples)/len(samples),2),"cpu_peak_pct",max(x[0] for x in samples),"mem_peak_mib",round(max(x[1] for x in samples),2))
