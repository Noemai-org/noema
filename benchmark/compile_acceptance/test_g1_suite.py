"""UND-15, UND-16 (A1233; REQ-INT-002, REQ-TST-004; INV-22, AGENT-12, AGENT-25): the `g1` suite. It takes every case of BO's `benchmark/replay/g1_inputs.json` through the compile route once and records every call for the replay
provider, and nothing else: no golden example runs (the goldens have their own suite), and unlike the record-only pass that follows the goldens, a case that is not recorded fails the run (a replay with a case missing
would refuse the G1 run's request at the model service). The backend is the scripted stand-in of test_cli.py (SYNTHETIC)."""
import json
import tempfile
import unittest
from pathlib import Path

from benchmark.compile_acceptance.record_only import DEFAULT_PATH
from benchmark.compile_acceptance.test_cli import KEY, argv, run_main

G1_IDS = [c["case_id"] for c in json.loads(DEFAULT_PATH.read_text(encoding="utf-8"))["cases"]]


def g1(tmp: str, *extra: str, dry: bool = False) -> list[str]:
    """The command of the `g1` suite: the default inputs file (BO's), no `--skip-record-only`."""
    base = argv(tmp, dry=dry)
    base.remove("--skip-record-only")
    return base + ["--g1", *extra]


class G1Suite(unittest.TestCase):
    def test_the_suite_takes_every_case_of_the_inputs_file_once_and_runs_no_golden(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            code, out, _, built = run_main(g1(tmp), {"OPENAI_API_KEY": KEY})
            self.assertEqual(code, 0, out)
            self.assertEqual(built[0].calls(), len(G1_IDS))
            root = Path(tmp) / "out"
            manifest = json.loads((root / "recordings" / "manifest.json").read_text())
            self.assertEqual([r["case_id"] for r in manifest["recordings"]], G1_IDS)
            run = json.loads((root / "run.json").read_text())
            self.assertEqual((run["cases"], [r["case_id"] for r in run["record_only"]], {r["status"] for r in run["record_only"]}), ([], G1_IDS, {"RECORDED"}))
            self.assertEqual(run["suite"], "g1")

    def test_a_case_that_is_not_recorded_fails_the_run_where_the_record_only_pass_of_the_goldens_never_does(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            code, out, _, _ = run_main(g1(tmp), {"OPENAI_API_KEY": KEY}, fail_record_only=True)
            self.assertEqual(code, 1, out)
            self.assertIn("ERROR", out)
            run = json.loads((Path(tmp) / "out" / "run.json").read_text())
            self.assertEqual({r["status"] for r in run["record_only"]}, {"ERROR"})

    def test_the_budget_stop_fails_the_run_and_the_cases_it_did_not_reach_are_not_run(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            code, _, _, _ = run_main(g1(tmp, "--prior-spent-micros", "4999990"), {"OPENAI_API_KEY": KEY})
            self.assertEqual(code, 1)
            run = json.loads((Path(tmp) / "out" / "run.json").read_text())
            self.assertEqual((run["stopped"], run["record_only"][0]["status"], run["record_only"][-1]["status"]), (True, "RECORDED", "NOT_RUN"))

    def test_a_run_without_a_key_or_with_no_room_is_not_run_and_never_a_pass(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            code, _, err, built = run_main(g1(tmp), {})
            self.assertEqual((code, built), (3, []))
            self.assertIn("not run", err.lower())

    def test_the_dry_run_prices_the_g1_cases_only_and_calls_nothing(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            code, out, _, built = run_main(g1(tmp, dry=True), {})
            self.assertEqual(code, 3, out)
            self.assertEqual(built[0].calls(), 0)
            for case_id in G1_IDS:
                self.assertIn(case_id, out)
            self.assertNotIn("G-A", out)
            self.assertFalse((Path(tmp) / "out" / "recordings").exists())

    def test_the_suite_cannot_be_combined_with_the_probe_or_with_skipping_the_record_only_pass(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            for other in (["--probe"], ["--skip-record-only"]):
                code, _, _, built = run_main(g1(tmp, *other), {"OPENAI_API_KEY": KEY})
                self.assertEqual((code, built), (2, []), other)

    def test_the_summary_names_the_cases_that_were_not_recorded_and_has_no_table_of_goldens(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            run_main(g1(tmp), {"OPENAI_API_KEY": KEY}, fail_record_only=True)
            first = (Path(tmp) / "out" / "summary.md").read_text().splitlines()[0]
            self.assertEqual(first, "FAILING: " + " ".join(G1_IDS))
            self.assertNotIn("## Golden examples", (Path(tmp) / "out" / "summary.md").read_text())
        with tempfile.TemporaryDirectory() as tmp:
            run_main(g1(tmp), {"OPENAI_API_KEY": KEY})
            self.assertEqual((Path(tmp) / "out" / "summary.md").read_text().splitlines()[0], "FAILING: none")

    def test_the_key_is_in_no_file_and_no_line_of_output(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            _, out, err, _ = run_main(g1(tmp), {"OPENAI_API_KEY": KEY})
            self.assertNotIn(KEY, out + err)
            for path in (Path(tmp) / "out").rglob("*"):
                if path.is_file():
                    self.assertNotIn(KEY, path.read_text())


if __name__ == "__main__":
    unittest.main()
