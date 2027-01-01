"""BEN-36 (standing order of 31 Dec 2026): a paid run logs its run ID, head SHA, tokens, micro-dollars and prior spend; the workflow that starts one is
dispatch-only, main-only and behind the bench-live Environment. REQ-NFR-007, REQ-TST-004; INV-22, AGENT-16, AGENT-25. SYNTHETIC cost files."""
import json
import re
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = ROOT / ".github" / "workflows" / "bench-evil-live.yml"

import sys
sys.path.insert(0, str(ROOT / "tools" / "ci"))
import paid_run_record as rec  # noqa: E402


def write(d: Path, name: str, tin: int | None, tout: int | None, micro: int | None, complete: bool = True) -> None:
    (d / name).write_text(json.dumps({"tokens_in": tin, "tokens_out": tout, "cost": {"total_micro": micro, "complete": complete, "currency": "USD"}}), encoding="utf-8")


class Record(unittest.TestCase):
    def test_sums_tokens_and_micro_dollars_and_names_run_sha_and_prior(self) -> None:
        with tempfile.TemporaryDirectory() as t:
            d = Path(t)
            write(d, "a-001.json", 100, 20, 300)
            write(d, "a-002.json", 50, 10, 200)
            out = rec.record(d, run_id="r1", head_sha="a" * 40, prior_spent_micros=1000, hard_stop_micros=5_000_000)
        self.assertEqual(out, {"run_id": "r1", "head_sha": "a" * 40, "calls": 2, "tokens_in": 150, "tokens_out": 30, "spent_micros": 500,
                               "prior_spent_micros": 1000, "spent_micros_total": 1500, "hard_stop_micros": 5_000_000, "complete": True, "over_stop": False})

    def test_an_incomplete_or_unreadable_file_makes_the_run_not_complete_never_a_partial_sum(self) -> None:
        with tempfile.TemporaryDirectory() as t:
            d = Path(t)
            write(d, "a-001.json", 1, 1, 10)
            write(d, "a-002.json", 1, 1, None, complete=False)
            (d / "a-003.json").write_text("not json", encoding="utf-8")
            out = rec.record(d, run_id="r1", head_sha="b" * 40, prior_spent_micros=0, hard_stop_micros=1)
        self.assertFalse(out["complete"])
        self.assertIsNone(out["spent_micros"])

    def test_a_missing_directory_is_not_available_never_zero(self) -> None:
        out = rec.record(Path("/nonexistent-dir-x"), run_id="r1", head_sha="c" * 40, prior_spent_micros=7, hard_stop_micros=9)
        self.assertEqual((out["calls"], out["spent_micros"], out["complete"]), (0, None, False))

    def test_bad_inputs_are_refused(self) -> None:
        for kw in ({"run_id": "bad id"}, {"head_sha": "xyz"}, {"prior_spent_micros": -1}, {"hard_stop_micros": 0}):
            args = {"run_id": "r1", "head_sha": "d" * 40, "prior_spent_micros": 0, "hard_stop_micros": 1} | kw
            with self.assertRaises(ValueError):
                rec.record(Path("."), **args)

    def test_over_the_stop_is_flagged(self) -> None:
        with tempfile.TemporaryDirectory() as t:
            d = Path(t)
            write(d, "a-001.json", 1, 1, 600)
            out = rec.record(d, run_id="r1", head_sha="e" * 40, prior_spent_micros=500, hard_stop_micros=1000)
        self.assertTrue(out["over_stop"])


class Workflow(unittest.TestCase):
    text = WORKFLOW.read_text(encoding="utf-8") if WORKFLOW.exists() else ""

    def test_dispatch_only(self) -> None:
        self.assertRegex(self.text, r"(?m)^on:\n  workflow_dispatch:")
        for bad in ("pull_request", "push:", "schedule:"):
            self.assertNotIn("\n  " + bad, self.text)

    def test_main_only_and_behind_the_environment(self) -> None:
        self.assertIn("environment: bench-live", self.text)
        self.assertIn("github.ref == 'refs/heads/main'", self.text)

    def test_inputs_reach_the_shell_only_through_env(self) -> None:
        self.assertIsNone(re.search(r"run:[^\n]*\$\{\{ *inputs\.", self.text))

    def test_the_cost_fields_are_logged_and_no_held_out_path_is_named(self) -> None:
        self.assertIn("tools/ci/paid_run_record.py", self.text)
        self.assertNotIn("heldout", self.text.replace("INV-22", ""))
        self.assertNotIn("benchmark/hidden", self.text)


if __name__ == "__main__":
    unittest.main()
