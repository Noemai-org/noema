"""TST-03 (REQ-TST-002, PERD 45.2): the invariant-to-test map names every one of INV-01..INV-30, every named test exists, and a gap is stated, never skipped.
Run: python3 -I tools/ci/test_check_inv_map.py   Synthetic; no oracle or held-out material."""
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import check_inv_map as cim  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]


class InvMap(unittest.TestCase):
    def test_the_committed_map_has_all_thirty_invariants_once_and_every_test_exists(self) -> None:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        self.assertEqual(cim.problems(doc, ROOT), [])
        self.assertEqual(sorted(doc["invariants"]), [f"{n:02d}" for n in range(1, 31)])

    def test_a_named_test_that_does_not_exist_is_a_problem(self) -> None:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        doc["invariants"]["03"]["tests"] = ["services/core/execution/controller/inv_property_test.go::TestNoSuchTest"]
        self.assertTrue(any("TestNoSuchTest" in p for p in cim.problems(doc, ROOT)))

    def test_a_missing_invariant_is_a_problem_and_a_gap_must_say_why(self) -> None:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        del doc["invariants"]["12"]
        self.assertTrue(any("12" in p for p in cim.problems(doc, ROOT)))
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        doc["invariants"]["24"] = {"statement": "x", "tests": [], "gap": ""}
        self.assertTrue(any("24" in p for p in cim.problems(doc, ROOT)))

    def test_the_kind_comes_from_the_test_body_not_from_the_map(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "x_test.go"
            p.write_text('package x\nfunc TestA(t *testing.T) { rapid.Check(t, func(t *rapid.T) {}) }\nfunc TestB(t *testing.T) { _ = 1 }\nfunc TestEveryC(t *testing.T) { _ = 1 }\n')
            self.assertEqual(cim.kind_of(p, "TestA"), "property")
            self.assertEqual(cim.kind_of(p, "TestB"), "example")
            self.assertEqual(cim.kind_of(p, "TestEveryC"), "exhaustive")

    def test_deep_names_are_only_the_property_tests_and_the_report_counts_both(self) -> None:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        deep = cim.deep_tests(doc, ROOT)
        self.assertTrue(deep)
        self.assertTrue(all(name.startswith("Test") for _, name in deep))
        rep = cim.report(doc, ROOT)
        self.assertEqual(rep["total"], 30)
        self.assertEqual(rep["with_property_test"] + len(rep["without_property_test"]), 30)

    def test_the_committed_map_is_valid_json_with_a_label(self) -> None:
        self.assertEqual(json.loads((ROOT / "tools/ci/inv_map.json").read_text())["data_label"], "SYNTHETIC")


if __name__ == "__main__":
    unittest.main()
