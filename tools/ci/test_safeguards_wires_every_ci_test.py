"""Every tools/ci test file is run by the safeguards workflow (A1506c; REQ-AGT-003, AGENT-11).

A test that nothing runs proves nothing. Before this guard, three tools/ci tests sat unreferenced for
weeks. The check is deliberately simple: each tools/ci/test_*.py basename must appear in
.github/workflows/safeguards.yml, as a script path or as a dotted module name. Synthetic data only.
"""
import pathlib
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
WORKFLOW = ROOT / ".github" / "workflows" / "safeguards.yml"


class SafeguardsWiresEveryCiTest(unittest.TestCase):
    def test_every_ci_test_file_is_referenced_by_the_safeguards_workflow(self):
        text = WORKFLOW.read_text(encoding="utf-8")
        tests = sorted(p.stem for p in (ROOT / "tools" / "ci").glob("test_*.py"))
        self.assertTrue(tests, "no tools/ci tests found: the glob is wrong")
        missing = [name for name in tests if name not in text]
        self.assertEqual(missing, [], "tools/ci tests that safeguards.yml never runs: %s" % missing)


if __name__ == "__main__":
    unittest.main()
