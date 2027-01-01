"""REC-07, SEC-16 (REQ-AUD-007, REQ-AUD-005, REQ-OPS-003; INV-11; the Founder's order of 30 Dec 2026, F): the anchor publisher is a scheduled job in the `anchor-store`
Environment, one workflow, with no new network path from `deploy/`.

`.github/workflows/anchor-publisher.yml` builds `record-anchor` and runs `verify`, then `publish-once`, then `status` (the Founder's ruling of 1 Jan 2027: the Record is checked against the anchors already stored before a new one is written). Every value comes from the Environment's fields
(secrets and variables, none defaulted in the workflow); a missing one stops the run with exit 2 naming the field, which reads as "not known", never as a pass (SEC-16).
These tests read the parsed workflow. They run nothing and read no secret. SYNTHETIC."""
import json
import pathlib
import re
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import yamlload  # noqa: E402

ROOT = pathlib.Path(__file__).resolve().parents[2]
PATH = ROOT / ".github" / "workflows" / "anchor-publisher.yml"
TEXT = PATH.read_text(encoding="utf-8") if PATH.exists() else ""
DOC = yamlload.load(TEXT, str(PATH)) if TEXT else {}
JOB = (DOC.get("jobs") or {}).get("publish", {}) if DOC else {}
STEPS = JOB.get("steps", [])
RUNS = [s.get("run", "") for s in STEPS]
ALL_RUN = "\n".join(RUNS)
FIELDS = ("ANCHOR_BUCKET", "ANCHOR_REGION", "ANCHOR_WRITER_KEY_ID", "ANCHOR_WRITER_SECRET", "ANCHOR_VERIFIER_KEY_ID", "ANCHOR_VERIFIER_SECRET")
FIELDS_OF_THE_RUN = ("ANCHOR_RECORD_DSN", "ANCHOR_RESULT_DSN", "ANCHOR_PACK_ID", "ANCHOR_RUN_TIMEOUT_S", "ANCHOR_CURRENCY_TOLERANCE_S")


def index_of(needle: str) -> int:
    for i, r in enumerate(RUNS):
        if needle in r:
            return i
    return -1


class TheAnchorPublisherWorkflow(unittest.TestCase):
    def test_it_exists_and_runs_on_a_schedule_or_by_hand_never_on_a_pull_request(self) -> None:
        self.assertTrue(TEXT, "no anchor-publisher.yml")
        on = DOC[True] if True in DOC else DOC["on"]
        self.assertEqual(sorted(on), ["schedule", "workflow_dispatch"])
        self.assertEqual(len(on["schedule"]), 1)

    def test_the_schedule_is_the_packs_interval(self) -> None:
        """The cadence is the pack's `interval_s` (a Founder value, SYNTHETIC in the pack); a change of one without the other fails here."""
        pack = json.loads((ROOT / "packs" / "fintech" / "limits" / "anchor_limits.json").read_text(encoding="utf-8"))
        interval = pack["anchor_publisher"]["interval_s"]
        cron = yamlload.load(TEXT, str(PATH))[True if True in DOC else "on"]["schedule"][0]["cron"].split()
        self.assertEqual(len(cron), 5)
        minute, hour = cron[0], cron[1]
        self.assertRegex(minute, r"^[0-9]+$")
        self.assertNotEqual(minute, "0", "not on the hour: scheduled runs on the hour are delayed")
        self.assertEqual(cron[2:], ["*", "*", "*"])
        self.assertEqual(interval, 3600 if hour == "*" else None, "the cron is hourly only while the pack's interval is 3600 s")

    def test_it_runs_only_from_main_in_the_anchor_store_environment(self) -> None:
        self.assertEqual(JOB.get("environment"), "anchor-store")
        self.assertIn("github.ref == 'refs/heads/main'", JOB.get("if", ""))

    def test_the_token_reads_the_repository_and_nothing_else(self) -> None:
        self.assertEqual(DOC.get("permissions"), {"contents": "read"})
        self.assertNotIn("permissions", JOB, "a job-level block could widen it")

    def test_the_checkout_keeps_no_credential_and_every_action_is_pinned_to_a_commit(self) -> None:
        for s in STEPS:
            uses = s.get("uses")
            if uses:
                self.assertRegex(uses, r"^[\w./-]+@[0-9a-f]{40}$", uses)
            if uses and uses.startswith("actions/checkout@"):
                self.assertIs(s["with"]["persist-credentials"], False)

    def test_a_missing_field_stops_the_run_before_anything_is_built_or_written_and_names_only_the_field(self) -> None:
        guard = index_of("exit 2")
        self.assertGreaterEqual(guard, 0, "no step refuses a missing field")
        self.assertLess(guard, index_of("go build"))
        self.assertLess(guard, index_of("publish-once"))
        env = STEPS[guard].get("env", {})
        for f in FIELDS + FIELDS_OF_THE_RUN:
            self.assertIn(f, env, f"the guard does not read {f}")
            self.assertRegex(RUNS[guard], re.escape(f))
        self.assertNotRegex(RUNS[guard], r"echo[^\n]*\$\{?" + "(" + "|".join(FIELDS + FIELDS_OF_THE_RUN) + ")", "the guard echoes a value")

    def test_the_six_anchor_values_come_from_the_environment_and_no_value_is_written_in_the_workflow(self) -> None:
        for f in FIELDS:
            self.assertRegex(TEXT, r"(secrets|vars)\." + f + r"\b")
        for f in FIELDS_OF_THE_RUN:
            self.assertRegex(TEXT, r"(secrets|vars)\." + f + r"\b")
        self.assertNotRegex(TEXT, r"(AKIA|ASIA)[0-9A-Z]{16}")
        self.assertNotRegex(TEXT, r"postgres(ql)?://")

    def test_no_default_is_given_to_a_value(self) -> None:
        self.assertNotRegex(TEXT, r"(secrets|vars)\.[A-Z_]+\s*\|\|", "a field with a fallback is a default")
        self.assertNotRegex(TEXT, r":-[^}\s]", "a shell default")

    def test_it_lists_the_store_then_verifies_then_reads_the_status_and_publishes_in_between_only_as_the_ruling_says(self) -> None:
        """Ruling 5 of 1 Jan 2027: publish-once runs before verify only when a store listing shows zero anchors; otherwise it runs after verify."""
        names = [s.get("name", "") for s in STEPS]
        listing = next(i for i, s in enumerate(STEPS) if "store-count" in s.get("run", ""))
        first = next(i for i, s in enumerate(STEPS) if "publish-once" in s.get("run", "") and "anchors == '0'" in s.get("if", ""))
        verify = index_of(" verify")
        later = next(i for i, s in enumerate(STEPS) if "publish-once" in s.get("run", "") and "anchors != '0'" in s.get("if", ""))
        status = index_of(" status")
        self.assertTrue(listing < first < verify < later < status, (names, listing, first, verify, later, status))
        self.assertEqual(sum("publish-once" in r for r in RUNS), 2, "exactly one publish step per case")

    def test_the_listing_reads_the_count_from_the_commands_own_line_and_an_unreadable_store_stops_the_run(self) -> None:
        run = STEPS[next(i for i, s in enumerate(STEPS) if "store-count" in s.get("run", ""))]
        self.assertEqual(run.get("id"), "listing")
        self.assertIn("set -euo pipefail", run["run"])
        self.assertRegex(run["run"], r'"anchors":')
        self.assertRegex(run["run"], r"test -n ")  # no count parsed means no output: the step fails, never an empty store
        self.assertRegex(run["run"], r"GITHUB_OUTPUT")
        self.assertNotIn("continue-on-error", run)

    def test_the_listing_step_script_outputs_the_count_for_an_empty_store_a_populated_one_and_fails_for_an_unreadable_one(self) -> None:
        """Runs the step's own script with a stand-in `record-anchor`, in the three cases (ruling 5: test both the empty and the populated store). SYNTHETIC."""
        import os
        import subprocess
        import tempfile
        script = STEPS[next(i for i, s in enumerate(STEPS) if "store-count" in s.get("run", ""))]["run"]
        cases = (('echo \'{"msg":"RECORD_ANCHOR_STORE_LISTING","anchors":0,"tenants":2}\'', 0, "anchors=0"),
                 ('echo \'{"msg":"RECORD_ANCHOR_STORE_LISTING","anchors":7,"tenants":2}\'', 0, "anchors=7"),
                 ("exit 2", 2, None), ("echo nothing-parsable", 1, None))
        for body, want_code, want_output in cases:
            with tempfile.TemporaryDirectory() as d:
                exe = pathlib.Path(d) / "record-anchor"
                exe.write_text("#!/bin/sh\n" + body + "\n")
                exe.chmod(0o755)
                out = pathlib.Path(d) / "out"
                out.write_text("")
                done = subprocess.run(["bash", "-c", script], env={"PATH": os.environ["PATH"], "RUNNER_TEMP": d, "GITHUB_OUTPUT": str(out)}, capture_output=True, text=True, check=False)
                self.assertEqual(done.returncode != 0, want_code != 0, (body, done.returncode, done.stderr))
                self.assertEqual(out.read_text().strip(), want_output or "", body)

    def test_verifys_exit_code_is_never_masked_and_it_runs_in_both_cases(self) -> None:
        verify = STEPS[index_of(" verify")]
        self.assertNotIn("if", verify, "verify runs whether the store was empty or not")
        self.assertNotIn("continue-on-error", verify)
        self.assertNotRegex(verify["run"], r"\|\||;\s*true|\bset \+e\b|\bexit 0\b")

    def test_the_two_publish_conditions_are_exclusive_and_cover_every_outcome_of_the_listing(self) -> None:
        conds = sorted(s["if"] for s in STEPS if "publish-once" in s.get("run", ""))
        self.assertEqual(conds, ["steps.listing.outputs.anchors != '0'", "steps.listing.outputs.anchors == '0'"])

    def test_no_step_hides_a_failure_and_the_shell_stops_on_one(self) -> None:
        self.assertNotRegex(ALL_RUN, r"\|\|\s*(true|:)\b")
        self.assertNotIn("continue-on-error", TEXT)
        for r in RUNS:
            if r:
                self.assertRegex(r, r"set -euo pipefail")

    def test_the_files_that_hold_a_credential_are_private_and_nothing_prints_a_value(self) -> None:
        self.assertRegex(ALL_RUN, r"umask 077")
        self.assertNotRegex(ALL_RUN, r"\bset -x\b|\bcat\s+\"?\$")
        self.assertNotRegex(TEXT, r"upload-artifact", "the files that hold a credential are never an artifact")

    def test_the_binary_is_built_outside_the_tree_and_the_job_has_a_deadline(self) -> None:
        self.assertRegex(ALL_RUN, r"go build -o \"?\$RUNNER_TEMP/")
        self.assertIsInstance(JOB.get("timeout-minutes"), int)

    def test_a_run_is_never_cancelled_by_another(self) -> None:
        self.assertEqual(DOC.get("concurrency", {}).get("cancel-in-progress"), False)
        self.assertIn("github.run_id", DOC.get("concurrency", {}).get("group", ""), "tools/ci/test_workflow_concurrency.py: a non-pull-request group is unique per run")

    def test_it_adds_no_network_path_from_the_deploy_folder(self) -> None:
        self.assertNotIn("deploy/compose", ALL_RUN)
        self.assertNotRegex(TEXT, r"docker\s+(compose|run)|--network")


if __name__ == "__main__":
    unittest.main()
