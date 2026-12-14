import unittest
from classify import classify

class Classification(unittest.TestCase):
    def test_levels(self):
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
        ]:
            self.assertEqual(classify(event, paths), expected)

if __name__ == "__main__":
    unittest.main()
