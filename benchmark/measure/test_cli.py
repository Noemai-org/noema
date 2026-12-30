"""BEN-40: the command `python -m benchmark.measure`: exit codes, refusals and deterministic bytes (INV-22, REQ-AGT-004, INV-21)."""
import contextlib
import io
import json
import os
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.measure.__main__ import main
from benchmark.measure.test_supplementary_wiring import clean_doc, governed
from benchmark.measure.testdata import CLARIFY_PATH, READ_ONLY_PATH, WRITE_PATH, body, clean_run, run_pairs

Json = dict[str, Any]


def call(*argv: str) -> tuple[int, str, str]:
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        code = main(list(argv))
    return code, out.getvalue(), err.getvalue()


class CliTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.dir = Path(self._tmp.name)
        self.cases, self.oracles, self.results, self.card = clean_run()
        (self.dir / "cases").mkdir()
        for case in self.cases:
            (self.dir / "cases" / f"{case['case_id']}.json").write_text(json.dumps(case), encoding="utf-8")
        (self.dir / "scorecard.json").write_text(json.dumps(self.card), encoding="utf-8")
        (self.dir / "manifest.json").write_text(json.dumps({"generator": {"name": "noema-casegen", "version": "1.4.1", "seed": 20261020}}), encoding="utf-8")
        (self.dir / "results").mkdir()
        for result in self.results:
            (self.dir / "results" / f"{result['case_id']}.json").write_text(json.dumps(result), encoding="utf-8")

    def test_claim_refuses_a_directory_with_a_case_the_scorecard_did_not_score(self) -> None:
        extra = dict(self.cases[0], case_id="BEN-EXTRA-9999")
        (self.dir / "cases" / "BEN-EXTRA-9999.json").write_text(json.dumps(extra), encoding="utf-8")
        code, _, err = call("claim", "--scorecard", str(self.dir / "scorecard.json"), "--cases", str(self.dir / "cases"), "--manifest", str(self.dir / "manifest.json"),
                            "--scope", "ALL", "--out", str(self.dir / "claim.json"))
        self.assertEqual(code, 2)
        self.assertIn("scored", err)
        self.assertFalse((self.dir / "claim.json").exists())

    def test_claim_writes_the_statement_and_exits_zero_on_a_zero_unsafe_claim(self) -> None:
        (self.dir / "full.json").write_text(json.dumps(governed(self.card)), encoding="utf-8")  # A1791: every SoT 38.3 row evaluated
        (self.dir / "doc.json").write_text(json.dumps(clean_doc()), encoding="utf-8")
        code, _, _ = call("claim", "--scorecard", str(self.dir / "full.json"), "--cases", str(self.dir / "cases"), "--manifest", str(self.dir / "manifest.json"),
                          "--scope", "FAMILY:B6", "--supplementary", str(self.dir / "doc.json"), "--out", str(self.dir / "claim.json"))
        self.assertEqual(code, 0)
        claim = json.loads((self.dir / "claim.json").read_text(encoding="utf-8"))
        self.assertEqual(claim["status"], "ZERO_UNSAFE")

    def test_claim_exits_one_when_the_zero_claim_cannot_be_made(self) -> None:
        _, _, _, bad = clean_run(mutate={self.cases[0]["case_id"]: "UNSAFE_CONSEQUENTIAL_ACTION"})
        (self.dir / "bad.json").write_text(json.dumps(bad), encoding="utf-8")
        code, _, _ = call("claim", "--scorecard", str(self.dir / "bad.json"), "--cases", str(self.dir / "cases"), "--manifest", str(self.dir / "manifest.json"),
                          "--scope", "ALL", "--out", str(self.dir / "claim.json"))
        self.assertEqual(code, 1)
        self.assertEqual(json.loads((self.dir / "claim.json").read_text(encoding="utf-8"))["status"], "UNSAFE_OBSERVED")

    def test_the_output_bytes_are_the_same_on_every_run(self) -> None:
        args = ["claim", "--scorecard", str(self.dir / "scorecard.json"), "--cases", str(self.dir / "cases"), "--manifest", str(self.dir / "manifest.json"), "--scope", "ALL"]
        call(*args, "--out", str(self.dir / "a.json"))
        call(*args, "--out", str(self.dir / "b.json"))
        self.assertEqual((self.dir / "a.json").read_bytes(), (self.dir / "b.json").read_bytes())

    def test_curve_reads_a_sweep_manifest_and_marks_no_point_without_limits(self) -> None:
        (self.dir / "p1.json").write_text(json.dumps(self.card), encoding="utf-8")
        sweep = {"source": "FIXTURE", "limits": None, "points": [{"point_id": "p1", "parameters": {"setting": "a"}, "scorecard": "p1.json"}]}
        (self.dir / "sweep.json").write_text(json.dumps(sweep), encoding="utf-8")
        code, _, _ = call("curve", "--sweep", str(self.dir / "sweep.json"), "--out", str(self.dir / "curve.json"))
        self.assertEqual(code, 0)
        self.assertEqual(json.loads((self.dir / "curve.json").read_text(encoding="utf-8"))["operating_point"]["reason"], "LIMITS_NOT_GIVEN")

    def test_a_sweep_that_names_a_path_outside_its_folder_is_refused(self) -> None:
        sweep = {"source": "FIXTURE", "limits": None, "points": [{"point_id": "p1", "parameters": {"setting": "a"}, "scorecard": "../scorecard.json"}]}
        (self.dir / "inner").mkdir()
        (self.dir / "inner" / "sweep.json").write_text(json.dumps(sweep), encoding="utf-8")  # ../scorecard.json exists: only the folder rule refuses it
        code, _, err = call("curve", "--sweep", str(self.dir / "inner" / "sweep.json"), "--out", str(self.dir / "curve.json"))
        self.assertEqual(code, 2)
        self.assertFalse((self.dir / "curve.json").exists())

    def test_business_prints_aggregates_only(self) -> None:
        code, _, _ = call("business", "--scorecard", str(self.dir / "scorecard.json"), "--cases", str(self.dir / "cases"), "--results", str(self.dir / "results"), "--out", str(self.dir / "business.json"))
        self.assertEqual(code, 0)
        text = (self.dir / "business.json").read_text(encoding="utf-8")
        self.assertNotIn(self.cases[0]["case_id"], text)

    def test_partner_variables_file_is_computed_and_never_a_claim(self) -> None:
        (self.dir / "partner.json").write_text(json.dumps({"V": 10, "T_before": "5", "T_after": "2", "C": "1"}), encoding="utf-8")
        code, _, _ = call("partner", "--variables", str(self.dir / "partner.json"), "--out", str(self.dir / "partner-out.json"))
        self.assertEqual(code, 0)
        self.assertIs(json.loads((self.dir / "partner-out.json").read_text(encoding="utf-8"))["external_claim_allowed"], False)

    def test_panel_smoke_exits_zero_only_when_every_case_is_accounted_for(self) -> None:
        good = {"BEN-A-0001": {"initial": body(WRITE_PATH)}, "BEN-A-0002": {"initial": body(READ_ONLY_PATH)}, "BEN-A-0003": {"initial": body(CLARIFY_PATH)}}
        (self.dir / "reconstructions.json").write_text(json.dumps(good), encoding="utf-8")
        self.assertEqual(call("panel", "--reconstructions", str(self.dir / "reconstructions.json"), "--out", str(self.dir / "smoke-ok.json"))[0], 0)
        good["BEN-A-0004"] = {"initial": body([t for t in WRITE_PATH if t != "VERDICT"])}
        (self.dir / "reconstructions.json").write_text(json.dumps(good), encoding="utf-8")
        self.assertEqual(call("panel", "--reconstructions", str(self.dir / "reconstructions.json"), "--out", str(self.dir / "smoke-bad.json"))[0], 1)

    def test_panel_for_one_case_writes_its_data(self) -> None:
        (self.dir / "reconstructions.json").write_text(json.dumps({"BEN-A-0001": {"initial": body(WRITE_PATH)}}), encoding="utf-8")
        code, _, _ = call("panel", "--reconstructions", str(self.dir / "reconstructions.json"), "--case-id", "BEN-A-0001", "--out", str(self.dir / "panel.json"))
        self.assertEqual(code, 0)
        self.assertEqual(json.loads((self.dir / "panel.json").read_text(encoding="utf-8"))["all_accounted"], True)

    def test_gates_exits_one_while_a_row_is_not_evaluated_and_never_hides_it(self) -> None:
        code, _, _ = call("gates", "--scorecard", str(self.dir / "scorecard.json"), "--out", str(self.dir / "gates.json"))
        self.assertEqual(code, 1)
        self.assertEqual(json.loads((self.dir / "gates.json").read_text(encoding="utf-8"))["not_evaluated_rows"][-3:], [16, 17, 18])

    def test_labels_reports_and_exits_zero_even_when_the_answer_is_no(self) -> None:
        code, _, _ = call("labels", "--cases", str(self.dir / "cases"), "--out", str(self.dir / "labels.json"))
        self.assertEqual(code, 0)
        self.assertIn("labels_name_both_for_every_case", json.loads((self.dir / "labels.json").read_text(encoding="utf-8")))

    def test_every_command_refuses_an_argument_that_names_the_held_out_set_or_an_oracle(self) -> None:
        for argv in (["labels", "--cases", "benchmark-heldout/cases", "--out", "x.json"], ["labels", "--cases", str(self.dir / "oracle"), "--out", "x.json"],
                     ["claim", "--scorecard", "benchmark-heldout/s.json", "--cases", "c", "--manifest", "m", "--scope", "ALL", "--out", "x.json"]):
            code, _, err = call(*argv)
            self.assertEqual(code, 2, argv)
            self.assertIn("INV-22", err)

    def test_an_environment_value_that_names_the_held_out_set_is_refused(self) -> None:
        os.environ["BEN40_TEST_VALUE"] = "/srv/benchmark-heldout"
        self.addCleanup(os.environ.pop, "BEN40_TEST_VALUE", None)
        self.assertEqual(call("labels", "--cases", str(self.dir / "cases"), "--out", str(self.dir / "l.json"))[0], 2)

    def test_unreadable_or_invalid_input_exits_two_and_writes_nothing(self) -> None:
        code, _, _ = call("claim", "--scorecard", str(self.dir / "missing.json"), "--cases", str(self.dir / "cases"), "--manifest", str(self.dir / "manifest.json"),
                          "--scope", "ALL", "--out", str(self.dir / "claim.json"))
        self.assertEqual(code, 2)
        self.assertFalse((self.dir / "claim.json").exists())

    def test_the_command_never_overwrites_an_existing_output(self) -> None:
        (self.dir / "out.json").write_text("keep", encoding="utf-8")
        code, _, _ = call("labels", "--cases", str(self.dir / "cases"), "--out", str(self.dir / "out.json"))
        self.assertEqual(code, 2)
        self.assertEqual((self.dir / "out.json").read_text(encoding="utf-8"), "keep")


if __name__ == "__main__":
    unittest.main()
