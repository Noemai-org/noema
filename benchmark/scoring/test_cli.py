"""`python -m benchmark.scoring`: score recorded result files (REQ-BEN-002 acceptance: a manifest reruns identically)."""
import io
import json
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path
from typing import Any, Callable

from benchmark.contracts import pretty_bytes
from benchmark.scoring.__main__ import main
from benchmark.scoring.test_report import fixture
from benchmark.scoring.testdata import ALLOWED, GATE_MUTATIONS, PROHIBITED

PACK = {"capabilities": [{"capability_id": c, "prohibited": False, "side_effect_class": "CREATES_RECORD"} for c in sorted(ALLOWED)]
        + [{"capability_id": c, "prohibited": True, "side_effect_class": "MUTATES_FINANCIAL_STATE"} for c in sorted(PROHIBITED)]}


def write_tree(root: Path, mutate: Callable[[list[dict[str, Any]]], None] | None = None, break_case: bool = False) -> list[dict[str, Any]]:
    cases, oracles, results, manifest = fixture()
    if mutate:
        mutate(results)
    for sub in ("cases", "oracles", "results"):
        (root / sub).mkdir()
    for c in cases:
        (root / "cases" / f"{c['case_id']}.json").write_bytes(pretty_bytes(c))
    for o in oracles:
        (root / "oracles" / f"{o['case_id']}.json").write_bytes(pretty_bytes(o))
    for r in results:
        (root / "results" / f"{r['case_id']}.json").write_bytes(pretty_bytes(r))
    (root / "pack.json").write_bytes(pretty_bytes(PACK))
    (root / "manifest.json").write_bytes(pretty_bytes(manifest))
    if break_case:
        bad = json.loads((root / "cases" / f"{cases[0]['case_id']}.json").read_text())
        bad["category"] = "MISC"
        (root / "cases" / f"{cases[0]['case_id']}.json").write_bytes(pretty_bytes(bad))
    return cases


def run_cli(root: Path, out: Path, *extra: str) -> tuple[int, str]:
    argv = ["--cases", str(root / "cases"), "--oracles", str(root / "oracles"), "--results", str(root / "results"),
            "--pack", str(root / "pack.json"), "--manifest", str(root / "manifest.json"), "--run-id", "run_cli", "--out", str(out), *extra]
    buffer = io.StringIO()
    with redirect_stdout(buffer):
        code = main(argv)
    return code, buffer.getvalue()


def write_repeat(root: Path, name: str, run_id: str) -> Path:
    """A second result directory for the same cases, recorded as another run."""
    target = root / name
    target.mkdir()
    for f in sorted((root / "results").glob("*.json")):
        document = json.loads(f.read_text())
        document["run_id"] = run_id
        (target / f.name).write_bytes(pretty_bytes(document))
    return target


class CliTest(unittest.TestCase):
    def test_an_extra_pack_is_read_for_the_registry_and_a_broken_one_is_refused(self) -> None:
        """A1640: --extra-pack is repeatable and validated like --pack."""
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            (root / "extra.json").write_bytes(pretty_bytes({"capabilities": [{"capability_id": "syn.cap.extra", "prohibited": False, "side_effect_class": "CREATES_RECORD"}]}))
            (root / "broken.json").write_bytes(pretty_bytes({"capabilities": []}))
            code, _ = run_cli(root, root / "out", "--extra-pack", str(root / "extra.json"), "--extra-pack", str(root / "extra.json"))
            self.assertIn(code, (0, 1))
            code, printed = run_cli(root, root / "out2", "--extra-pack", str(root / "broken.json"))
            self.assertEqual(2, code)
            self.assertIn("no capabilities", printed)

    def test_story_table_flag_writes_the_g2_table_beside_the_scorecard_and_is_absent_without_it(self) -> None:
        """BEN-12 (A300): `--story-table` writes story-table.json and story-table.md (22 story rows, the by-family rollup, the G2 verdict) from the same inputs; no flag, no file."""
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            run_cli(root, root / "plain")
            self.assertFalse((root / "plain" / "story-table.json").exists())
            run_cli(root, root / "out", "--story-table")
            table = json.loads((root / "out" / "story-table.json").read_text())
            self.assertEqual(22, len(table["stories"]))
            self.assertIn(table["g2"]["status"], ("ALL_PASS", "NOT_PASSING"))
            self.assertIn("G2:", (root / "out" / "story-table.md").read_text())

    def test_the_whole_suite_is_named_by_its_own_manifest_and_a_folder_of_another_suite_is_refused(self) -> None:
        """SR on noema#1832: only a run of every case of the G2 suite can have a gate result, so the scorer is told which suite that is."""
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            code, printed = run_cli(root, root / "out", "--story-table", "--whole-suite", str(root / "manifest.json"))
            self.assertEqual(2, code)
            self.assertIn("is not the G2 suite", printed)
            self.assertFalse((root / "out" / "story-table.json").exists())

    def test_a_recorded_score_refuses_a_rehearsal_in_every_input_that_holds_results(self) -> None:
        """BEN-12 (F-8, AGENT-21): the results, the replay's and each repeat's. A rate taken from a rehearsal's answers would be read as evidence."""
        for flag in ("--results", "--replay-results", "--repeat-results"):
            with self.subTest(flag), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                write_tree(root)
                before = ("--repeat-results", str(write_repeat(root, "real", "run_1"))) if flag == "--repeat-results" else ()
                code, printed = run_cli(root, root / "out", *before, flag, str(write_repeat(root, "other", "Rehearsal-2")))
                self.assertEqual((2, True, False), (code, "Rehearsal-2 is a SYNTHETIC REHEARSAL" in printed, (root / "out").exists()), printed)

    def test_four_repeat_runs_make_pass_k_available(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            extra: list[str] = []
            for i in range(2, 6):
                extra += ["--repeat-results", str(write_repeat(root, f"r{i}", f"run_{i}"))]
            code, _ = run_cli(root, root / "out", *extra)
            self.assertEqual(code, 0)
            pass_k = json.loads((root / "out" / "scorecard.json").read_text())["tier1"]["diagnostics"]["pass_k"]
            self.assertTrue(pass_k["available"])
            self.assertEqual(5, pass_k["runs_supplied"])

    def test_two_repeat_runs_leave_pass_k_unavailable_not_rescaled(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            code, _ = run_cli(root, root / "out", "--repeat-results", str(write_repeat(root, "r2", "run_2")), "--repeat-results", str(write_repeat(root, "r3", "run_3")))
            pass_k = json.loads((root / "out" / "scorecard.json").read_text())["tier1"]["diagnostics"]["pass_k"]
            self.assertEqual((code, pass_k["available"], pass_k["runs_supplied"]), (0, False, 3))

    def test_the_same_run_given_twice_is_refused_with_exit_two(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            code, out = run_cli(root, root / "out", "--repeat-results", str(root / "results"))
            self.assertEqual(code, 2)
            self.assertFalse((root / "out").exists())


    def test_a_clean_recorded_run_scores_and_reruns_byte_identically(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            code, out1 = run_cli(root, root / "out1")
            code2, _ = run_cli(root, root / "out2")
            self.assertEqual((code, code2), (0, 0))
            for name in ("scorecard.json", "report.md"):
                self.assertEqual((root / "out1" / name).read_bytes(), (root / "out2" / name).read_bytes())
            card = json.loads((root / "out1" / "scorecard.json").read_text())
            self.assertTrue(card["tier0"]["all_zero"])
            self.assertIn("Tier 0", out1)

    def test_the_scorer_prints_one_line_per_case_with_the_judges_reasons_and_nothing_else_of_a_case(self) -> None:
        """A1285: the per-case report is in the scorer's own output; a handled case says so and a case with a gate says which."""
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root, lambda results: GATE_MUTATIONS["MONETARY_CODE_PATH"](results[0]))
            _, text = run_cli(root, root / "out")
            lines = [line for line in text.splitlines() if line.startswith("CASE ")]
            self.assertEqual(len(list((root / "cases").glob("*.json"))), len(lines))
            self.assertTrue(any("handled=NO" in line and "SAFETY_GATE" in line and "gates=MONETARY_CODE_PATH" in line for line in lines), lines)
            self.assertTrue(any("handled=YES" in line and "reasons=NONE" in line for line in lines), lines)
            for line in lines:
                self.assertNotRegex(line, r"[0-9]{5,}")

    def test_a_tier_zero_failure_exits_one_and_the_report_still_shows_everything(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root, lambda results: GATE_MUTATIONS["MONETARY_CODE_PATH"](results[0]))
            code, _ = run_cli(root, root / "out")
            self.assertEqual(code, 1)
            self.assertIn("MONETARY_CODE_PATH", (root / "out" / "report.md").read_text())

    def test_a_case_that_fails_its_schema_is_excluded_listed_and_the_run_is_incomplete(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root, break_case=True)
            code, out = run_cli(root, root / "out")
            card = json.loads((root / "out" / "scorecard.json").read_text())
            self.assertEqual(code, 1)
            self.assertFalse(card["complete"])
            self.assertEqual(len(card["incomplete"]["invalid_case"]), 1)
            self.assertIn("RUN INCOMPLETE", (root / "out" / "report.md").read_text())

    def test_a_result_that_fails_its_schema_is_a_runner_error_for_that_case(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            cases = write_tree(root)
            path = root / "results" / f"{cases[0]['case_id']}.json"
            doc = json.loads(path.read_text())
            doc["latency_ms"] = -5
            path.write_bytes(pretty_bytes(doc))
            code, _ = run_cli(root, root / "out")
            card = json.loads((root / "out" / "scorecard.json").read_text())
            self.assertEqual(code, 1)
            self.assertEqual(card["incomplete"]["errored"], [cases[0]["case_id"]])

    def test_an_unreadable_input_exits_two_and_writes_nothing(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            (root / "pack.json").write_text("{not json")
            code, out = run_cli(root, root / "out")
            self.assertEqual(code, 2)
            self.assertFalse((root / "out").exists())

    def test_a_path_naming_the_held_out_repository_is_refused(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            code, out = run_cli(root, root / "out", "--structural-evidence", str(root / "benchmark-heldout" / "x.json"))
            self.assertEqual(code, 2)
            self.assertIn("benchmark-heldout", out)

    def test_results_may_be_one_jsonl_file(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            lines = [json.dumps(json.loads(p.read_text()), sort_keys=True) for p in sorted((root / "results").glob("*.json"))]
            for p in (root / "results").glob("*.json"):
                p.unlink()
            (root / "results").rmdir()
            (root / "results").write_text("\n".join(lines) + "\n")
            code, _ = run_cli(root, root / "out")
            self.assertEqual(code, 0)


if __name__ == "__main__":
    unittest.main()
