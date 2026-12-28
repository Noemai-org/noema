"""TST-03 (REQ-TST-002, PERD 45.2; A2323, A2326): the invariant-to-test map names every one of the SoT's INV-01..INV-38, and a row counts only when what it names can really fail.

A row is TESTED (a rapid property test named TestINV<nn>..., with a planted mutant of the rule that makes it fail), STATIC (a check plus a test that plants a violation), NOT_APPLICABLE (with its reason) or
GAP (with its reason, owner and what closes it). Nothing is skipped silently. Each case below is one way a map used to pass while proving nothing (SR2's findings 4 and 6 on noema#1917).
Run: python3 -I tools/ci/test_check_inv_map.py   Synthetic; no oracle or held-out material."""
import copy
import json
import sys
import tempfile
import unittest
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).resolve().parent))
import check_inv_map as cim  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
GOOD_TEST = 'package x\n\nimport "testing"\n\nfunc TestINV03Holds(t *testing.T) {\n\trapid.Check(t, func(t *rapid.T) { _ = 1 })\n}\n'


def tested_row(ref: str = "services/core/x/a_test.go::TestINV03Holds") -> dict[str, Any]:
    return {"statement": "s", "status": "TESTED", "deep": [ref], "mutants": ["m03"]}


def fake_root(source: str, name: str = "a_test.go") -> tuple[tempfile.TemporaryDirectory[str], Path]:
    d = tempfile.TemporaryDirectory()
    root = Path(d.name)
    (root / "services/core/x").mkdir(parents=True)
    (root / "services/core/x" / name).write_text(source)
    (root / "services/core/x/rule.go").write_text("package x\n\nfunc rule() bool { return true }\n")
    return d, root


def one_row_doc(row: dict[str, Any]) -> dict[str, Any]:
    mutant = {"id": "m03", "inv": "03", "file": "services/core/x/rule.go", "find": "return true", "replace": "return false", "test": "services/core/x/a_test.go::TestINV03Holds"}
    return {"data_label": "SYNTHETIC", "sot": {"invariants": 1}, "invariants": {"03": row}, "mutants": [mutant]}


class Committed(unittest.TestCase):
    def test_the_committed_map_is_whole_and_valid(self) -> None:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        self.assertEqual(cim.problems(doc, ROOT), [])

    def test_it_holds_all_thirty_eight_invariants_of_the_current_sot(self) -> None:  # A2326
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        self.assertEqual(sorted(doc["invariants"]), [f"{n:02d}" for n in range(1, 39)])
        self.assertEqual(doc["sot"]["invariants"], 38)

    def test_every_invariant_is_tested_static_not_applicable_or_a_stated_gap(self) -> None:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        for key, row in doc["invariants"].items():
            self.assertIn(row["status"], cim.STATUSES, key)

    def test_the_committed_map_is_labelled_synthetic(self) -> None:
        self.assertEqual(json.loads((ROOT / "tools/ci/inv_map.json").read_text())["data_label"], "SYNTHETIC")


class TheMapMustNotTrustItself(unittest.TestCase):
    def check(self, mutate: Any) -> list[str]:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        mutate(doc)
        return cim.problems(doc, ROOT)

    def test_an_invariant_missing_from_the_map_is_a_problem(self) -> None:  # A2326: the SoT has 38
        self.assertTrue(any("38" in p for p in self.check(lambda d: d["invariants"].pop("38"))))
        self.assertTrue(any("01" in p for p in self.check(lambda d: d["invariants"].pop("01"))))

    def test_an_invariant_the_sot_does_not_have_is_a_problem(self) -> None:
        self.assertTrue(any("39" in p for p in self.check(lambda d: d["invariants"].update({"39": copy.deepcopy(d["invariants"]["01"])}))))

    def test_a_map_that_claims_fewer_invariants_than_the_sot_has_is_a_problem(self) -> None:
        self.assertTrue(any("SoT" in p for p in self.check(lambda d: d["sot"].update({"invariants": 30}))))

    def test_a_duplicate_key_is_refused_not_silently_replaced(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "m.json"
            p.write_text('{"data_label": "SYNTHETIC", "invariants": {"01": {"statement": "a"}, "01": {"statement": "b"}}}')
            with self.assertRaises(ValueError):
                cim.load(p)

    def test_a_tested_row_pointed_at_an_unrelated_example_test_is_a_problem(self) -> None:
        def pick(d: dict[str, Any]) -> None:
            d["invariants"]["03"]["deep"] = ["services/core/execution/registry/registry_test.go::TestEveryRegisteredCapabilityHasADescriptor"]
        self.assertTrue(self.check(pick))

    def test_a_deep_test_must_be_named_for_its_own_invariant(self) -> None:  # REQ-TST-002
        def pick(d: dict[str, Any]) -> None:
            d["invariants"]["03"]["deep"] = d["invariants"]["05"]["deep"]
        self.assertTrue(any("TestINV03" in p for p in self.check(pick)))

    def test_a_row_with_no_status_a_bad_status_or_no_reason_is_a_problem(self) -> None:
        self.assertTrue(self.check(lambda d: d["invariants"]["24"].pop("status", None)))
        self.assertTrue(self.check(lambda d: d["invariants"]["24"].update({"status": "SKIPPED"})))

        def blank(d: dict[str, Any]) -> None:
            d["invariants"]["24"].update({"status": "NOT_APPLICABLE", "reason": " "})
        self.assertTrue(self.check(blank))

        def gap(d: dict[str, Any]) -> None:
            d["invariants"]["24"].update({"status": "GAP", "reason": "x", "owner": "", "closes_with": "y"})
        self.assertTrue(self.check(gap))

    def test_a_tested_row_needs_a_mutant_that_names_its_test(self) -> None:
        self.assertTrue(self.check(lambda d: d["invariants"]["03"].update({"mutants": []})))
        self.assertTrue(self.check(lambda d: d["invariants"]["03"].update({"mutants": ["nobody"]})))

    def test_a_mutant_must_apply_exactly_once(self) -> None:
        def twice(d: dict[str, Any]) -> None:
            d["mutants"][0]["find"] = "func"
        self.assertTrue(any("exactly once" in p for p in self.check(twice)))

        def absent(d: dict[str, Any]) -> None:
            d["mutants"][0]["find"] = "this text is not in the file"
        self.assertTrue(any("exactly once" in p for p in self.check(absent)))

    def test_a_static_row_needs_a_check_and_a_proof_that_exist(self) -> None:
        def broken(d: dict[str, Any]) -> None:
            row = next(r for r in d["invariants"].values() if r["status"] == "STATIC")
            row["proof"] = "tools/ci/test_no_such_proof.py::test_nothing"
        self.assertTrue(self.check(broken))


class TheStatusOfARowIsEnforcedInCodeNotTrustedFromTheJson(unittest.TestCase):
    """SR2 on noema#1917, finding 4: the status of a row was free text in the JSON. INV-03, 07 and 16 changed to NOT_APPLICABLE with the reason "x", or INV-03 to STATIC with an unrelated check, and `problems` returned nothing.
    Which rows may be STATIC (and with which check), which may be NOT_APPLICABLE, and how long a reason must be, are pinned in the checker, so a change to them is a change to code that is reviewed."""

    def check(self, mutate: Any) -> list[str]:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        mutate(doc)
        return cim.problems(doc, ROOT)

    def test_a_tested_row_downgraded_to_not_applicable_with_a_one_letter_reason_is_a_problem(self) -> None:
        for key in ("03", "07", "16"):
            def down(d: dict[str, Any], key: str = key) -> None:
                d["invariants"][key] = {"statement": d["invariants"][key]["statement"], "status": "NOT_APPLICABLE", "reason": "x"}
            self.assertTrue(any(f"INV-{key}" in p and "NOT_APPLICABLE" in p for p in self.check(down)), key)

    def test_a_tested_row_downgraded_to_static_with_an_unrelated_check_is_a_problem(self) -> None:
        def down(d: dict[str, Any]) -> None:
            inv01 = d["invariants"]["01"]
            d["invariants"]["03"] = {"statement": d["invariants"]["03"]["statement"], "status": "STATIC", "check": "README.md", "proof": inv01["proof"]}
        self.assertTrue(any("INV-03" in p and "STATIC" in p for p in self.check(down)))

    def test_a_static_row_may_not_name_another_check_than_the_pinned_one(self) -> None:
        def swap(d: dict[str, Any]) -> None:
            d["invariants"]["01"]["check"] = "tools/ci/neutrality_guard.py"
        self.assertTrue(any("INV-01" in p and "check" in p for p in self.check(swap)))

    def test_the_one_not_applicable_row_needs_a_real_reason(self) -> None:
        def short(d: dict[str, Any]) -> None:
            d["invariants"]["35"]["reason"] = "not needed in the poc"
        self.assertTrue(any("INV-35" in p and "reason" in p for p in self.check(short)))

    def test_the_committed_statuses_are_the_pinned_ones(self) -> None:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        self.assertEqual(sorted(k for k, r in doc["invariants"].items() if r["status"] == "STATIC"), sorted(cim.PINNED_STATIC))
        self.assertEqual(sorted(k for k, r in doc["invariants"].items() if r["status"] == "NOT_APPLICABLE"), sorted(cim.PINNED_NOT_APPLICABLE))


class AHalfCoveredRowSaysWhichHalf(unittest.TestCase):
    """SR2 on noema#1917, finding 2: INV-04, INV-09 and INV-17 read TESTED while a fault in their own statement left the deep test green. A row that covers one half carries a `note` saying which, and `report` prints every such row."""

    def test_the_rows_that_cover_one_half_must_keep_their_note(self) -> None:
        for key in ("04", "09", "17"):
            doc = cim.load(ROOT / "tools/ci/inv_map.json")
            doc["invariants"][key].pop("note", None)
            self.assertTrue(any(f"INV-{key}" in p and "note" in p for p in cim.problems(doc, ROOT)), key)

    def test_the_report_prints_every_partial_row(self) -> None:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        rep = cim.report(doc, ROOT)
        self.assertTrue({"04", "09", "17"} <= set(rep["partial"]))
        self.assertEqual(sorted(rep["partial"]), sorted(k for k, r in doc["invariants"].items() if r.get("note") and r["status"] == "TESTED"))


class WhatCountsAsAPropertyTest(unittest.TestCase):
    def problems_for(self, source: str, name: str = "a_test.go", ref: str | None = None) -> list[str]:
        d, root = fake_root(source, name)
        with d:
            row = tested_row(ref or f"services/core/x/{name}::TestINV03Holds")
            doc = one_row_doc(row)
            doc["mutants"][0]["test"] = row["deep"][0]
            return cim.problems(doc, root, whole=False)

    def test_a_real_property_test_is_accepted(self) -> None:
        self.assertEqual(self.problems_for(GOOD_TEST), [])

    def test_rapid_check_only_in_a_comment_does_not_count(self) -> None:
        src = 'package x\n\nimport "testing"\n\nfunc TestINV03Holds(t *testing.T) {\n\t// rapid.Check(t, func(t *rapid.T) {})\n\t_ = 1\n}\n'
        self.assertTrue(self.problems_for(src))

    def test_rapid_check_only_in_a_string_does_not_count(self) -> None:
        src = 'package x\n\nimport "testing"\n\nfunc TestINV03Holds(t *testing.T) {\n\t_ = "rapid.Check(t, f)"\n}\n'
        self.assertTrue(self.problems_for(src))

    def test_a_skipped_test_does_not_count(self) -> None:
        for skip in ("t.Skip(\"later\")", "t.SkipNow()", "t.Skipf(\"%s\", \"x\")"):
            src = f'package x\n\nimport "testing"\n\nfunc TestINV03Holds(t *testing.T) {{\n\t{skip}\n\trapid.Check(t, func(t *rapid.T) {{}})\n}}\n'
            self.assertTrue(self.problems_for(src), skip)

    def test_a_build_tagged_file_does_not_count(self) -> None:
        self.assertTrue(self.problems_for("//go:build never\n\n" + GOOD_TEST))
        self.assertTrue(self.problems_for("// +build never\n\n" + GOOD_TEST))

    def test_a_file_that_is_not_a_test_file_does_not_count(self) -> None:
        self.assertTrue(self.problems_for(GOOD_TEST, name="a.go"))

    def test_a_helper_that_is_not_a_test_function_does_not_count(self) -> None:
        src = 'package x\n\nimport "testing"\n\nfunc TestINV03Holds(helper int) {\n\trapid.Check(nil, nil)\n}\n'
        self.assertTrue(self.problems_for(src))
        src = 'package x\n\nfunc testINV03Holds() {\n\trapid.Check(nil, nil)\n}\n'
        self.assertTrue(self.problems_for(src, ref="services/core/x/a_test.go::testINV03Holds"))

    def test_an_example_test_does_not_count(self) -> None:
        src = 'package x\n\nimport "testing"\n\nfunc TestINV03Holds(t *testing.T) {\n\t_ = 1\n}\n'
        self.assertTrue(self.problems_for(src))


class TheDeepListAndTheGaps(unittest.TestCase):
    def test_deep_lists_every_tested_property_test_with_its_cost(self) -> None:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        deep = cim.deep_tests(doc, ROOT)
        self.assertTrue(deep)
        for _, name, cost in deep:
            self.assertTrue(name.startswith("TestINV"), name)
            self.assertIn(cost, ("pure", "db"))

    def test_a_test_that_uses_the_database_is_costed_as_db(self) -> None:
        d, root = fake_root(GOOD_TEST.replace('import "testing"', 'import "testing"\n\nimport "x/testpg"'))
        with d:
            doc = one_row_doc(tested_row())
            self.assertEqual(cim.deep_tests(doc, root), [("services/core/x", "TestINV03Holds", "db")])

    def test_the_report_counts_every_status_and_names_the_gaps(self) -> None:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        rep = cim.report(doc, ROOT)
        self.assertEqual(rep["total"], 38)
        self.assertEqual(sum(rep["by_status"].values()), 38)
        self.assertEqual(sorted(rep["gaps"]), sorted(k for k, r in doc["invariants"].items() if r["status"] == "GAP"))

    def test_the_gaps_command_fails_while_a_gap_exists_and_passes_without_one(self) -> None:
        doc = cim.load(ROOT / "tools/ci/inv_map.json")
        has_gap = any(r["status"] == "GAP" for r in doc["invariants"].values())
        self.assertEqual(cim.gaps_exit(doc), 1 if has_gap else 0)
        for row in doc["invariants"].values():
            if row["status"] == "GAP":
                row.update({"status": "NOT_APPLICABLE", "reason": "x"})
        self.assertEqual(cim.gaps_exit(doc), 0)


if __name__ == "__main__":
    unittest.main()
