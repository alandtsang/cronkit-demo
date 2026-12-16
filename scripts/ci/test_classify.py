import copy
import os
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import classify as ci


class Classification(unittest.TestCase):
    def test_existing_levels(self):
        for event, paths, expected in [
            ("pull_request", ["README.md", "docs/a.md"], "docs"),
            ("push", ["docs/a.md"], "docs"),
            ("pull_request", ["internal/jobs/jobs.go"], "quick"),
            ("push", ["internal/jobs/jobs.go"], "full"),
            ("pull_request", ["go.mod"], "full"),
            ("pull_request", ["docs/a.md", "scripts/test.sh"], "full"),
            ("pull_request", [], "full"),
            ("workflow_dispatch", ["README.md"], "full"),
            ("pull_request", ["docs/a.py"], "full"),
            ("push", ["go.mod", "go.sum"], "full"),
        ]:
            with self.subTest(event=event, paths=paths):
                self.assertEqual(ci.classify(event, paths), expected)


class ReleaseGuard(unittest.TestCase):
    """Use actual temporary Git histories; only the pinned constants are mocked."""
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.git("init", "-q")
        self.git("config", "user.email", "test@example.invalid")
        self.git("config", "user.name", "CI test")
        self.git("config", "core.filemode", "true")
        for path in sorted((ci.RELEASE_FILES | ci.CI_FILES) - {"docs/release-v0.2.0.md"}):
            self.write(path, "base " + path)
        self.write("internal/jobs/jobs.go", "base job")
        self.base = self.commit("base")
        for path in sorted(ci.RELEASE_FILES):
            self.write(path, "release " + path)
        self.anchor = self.commit("audited candidate")
        deps = {p: self.git("rev-parse", self.anchor + ":" + p) for p in ci.DEPENDENCY_BLOBS}
        patches = patch.multiple(ci, RELEASE_BASE=self.base, RELEASE_ANCHOR=self.anchor, DEPENDENCY_BLOBS=deps)
        patches.start()
        self.addCleanup(patches.stop)
        for path in sorted(ci.CI_FILES):
            self.write(path, "reviewed gate " + path)
        self.candidate = self.commit("reviewed CI")
        self.env = self.checkout(self.candidate)

    def git(self, *args, input=None):
        return subprocess.check_output(["git", *args], input=input, text=True, cwd=self.root,
                                       stderr=subprocess.DEVNULL).strip()

    def write(self, path, value):
        f = self.root / path
        f.parent.mkdir(parents=True, exist_ok=True)
        f.write_text(value + "\n", encoding="utf-8")

    def commit(self, message):
        self.git("add", "-A")
        self.git("commit", "-qm", message)
        return self.git("rev-parse", "HEAD")

    def checkout(self, candidate, tree_sha=None, first=None, event="pull_request", extra_parent=None):
        tree_sha = tree_sha or self.git("rev-parse", candidate + "^{tree}")
        args = ["commit-tree", tree_sha, "-p", first or self.base, "-p", candidate]
        if extra_parent:
            args.extend(("-p", extra_parent))
        merge = self.git(*args, input="synthetic merge\n")
        self.git("checkout", "-q", "--detach", merge)
        return {
            "EVENT": event, "BASE": self.base,
            "HEAD": candidate if event == "pull_request" else merge,
            "GITHUB_SHA": merge, "GITHUB_REPOSITORY": ci.RELEASE_REPO,
            "GITHUB_REF": "refs/pull/12/merge" if event == "pull_request" else "refs/heads/main",
            "PR_HEAD_REPO": ci.RELEASE_REPO, "PR_BASE_REPO": ci.RELEASE_REPO,
            "PR_HEAD_REF": ci.RELEASE_BRANCH, "PR_BASE_REF": "main",
        }

    def assert_release(self, env):
        self.assertTrue(ci.release_candidate(env, self.root))
        self.assertEqual(ci.classify_checkout(env, self.root), "release")

    def assert_full(self, env):
        self.assertFalse(ci.release_candidate(env, self.root))
        self.assertEqual(ci.classify_checkout(env, self.root), "full")

    def changed_candidate(self, path, operation):
        self.git("checkout", "-q", "--detach", self.candidate)
        operation(self.root / path)
        return self.checkout(self.commit("unexpected change"))

    def test_reviewed_pr(self):
        self.assert_release(self.env)

    def test_reviewed_main_merge(self):
        self.assert_release(self.checkout(self.candidate, event="push"))

    def test_wrong_event_metadata_fail_closed(self):
        cases = [
            ("EVENT", "workflow_dispatch"), ("GITHUB_REPOSITORY", "other/repo"),
            ("PR_HEAD_REPO", "fork/cronkit-demo"), ("PR_BASE_REPO", "other/repo"),
            ("PR_HEAD_REF", "other"), ("PR_BASE_REF", "dev"),
            ("GITHUB_REF", "refs/pull/12/head"), ("BASE", self.anchor),
            ("BASE", "bad"), ("HEAD", ""), ("GITHUB_SHA", self.candidate),
            ("GITHUB_SHA", "nope"),
        ]
        for key, value in cases:
            with self.subTest(key=key, value=value):
                env = dict(self.env, **{key: value})
                # A different base may legitimately cause a different normal
                # classification; the release exception must always be disabled.
                self.assertFalse(ci.release_candidate(env, self.root))
                if key != "BASE" or value != self.anchor:
                    self.assertEqual(ci.classify_checkout(env, self.root), "full")
        for key in ("PR_HEAD_REPO", "PR_HEAD_REF", "PR_BASE_REF", "GITHUB_REF"):
            with self.subTest(missing=key):
                env = self.env.copy()
                del env[key]
                self.assert_full(env)

    def test_wrong_merge_tree(self):
        self.assert_full(self.checkout(self.candidate, tree_sha=self.git("rev-parse", self.anchor + "^{tree}")))

    def test_wrong_parent_order_or_count(self):
        self.assert_full(self.checkout(self.candidate, first=self.anchor))
        self.assert_full(self.checkout(self.candidate, extra_parent=self.anchor))

    def test_main_requires_merge_commit_and_ref(self):
        env = self.checkout(self.candidate, event="push")
        self.assert_full(dict(env, GITHUB_REF="refs/heads/other"))
        self.git("checkout", "-q", "--detach", self.candidate)
        self.assert_full(dict(env, HEAD=self.candidate, GITHUB_SHA=self.candidate))

    def test_main_exception_expires_after_base_advances(self):
        env = self.checkout(self.candidate, event="push")
        advanced = env["HEAD"]
        self.git("checkout", "-q", "--detach", advanced)
        self.write("go.mod", "next unrelated dependency")
        nxt = self.commit("later push")
        self.assert_full(dict(env, BASE=advanced, HEAD=nxt, GITHUB_SHA=nxt))

    def test_module_change(self):
        self.assert_full(self.changed_candidate("go.mod", lambda p: p.write_text("wrong module")))

    def test_wrong_expected_checksum_blob(self):
        with patch.dict(ci.DEPENDENCY_BLOBS, {"go.sum": "0" * 40}):
            self.assert_full(self.env)

    def test_anchor_drift(self):
        self.assert_full(self.changed_candidate("README.md", lambda p: p.write_text("changed after audit")))

    def test_extra_path(self):
        self.assert_full(self.changed_candidate("extra.go", lambda p: p.write_text("extra")))

    def test_delete(self):
        self.assert_full(self.changed_candidate("go.sum", lambda p: p.unlink()))

    def test_rename(self):
        self.assert_full(self.changed_candidate("README.md", lambda p: p.rename(p.with_suffix(".txt"))))

    def test_mode_change(self):
        self.assert_full(self.changed_candidate("scripts/ci/classify.py", lambda p: p.chmod(0o755)))

    def test_missing_ancestry(self):
        with patch.object(ci, "RELEASE_ANCHOR", "0" * 40):
            self.assert_full(self.env)

    def test_raw_diff_error(self):
        with patch.object(ci, "raw_changes", side_effect=ValueError("malformed")):
            self.assert_full(self.env)


class Gate(unittest.TestCase):
    levels = {
        "docs": {"classify", "docs"},
        "quick": {"classify", "docs", "quality", "functional"},
        "release": {"classify", "docs", "quality", "functional", "distributed", "fault"},
        "full": set(ci.EXPECTED_JOBS),
    }

    def needs(self, level):
        required = self.levels[level]
        n = {name: {"result": "success" if name in required else "skipped"} for name in ci.EXPECTED_JOBS}
        n["classify"]["outputs"] = {"level": level}
        return n

    def test_exact_gate_success_and_failure_matrix(self):
        for level in self.levels:
            n = self.needs(level)
            self.assertEqual(ci.verify_gate(n), level)
            for name in ci.EXPECTED_JOBS:
                for other in ("failure", "cancelled", "skipped", "success"):
                    if other == n[name]["result"]:
                        continue
                    bad = copy.deepcopy(n)
                    bad[name]["result"] = other
                    with self.subTest(level=level, name=name, result=other), self.assertRaises(ValueError):
                        ci.verify_gate(bad)
            for name in ci.EXPECTED_JOBS:
                bad = copy.deepcopy(n)
                del bad[name]
                with self.subTest(level=level, missing=name), self.assertRaises(ValueError):
                    ci.verify_gate(bad)

    def test_full_cannot_skip_heavy_jobs(self):
        for name in ("performance", "stability"):
            n = self.needs("full")
            n[name]["result"] = "skipped"
            with self.assertRaises(ValueError):
                ci.verify_gate(n)

    def test_unknown_level(self):
        n = self.needs("release")
        n["classify"]["outputs"]["level"] = "unknown"
        with self.assertRaises(ValueError):
            ci.verify_gate(n)


if __name__ == "__main__":
    unittest.main(verbosity=2)
