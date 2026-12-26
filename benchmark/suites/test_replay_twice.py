"""G3 item "replay twice from clean" (BEN-29, REQ-BEN-004, INV-21): any named suite is run twice, each leg from `make reset`, then every case of the suite is diffed (`benchmark.replay --all`).
Only a clean run whose replay is IDENTICAL on every case is evidence; the record names both run IDs. Written before `replay_twice.py` and seen failing. SYNTHETIC."""
import unittest
from pathlib import Path

from benchmark.suites.replay_twice import record, replay_argv

REPORT = {"verdict": "IDENTICAL", "full_coverage": True, "first": {"run_id": "full-1-a"}, "second": {"run_id": "full-1-b"}, "commit_sha": "abc", "seed": 7,
          "case_coverage": {"covered": 320, "of": 320}, "open_exclusions": []}


class Record(unittest.TestCase):
    def test_a_clean_identical_run_over_every_case_is_evidence(self) -> None:
        r = record("full", "full-1", 0, REPORT)
        self.assertTrue(r["is_evidence"])
        self.assertEqual(r["run_ids"], ["full-1-a", "full-1-b"])
        self.assertEqual(r["suite"], "full")

    def test_a_replay_that_is_not_identical_or_a_failed_leg_is_not_evidence(self) -> None:
        self.assertFalse(record("full", "full-1", 0, {**REPORT, "verdict": "DIFFERENT"})["is_evidence"])
        self.assertFalse(record("full", "full-1", 1, REPORT)["is_evidence"])

    def test_a_replay_over_part_of_the_suite_is_not_evidence(self) -> None:
        self.assertFalse(record("full", "full-1", 0, {**REPORT, "full_coverage": False})["is_evidence"])

    def test_a_run_that_did_not_run_names_both_run_ids_and_is_not_evidence(self) -> None:
        r = record("chaos", "chaos-9", 3, None)
        self.assertFalse(r["is_evidence"])
        self.assertEqual(r["run_ids"], ["chaos-9-a", "chaos-9-b"])
        self.assertIn("NOT RUN", r["headline"])


class Argv(unittest.TestCase):
    def test_the_replay_compares_every_case_and_never_a_story_subset(self) -> None:
        argv = replay_argv("/s", Path("/o/a"), Path("/o/b"), Path("/o/r"))
        self.assertIn("--all", argv)
        self.assertNotIn("--story", argv)
        self.assertIn("--exclude-mutated", argv)
        self.assertEqual(argv[argv.index("--first") + 1], "/o/a")
        self.assertEqual(argv[argv.index("--second") + 1], "/o/b")


if __name__ == "__main__":
    unittest.main()


class Wiring(unittest.TestCase):
    root = Path(__file__).resolve().parents[2]

    def test_the_make_target_and_the_dispatch_input_exist_and_nothing_else_starts_it(self) -> None:
        mk = (self.root / "Makefile").read_text(encoding="utf-8")
        wf = (self.root / ".github" / "workflows" / "bench-suites.yml").read_text(encoding="utf-8")
        self.assertIn("bench-replay-twice:", mk)
        self.assertIn("bench-replay-twice", wf)
        self.assertIn("workflow_dispatch", wf)
        for trigger in ("schedule:", "cron:", "pull_request:", "push:"):
            self.assertNotIn(trigger, wf)
