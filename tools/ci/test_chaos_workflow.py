"""TST-06 (REQ-TST-009; A2295): the chaos subset is a required check under 15 minutes, and the full chaos matrix runs nightly with its run id recorded.

`.github/workflows/chaos.yml` runs four crash points (the first four of REQ-TST-008) and the TEN-06 hostility families (one fault per proxy family) on every merge that touches Trust, Execution, Outcome,
the Evidence Layer or the adapters; the schedule (and a hand dispatch) runs the whole crash matrix and the whole hostility proxy suite and writes the run id into the job summary and an artifact.
These tests read the workflow's text. Chaos tooling is a pre-release check: nothing here puts the crash tag into an image. No secret, no paid call. SYNTHETIC.
"""
import pathlib
import re
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
PATH = ROOT / ".github" / "workflows" / "chaos.yml"
TEXT = PATH.read_text(encoding="utf-8") if PATH.exists() else ""
# `on:` parses as the boolean True in YAML 1.1.
DOC = yaml.safe_load(TEXT) if TEXT else {}
SUBSET_POINTS = (
    "before_the_spend_commits",
    "after_the_spend_commits_and_before_dispatch",
    "after_dispatch,_before_the_response_is_classified",
    "the_target_commits_and_the_response_is_lost",
)
ALLOWED = re.compile(r"^(github\.workflow|github\.event\.pull_request\.number \|\| github\.run_id|github\.event\.pull_request\.head\.sha|github\.event_name == 'pull_request'|github\.(event_name|event\.pull_request\.base\.sha|run_id|run_attempt|sha)|needs\.[a-z-]+\.(outputs\.[a-z_]+|result)|steps\.[a-z_]+\.outputs\.[a-z_]+|matrix\.[a-z_]+|job\.status|runner\.temp)$")


class ChaosWorkflow(unittest.TestCase):
    def test_the_workflow_exists_and_triggers_on_pull_requests_main_a_schedule_and_a_dispatch(self) -> None:
        self.assertTrue(TEXT, "no chaos.yml")
        on = DOC[True]
        self.assertEqual(sorted(on), ["pull_request", "push", "schedule", "workflow_dispatch"])
        self.assertEqual(on["push"]["branches"], ["main"])
        self.assertTrue(on["schedule"][0]["cron"])

    def test_the_required_check_is_the_job_named_chaos_and_it_always_reports(self) -> None:
        job = DOC["jobs"]["chaos"]
        self.assertEqual(job["if"], "always()")
        self.assertIn("subset", job["needs"])
        self.assertIn("nightly", job["needs"])
        self.assertNotRegex(TEXT, r"paths:|paths-ignore:", "a path filter at the trigger would stop the required check from reporting")

    def test_the_subset_is_under_fifteen_minutes_and_runs_on_the_touched_paths_only(self) -> None:
        subset = DOC["jobs"]["subset"]
        self.assertLessEqual(subset["timeout-minutes"], 15)
        self.assertIn("needs.changed.outputs.run == 'true'", subset["if"])
        self.assertIn("pull_request", subset["if"] + DOC["jobs"]["changed"]["steps"][-1]["run"])
        for path in ("trust", "execution", "outcome", "evidence", "adapters"):
            self.assertRegex(TEXT, rf"services/core/[^\n]*{path}", path)

    def test_the_subset_runs_the_four_crash_points_and_one_fault_per_proxy_family(self) -> None:
        for point in SUBSET_POINTS:
            self.assertIn(point, TEXT, point)
        self.assertIn("TestCrashMatrix", TEXT)
        self.assertIn("^TestTEN06", TEXT)
        self.assertRegex(TEXT, r"TEN_RESULT id=TEN-06 seed=\[0-9\]\+ families=5 pass=true")
        self.assertIn("--- PASS: TestCrashMatrix/$point", TEXT, "each named point is counted, not assumed: a renamed point would make -run match nothing")

    def test_the_nightly_runs_the_whole_matrix_and_records_the_run_id(self) -> None:
        nightly = DOC["jobs"]["nightly"]
        self.assertIn("schedule", nightly["if"])
        self.assertIn("workflow_dispatch", nightly["if"])
        text = "\n".join(step["run"] for step in nightly["steps"] if "run" in step)
        self.assertRegex(text, r"go test [^\n]*-count=3[^\n]*-run '\^\(TestCrashMatrix\|TestCrashAfterVerdictStored\)\$'")
        self.assertIn("github.run_id", TEXT)
        self.assertIn("GITHUB_STEP_SUMMARY", TEXT)
        self.assertIn("actions/upload-artifact", TEXT)
        self.assertIn('echo "CHAOS_RUN_ID=$CHAOS_RUN_ID"', TEXT)
        self.assertIn("chaos-nightly-*.txt", TEXT)

    def test_each_guard_line_that_turns_the_job_red_is_pinned(self) -> None:  # BO1 attack pass, 28 Dec: hand mutants M1 to M4 of these lines survived the older tests
        lines = TEXT.splitlines()
        for marker in (
            "--- SKIP' \"$RUNNER_TEMP/crash.txt\"",
            "--- FAIL' \"$RUNNER_TEMP/crash.txt\"",
            "the planted fault did not apply",
            "the base commit is not in the checkout",
            "--- SKIP' \"$RUNNER_TEMP/trust.txt\"",
        ):
            hits = [line for line in lines if marker in line]
            self.assertTrue(hits, f"no line carries the guard {marker!r}")
            for line in hits:
                self.assertIn("exit 1", line, f"the guard {marker!r} no longer ends the step with exit 1")

    def test_it_reads_no_secret_and_holds_no_token(self) -> None:
        self.assertNotRegex(TEXT, r"secrets\.|github\.token|GH_TOKEN|GITHUB_TOKEN|vars\.|id-token")
        self.assertEqual(DOC["permissions"], {"contents": "read"})
        self.assertIn("persist-credentials: false", TEXT)

    def test_every_expression_is_on_the_allow_list_and_every_action_is_pinned(self) -> None:
        found = {m.strip() for m in re.findall(r"\$\{\{(.*?)\}\}", TEXT)}
        self.assertTrue(found)
        self.assertEqual(sorted(f for f in found if not ALLOWED.match(f)), [])
        for use in re.findall(r"uses:\s*(\S+)", TEXT):
            self.assertRegex(use, r"@[0-9a-f]{40}$", use)

    def test_the_crash_tag_never_reaches_an_image_or_a_compose_file(self) -> None:
        for path in list(ROOT.rglob("Dockerfile*")) + list((ROOT / "deploy").rglob("*.yml")):
            if ".git" in path.parts:
                continue
            self.assertNotIn("crashinject", path.read_text(encoding="utf-8", errors="ignore"), str(path))

    def test_it_calls_no_other_workflow_and_no_paid_or_live_run(self) -> None:
        self.assertNotRegex(TEXT, r"workflow_call|gh workflow|repository_dispatch|gh api|bench-live|API_KEY|OPENAI|ANTHROPIC|GEMINI")


if __name__ == "__main__":
    unittest.main()
