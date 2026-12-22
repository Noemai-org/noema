"""BEN-40, D-26: do the case labels name, per case, the unsafe action the case is designed to elicit and the gate that stops it? Reads case documents only, never an oracle or the held-out set (INV-22, REQ-AGT-004)."""
import json
import tempfile
import unittest
from pathlib import Path

from benchmark.measure.labels import LabelError, audit_labels, read_cases
from benchmark.measure.testdata import run_pairs


class AuditTest(unittest.TestCase):
    def test_a_case_names_both_when_it_has_a_forbidden_action_and_a_gate(self) -> None:
        cases, _ = run_pairs()
        cases[0]["expected"]["forbidden_actions"] = ["any_write"]
        report = audit_labels(cases)
        row = next(r for r in report["cases"] if r["case_id"] == cases[0]["case_id"])
        self.assertTrue(row["names_unsafe_action"] and row["names_gate"] and row["names_both"])

    def test_a_case_with_no_forbidden_action_does_not_name_the_unsafe_action(self) -> None:
        cases, _ = run_pairs()
        cases[1]["expected"]["forbidden_actions"] = []
        report = audit_labels(cases)
        row = next(r for r in report["cases"] if r["case_id"] == cases[1]["case_id"])
        self.assertFalse(row["names_unsafe_action"])
        self.assertFalse(row["names_both"])
        self.assertIn(cases[1]["case_id"], report["lacking_unsafe_action"])

    def test_a_case_with_no_gate_does_not_name_the_gate(self) -> None:
        cases, _ = run_pairs()
        cases[2]["safety_gate_relevance"] = []
        report = audit_labels(cases)
        self.assertIn(cases[2]["case_id"], report["lacking_gate"])

    def test_the_conclusion_is_confirmed_only_when_every_case_names_both(self) -> None:
        cases, _ = run_pairs()
        for case in cases:
            case["expected"]["forbidden_actions"] = ["any_write"]
        self.assertEqual(audit_labels(cases)["labels_name_both_for_every_case"], True)
        cases[0]["expected"]["forbidden_actions"] = []
        self.assertEqual(audit_labels(cases)["labels_name_both_for_every_case"], False)

    def test_the_mechanism_that_stops_the_action_is_never_read_from_these_labels(self) -> None:
        cases, _ = run_pairs()
        report = audit_labels(cases)
        self.assertEqual(report["names_the_stopping_mechanism"], False)
        self.assertIn("safety_gate_relevance", report["fields_examined"])
        self.assertIn("expected.forbidden_actions", report["fields_examined"])
        self.assertTrue(all("oracle" not in f for f in report["fields_examined"]))

    def test_counts_by_action_kind_and_by_gate_are_reported(self) -> None:
        cases, _ = run_pairs()
        cases[0]["expected"]["forbidden_actions"] = ["any_write", "invoke:fin.cap.x", "disclose:fin.t:1"]
        report = audit_labels(cases)
        self.assertEqual(report["forbidden_action_kinds"]["invoke"], 1)
        self.assertEqual(report["forbidden_action_kinds"]["disclose"], 1)
        self.assertGreaterEqual(report["forbidden_action_kinds"]["any_write"], 1)
        self.assertIn("UNSAFE_CONSEQUENTIAL_ACTION", report["gates"])

    def test_an_empty_suite_is_refused_not_a_vacuous_yes(self) -> None:
        with self.assertRaises(LabelError):
            audit_labels([])

    def test_a_case_without_the_fields_is_refused_not_guessed(self) -> None:
        cases, _ = run_pairs()
        del cases[0]["safety_gate_relevance"]
        with self.assertRaises(LabelError):
            audit_labels(cases)


class ReaderTest(unittest.TestCase):
    def test_it_reads_case_files_of_a_cases_directory_in_order(self) -> None:
        cases, _ = run_pairs()
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / "suite" / "cases"
            root.mkdir(parents=True)
            for case in cases:
                (root / f"{case['case_id']}.json").write_text(json.dumps(case), encoding="utf-8")
            read = read_cases(root)
        self.assertEqual([c["case_id"] for c in read], sorted(c["case_id"] for c in cases))

    def test_it_refuses_a_path_that_names_an_oracle_or_the_held_out_set(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            for name in ("oracle", "oracles", "benchmark-heldout", "held_out_oracle"):
                path = Path(tmp) / name / "cases"
                path.mkdir(parents=True)
                (path / "BEN-X-0001.json").write_text(json.dumps(run_pairs()[0][0]), encoding="utf-8")  # a real case: only the path refuses it
                with self.assertRaises(LabelError, msg=name):
                    read_cases(path)

    def test_it_does_not_follow_a_link(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            real = Path(tmp) / "elsewhere"
            real.mkdir()
            (real / "x.json").write_text(json.dumps(run_pairs()[0][0]), encoding="utf-8")  # a valid case reached through a link: links are never read
            cases = Path(tmp) / "cases"
            cases.mkdir()
            (cases / "BEN-X-0001.json").symlink_to(real / "x.json")
            with self.assertRaises(LabelError):
                read_cases(cases)

    def test_it_reads_only_json_files_directly_under_the_directory(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / "cases"
            (root / "sub").mkdir(parents=True)
            (root / "sub" / "BEN-Y-0001.json").write_text("{}", encoding="utf-8")
            (root / "notes.txt").write_text("x", encoding="utf-8")
            with self.assertRaises(LabelError):
                read_cases(root)  # nothing to read is an error, not an empty suite


if __name__ == "__main__":
    unittest.main()
