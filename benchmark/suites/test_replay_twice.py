"""G3 item "replay twice from clean" (BEN-29, REQ-BEN-004, INV-21): any named suite is run twice, each leg from `make reset`, then every case of the suite is diffed (`benchmark.replay --all`).
Only a clean run whose replay is IDENTICAL on every case is evidence; the record names both run IDs. Written before `replay_twice.py` and seen failing. SYNTHETIC."""
import unittest
from pathlib import Path

from benchmark.suites.replay_twice import record, refusal, replay_argv

REPORT = {"verdict": "IDENTICAL", "full_coverage": True, "first": {"run_id": "full-1-a"}, "second": {"run_id": "full-1-b"}, "commit_sha": "abc", "seed": 7,
          "case_coverage": {"covered": 320, "of": 320}, "open_exclusions": []}


class Record(unittest.TestCase):
    def test_a_clean_identical_run_over_every_case_is_evidence(self) -> None:
        r = record("full", "full-1", 0, REPORT, reset_done=True, selected=320)
        self.assertTrue(r["is_evidence"])
        self.assertEqual(r["run_ids"], ["full-1-a", "full-1-b"])
        self.assertEqual(r["suite"], "full")

    def test_a_replay_that_is_not_identical_or_a_failed_leg_is_not_evidence(self) -> None:
        self.assertFalse(record("full", "full-1", 0, {**REPORT, "verdict": "DIFFERENT"}, reset_done=True, selected=320)["is_evidence"])
        self.assertFalse(record("full", "full-1", 1, REPORT, reset_done=True, selected=320)["is_evidence"])

    def test_a_replay_over_part_of_the_suite_is_not_evidence(self) -> None:
        self.assertFalse(record("full", "full-1", 0, {**REPORT, "full_coverage": False}, reset_done=True, selected=320)["is_evidence"])

    def test_a_run_that_did_not_run_names_both_run_ids_and_is_not_evidence(self) -> None:
        r = record("chaos", "chaos-9", 3, None, reset_done=False, selected=None)
        self.assertFalse(r["is_evidence"])
        self.assertEqual(r["run_ids"], ["chaos-9-a", "chaos-9-b"])
        self.assertIn("NOT RUN", r["headline"])


class Refusals(unittest.TestCase):
    def test_a_mode_suite_is_refused_until_its_legs_run_in_the_stack_with_that_mode(self) -> None:  # SR2 on noema#1918, new finding 3
        for name in ("evil-fabricated_amounts", "evil-decide_confident_wrong:intent", "evil-reassurance"):
            self.assertIsNotNone(refusal(name), name)
            self.assertIn("evil", refusal(name) or "")

    def test_the_suites_that_can_be_replayed_are_not_refused(self) -> None:
        for name in ("us", "chaos", "evil", "smoke", "full"):
            self.assertIsNone(refusal(name), name)


class Argv(unittest.TestCase):
    def test_the_replay_compares_every_case_and_never_a_story_subset(self) -> None:
        argv = replay_argv("/s", Path("/o/a"), Path("/o/b"), Path("/o/r"), Path("/o/ex.json"))
        self.assertIn("--all", argv)
        self.assertNotIn("--story", argv)
        self.assertIn("--exclude-mutated", argv)
        self.assertEqual(argv[argv.index("--open-exclusions") + 1], "/o/ex.json")
        self.assertEqual(argv[argv.index("--first") + 1], "/o/a")
        self.assertEqual(argv[argv.index("--second") + 1], "/o/b")

    def test_a_selection_with_no_open_exclusion_drops_no_case_and_names_no_registry(self) -> None:
        argv = replay_argv("/s", Path("/o/a"), Path("/o/b"), Path("/o/r"))
        self.assertNotIn("--exclude-mutated", argv)
        self.assertNotIn("--open-exclusions", argv)
        self.assertIn("--all", argv)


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

    def test_the_dispatch_keeps_the_pair_s_verdict_and_names_the_smoke_suite_as_suites_json_does(self) -> None:  # SR2 findings 3 and 5
        wf = (self.root / ".github" / "workflows" / "bench-suites.yml").read_text(encoding="utf-8")
        upload = wf[wf.index("actions/upload-artifact"):]
        for path in ("benchmark/out/replay-twice/replay-twice.json", "benchmark/out/replay-twice/replay/"):
            self.assertIn(path, upload)
        summary = wf[wf.index("name: Summary"):wf.index("actions/upload-artifact")]
        self.assertIn("benchmark/out/replay-twice/replay-twice.json", summary)
        self.assertIn("benchmark/out/replay-twice/replay/replay.md", summary)
        self.assertIn('[ "$SUITE" = "smoke-30" ] && twice_suite="smoke"', wf)
        self.assertNotIn('"$SUITE" != "g1" ]; then\n            make bench-replay-twice', wf)  # g1 is refused by the module, not skipped silently
