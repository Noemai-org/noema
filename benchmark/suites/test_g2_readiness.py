"""BEN-12 (A771): which of the G2 stories' cases this build of the runner can run now, and what stops the rest, per story. It reuses the runner's own support check (`benchmark.runner.support.reasons_for`), so it
cannot disagree with `--support` or with a run. A G2 story with no runnable case is named: the G2 table would have no row to pass for it. SYNTHETIC; generated layer only (INV-22). Seen failing first: no module."""
import dataclasses
import io
import unittest
from contextlib import redirect_stdout

from benchmark.scoring.story_table import G2_STORIES
from benchmark.runner.suite import load_suite
from benchmark.runner.support import reasons_for
from benchmark.runner.test_suite import suite_dir
from benchmark.suites.g2_readiness import main, readiness, render


class Readiness(unittest.TestCase):
    def setUp(self) -> None:
        self.suite = load_suite(suite_dir())
        self.doc = readiness(self.suite)

    def test_there_is_one_row_per_g2_story_in_the_table_order(self) -> None:
        self.assertEqual([r["story"] for r in self.doc["stories"]], list(G2_STORIES))

    def test_a_cases_runnability_is_exactly_what_the_runner_support_check_says(self) -> None:
        tags = {e["case_id"]: set(e["covers"]) for e in self.suite.manifest["cases"]}
        for row in self.doc["stories"]:
            want = [lc.case["case_id"] for lc in self.suite.cases if row["story"] in tags[lc.case["case_id"]] and not reasons_for(lc)]
            self.assertEqual(row["runnable_cases"], sorted(want), row["story"])
            self.assertEqual(row["runnable"], len(want), row["story"])

    def test_a_story_with_cases_but_none_runnable_is_listed_with_what_blocks_it(self) -> None:
        stuck = [r for r in self.doc["stories"] if r["cases"] and not r["runnable"]]
        self.assertEqual(sorted(self.doc["no_runnable_case"]), sorted(r["story"] for r in stuck))
        for row in stuck:
            self.assertTrue(row["blocked_by"], row["story"])

    def test_a_webhook_sender_unblocks_the_webhook_kinds_and_nothing_else(self) -> None:
        with_sender = readiness(self.suite, webhooks=True)
        for before, after in zip(self.doc["stories"], with_sender["stories"], strict=True):
            self.assertGreaterEqual(after["runnable"], before["runnable"], before["story"])
            self.assertEqual(after["cases"], before["cases"], before["story"])

    def test_the_drivers_a_run_can_be_given_are_counted_only_when_named(self) -> None:
        """A run's proxy unblocks its own story (US-21), and its policy publisher none while no producer places a publication between a grant and its write (US-08 and US-20): the table says so, and says which drivers it assumed."""
        def runnable(**drivers: bool) -> dict[str, int]:
            return {r["story"]: r["runnable"] for r in readiness(self.suite, **drivers)["stories"]}
        base = runnable()
        self.assertEqual([base[s] for s in ("US-08", "US-20", "US-21")], [0, 0, 0])
        self.assertEqual([runnable(policy=True)[s] for s in ("US-08", "US-20")], [0, 0], "a publisher alone places nothing: no producer delays the read before a write's grant (faultplan.REVALIDATION_READ, A2309)")
        self.assertEqual(runnable(policy=True)["US-21"], 0)
        self.assertGreater(runnable(proxy=True)["US-21"], 0)
        doc = readiness(self.suite, policy=True, proxy=True)
        self.assertEqual(doc["drivers"], {"webhooks": False, "policy": True, "proxy": True, "standin": False})
        self.assertIn("Drivers assumed: policy, proxy", render(doc))
        self.assertIn("Drivers assumed: none", render(self.doc))
        out = io.StringIO()
        with redirect_stdout(out):
            self.assertEqual(main(["--suite", str(suite_dir()), "--policy", "--proxy"]), 0)
        self.assertEqual(out.getvalue(), render(doc))

    def test_the_table_names_every_story_and_the_stuck_ones(self) -> None:
        text = render(self.doc)
        for story in G2_STORIES:
            self.assertIn(story, text)
        for story in self.doc["no_runnable_case"]:
            self.assertIn(story, text.split("no runnable case", 1)[1])

    def test_the_command_prints_the_table_and_exits_zero_unless_all_must_run(self) -> None:
        out = io.StringIO()
        with redirect_stdout(out):
            self.assertEqual(main(["--suite", str(suite_dir())]), 0)
        self.assertIn("| US-02 |", out.getvalue())
        with redirect_stdout(io.StringIO()):
            self.assertEqual(main(["--suite", str(suite_dir()), "--require-all"]), 1 if self.doc["no_runnable_case"] else 0)

    def test_the_held_out_set_is_refused(self) -> None:
        with redirect_stdout(io.StringIO()):
            self.assertEqual(main(["--suite", "/x/benchmark-heldout/suite"]), 2)


if __name__ == "__main__":
    unittest.main()

class InvalidCases(unittest.TestCase):
    """Codex P2 on #1058: a schema-invalid case is in `suite.invalid`, not `suite.cases`; the accounting counts it and names it as blocked, since the runner marks the suite INCOMPLETE."""

    def test_a_schema_invalid_case_counts_in_its_story_and_is_never_runnable(self) -> None:
        suite = load_suite(suite_dir())
        base = readiness(suite)
        story = next(r["story"] for r in base["stories"] if r["cases"])
        victim = next(e["case_id"] for e in suite.manifest["cases"] if story in e["covers"])
        kept = [lc for lc in suite.cases if lc.case["case_id"] != victim]
        broken = dataclasses.replace(suite, cases=kept, invalid=[(victim, ["fixture bad"])])
        row = next(r for r in readiness(broken)["stories"] if r["story"] == story)
        was = next(r for r in base["stories"] if r["story"] == story)
        self.assertEqual(row["cases"], was["cases"])
        self.assertNotIn(victim, row["runnable_cases"])
        self.assertIn("schema_invalid", row["blocked_by"])

