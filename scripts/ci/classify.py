"""Conservative change classification; unknown paths require full CI."""
import json
import os
import re
import subprocess
import sys
from pathlib import PurePosixPath

# One-time release gate. Once main advances beyond this base, the exception
# cannot match a later ordinary main push. Never infer eligibility from a label.
RELEASE_REPO = "alandtsang/cronkit-demo"
RELEASE_BRANCH = "release/v0.2.0"
RELEASE_BASE = "2b7577119a8349b3d395f4e57facb607726ed331"
RELEASE_ANCHOR = "8eef0bf1f798c09de0a8e56d6e00f5050439a61e"
DEPENDENCY_BLOBS = {
    "go.mod": "0e8a57bc8f560dbe5aa3a774554cc0d8dbd151e1",
    "go.sum": "cca9343a56094210b551b59f1d8d1d8d8f04db1e",
}
CI_FILES = {
    ".github/workflows/ci.yml", "scripts/ci/classify.py",
    "scripts/ci/test_classify.py",
}
RELEASE_FILES = {
    "go.mod", "go.sum", "README.md", "CHANGELOG.md",
    "docs/release-v0.2.0.md",
}
EXPECTED_JOBS = {
    "classify", "docs", "quality", "functional", "distributed",
    "fault", "performance", "stability",
}


def classify(event, paths, release=False):
    if event == "workflow_dispatch" or not paths:
        return "full"
    if release and event in ("pull_request", "push") and set(paths) == RELEASE_FILES | CI_FILES:
        return "release"
    if all(p in ("README.md", "CHANGELOG.md") or
           (p.startswith("docs/") and PurePosixPath(p).suffix == ".md")
           for p in paths):
        return "docs"
    if event == "pull_request" and all(
        p.startswith("internal/jobs/") and p.endswith(".go") for p in paths
    ):
        return "quick"
    return "full"


def git(*args, cwd=None):
    return subprocess.check_output(["git", *args], cwd=cwd, stderr=subprocess.DEVNULL)


def git_text(*args, cwd=None):
    return git(*args, cwd=cwd).decode("ascii").strip()


def is_sha(value):
    return re.fullmatch(r"[0-9a-f]{40}", value or "") is not None


def parents(sha, cwd):
    return git_text("show", "-s", "--format=%P", sha, cwd=cwd).split()


def tree(sha, cwd):
    return git_text("rev-parse", "--verify", sha + "^{tree}", cwd=cwd)


def raw_changes(base, head, cwd):
    """Read exact names, statuses and modes; no rename collapsing or globbing."""
    raw = git("diff", "--raw", "--no-abbrev", "--no-renames", "-z", base, head, "--", cwd=cwd)
    fields = raw.split(b"\0")
    if fields.pop() != b"" or len(fields) % 2:
        raise ValueError("invalid raw diff")
    result = {}
    for header, path_bytes in zip(fields[::2], fields[1::2]):
        old, new, _old_oid, _new_oid, status = header.decode("ascii").split()
        if not old.startswith(":"):
            raise ValueError("invalid raw header")
        path = os.fsdecode(path_bytes)
        if path in result:
            raise ValueError("duplicate diff path")
        result[path] = (old[1:], new, status)
    return result


def release_candidate(env, cwd=None):
    """Fail closed unless the sole reviewed SDK upgrade and exact ancestry match."""
    try:
        event = env.get("EVENT")
        base, head = env.get("BASE", ""), env.get("HEAD", "")
        checkout = env.get("GITHUB_SHA", "")
        if (event not in ("pull_request", "push") or
                env.get("GITHUB_REPOSITORY") != RELEASE_REPO or
                base != RELEASE_BASE or
                not all(is_sha(v) for v in (base, head, checkout, RELEASE_ANCHOR))):
            return False
        # The job must classify the actual checkout, not an arbitrary supplied SHA.
        if git_text("rev-parse", "--verify", "HEAD", cwd=cwd) != checkout:
            return False
        if event == "pull_request":
            if (env.get("PR_HEAD_REPO") != RELEASE_REPO or
                    env.get("PR_BASE_REPO") != RELEASE_REPO or
                    env.get("PR_HEAD_REF") != RELEASE_BRANCH or
                    env.get("PR_BASE_REF") != "main" or
                    not re.fullmatch(r"refs/pull/[1-9][0-9]*/merge", env.get("GITHUB_REF", "")) or
                    parents(checkout, cwd) != [base, head]):
                return False
            candidate = head
        else:
            if env.get("GITHUB_REF") != "refs/heads/main" or head != checkout:
                return False
            merge_parents = parents(checkout, cwd)
            if len(merge_parents) != 2 or merge_parents[0] != base:
                return False
            candidate = merge_parents[1]
        if (git_text("merge-base", base, candidate, cwd=cwd) != base or
                tree(checkout, cwd) != tree(candidate, cwd)):
            return False
        # Check the approved predecessor and require only the three reviewed CI
        # files to change after it. This also pins every existing release-doc blob.
        git("merge-base", "--is-ancestor", RELEASE_ANCHOR, candidate, cwd=cwd)
        modified = ("100644", "100644", "M")
        expected = {p: modified for p in RELEASE_FILES | CI_FILES}
        expected["docs/release-v0.2.0.md"] = ("000000", "100644", "A")
        if raw_changes(base, candidate, cwd) != expected:
            return False
        if raw_changes(RELEASE_ANCHOR, candidate, cwd) != {p: modified for p in CI_FILES}:
            return False
        for path, blob in DEPENDENCY_BLOBS.items():
            if git_text("rev-parse", "--verify", candidate + ":" + path, cwd=cwd) != blob:
                return False
        return True
    except (OSError, subprocess.CalledProcessError, ValueError, UnicodeError):
        return False


def classify_checkout(env, cwd=None):
    event = env.get("EVENT", "")
    base, head = env.get("BASE", ""), env.get("HEAD", "")
    try:
        diff = git("diff", "--no-renames", "--name-only", "-z",
                   base + ("..." if event == "pull_request" else "..") + head, "--", cwd=cwd
                   ) if is_sha(base) and is_sha(head) and set(base) != {"0"} else b""
        paths = [os.fsdecode(p) for p in diff.split(b"\0") if p]
    except (OSError, subprocess.CalledProcessError, ValueError):
        paths = []
    release = set(paths) == RELEASE_FILES | CI_FILES and release_candidate(env, cwd)
    return classify(event, paths, release)


def verify_gate(needs):
    if set(needs) != EXPECTED_JOBS:
        raise ValueError("missing or unexpected jobs: " + repr(set(needs)))
    level = needs["classify"].get("outputs", {}).get("level")
    if level not in ("docs", "quick", "release", "full"):
        raise ValueError("invalid CI level: " + repr(level))
    required = {"classify", "docs"}
    if level != "docs":
        required.update(("quality", "functional"))
    if level in ("release", "full"):
        required.update(("distributed", "fault"))
    if level == "full":
        required.update(("performance", "stability"))
    for name, job in needs.items():
        expected = "success" if name in required else "skipped"
        if job.get("result") != expected:
            raise ValueError(f"{level}: {name} expected {expected}, got {job.get('result')}")
    return level


if __name__ == "__main__":
    if sys.argv[1:] == ["--verify-gate"]:
        print("CI gate PASS:", verify_gate(json.loads(os.environ["RESULTS"])))
    else:
        level = classify_checkout(os.environ)
        print("CI level:", level)
        with open(os.environ["GITHUB_OUTPUT"], "a") as f:
            f.write("level=" + level + "\n")
