"""Conservative change classification; unknown paths require full CI."""
import os
import subprocess
from pathlib import PurePosixPath

def classify(event, paths):
    if event == "workflow_dispatch" or not paths:
        return "full"
    if all(p in ("README.md", "CHANGELOG.md") or
           (p.startswith("docs/") and PurePosixPath(p).suffix == ".md")
           for p in paths):
        return "docs"
    if event == "pull_request" and all(
        p.startswith("internal/jobs/") and p.endswith(".go") for p in paths
    ):
        return "quick"
    return "full"

if __name__ == "__main__":
    event = os.environ["EVENT"]
    base, head = os.environ.get("BASE", ""), os.environ.get("HEAD", "")
    try:
        diff = subprocess.check_output(
            ["git", "diff", "--no-renames", "--name-only", "-z",
             base + ("..." if event == "pull_request" else "..") + head],
            stderr=subprocess.DEVNULL,
        ) if base and head and set(base) != {"0"} else b""
        paths = [os.fsdecode(p) for p in diff.split(b"\0") if p]
    except subprocess.CalledProcessError:
        paths = []
    level = classify(event, paths)
    print("CI level:", level)
    with open(os.environ["GITHUB_OUTPUT"], "a") as f:
        f.write("level=" + level + "\n")
