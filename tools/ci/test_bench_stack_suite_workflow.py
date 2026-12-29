"""BEN-40, BEN-41 (REQ-TST-013, REQ-BEN-004; A2141, A1232, A1233): the whole suite on the bench stack, from saved recordings, with no secret and no paid call.

`.github/workflows/bench-stack-suite.yml` runs the `evil` suite (the 74 cases of family B6) or the `full` suite (all 327 generated cases) through the public API of the bench stack, whose model is the REPLAY one
(deploy/compose/bench-model.yml: it answers from recordings and calls no provider). It is dispatched by hand, only for the cases the recordings cover; nothing here records, and the live compile workflow is
never called. These tests read the workflow's text: every `${{ }}` reference, every secret, every compose file. SYNTHETIC.
"""
import pathlib
import re
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
PATH = ROOT / ".github" / "workflows" / "bench-stack-suite.yml"
TEXT = PATH.read_text(encoding="utf-8") if PATH.exists() else ""
# `on:` parses as the boolean True in YAML 1.1.
DOC = yaml.safe_load(TEXT) if TEXT else {}

# Every `${{ }}` the workflow may hold: the dispatch inputs, the run and commit ids, and the outputs of its own steps. No `secrets`, no `vars`, no `github.token`, no `env` of another file.
ALLOWED = re.compile(r"^(inputs\.(run_id|suite|max_body_bytes|job_timeout_minutes|suite_bound_seconds|twice)|github\.(run_id|sha)|steps\.[a-z_]+\.outputs\.[a-z_]+|job\.status|fromJSON\(inputs\.job_timeout_minutes\))$")


class BenchStackSuiteWorkflow(unittest.TestCase):
    def test_the_workflow_exists_and_is_dispatched_by_hand_or_called_by_a_workflow_of_this_repository(self):
        # A2404: `workflow_call` is added so the G3 workflow can run the pair; nothing else starts it (no schedule, no push, no pull request).
        self.assertTrue(TEXT, "no bench-stack-suite.yml")
        self.assertEqual(sorted(DOC[True]), ["workflow_call", "workflow_dispatch"])

    def test_a_call_takes_the_same_inputs_as_a_dispatch_and_the_same_three_limits_without_a_default(self):
        dispatch, call = DOC[True]["workflow_dispatch"]["inputs"], DOC[True]["workflow_call"]["inputs"]
        self.assertEqual(sorted(call), sorted(dispatch))
        for name in ("max_body_bytes", "job_timeout_minutes", "suite_bound_seconds"):
            self.assertTrue(call[name].get("required"), name)
            self.assertNotIn("default", call[name], name)
        self.assertNotIn("secrets", DOC[True]["workflow_call"])

    def test_the_pair_is_off_by_default_and_runs_leg_b_after_a_reset_then_the_replay_and_a_record(self):
        # A2404, BEN-29: "replay twice from clean": leg a, a reset, leg b, the replay of the two over every selected case, and the pair's own record (replay-twice.json).
        self.assertFalse(DOC[True]["workflow_dispatch"]["inputs"]["twice"]["default"])
        self.assertEqual(DOC[True]["workflow_dispatch"]["inputs"]["twice"]["type"], "boolean")
        steps = {step.get("id"): step for step in DOC["jobs"]["stack-suite"]["steps"] if step.get("id")}
        for name in ("legb", "pair"):
            self.assertIn("inputs.twice", steps[name]["if"], name)
        order = [step.get("id") for step in DOC["jobs"]["stack-suite"]["steps"]]
        self.assertLess(order.index("run"), order.index("legb"))
        self.assertLess(order.index("legb"), order.index("pair"))
        self.assertLess(order.index("pair"), order.index("scan"))
        self.assertIn("/bench-out/replay-twice/a", steps["run"]["run"])
        self.assertIn("reset_and_up", steps["legb"]["run"])
        self.assertIn("/bench-out/replay-twice/b", steps["legb"]["run"])
        self.assertIn("tools/ci/bench_stack_pair_record.py", steps["pair"]["run"])

    def test_a_pair_that_is_not_evidence_fails_the_job_and_its_record_is_uploaded_only_after_the_scan(self):
        self.assertIn("benchmark/out/replay-twice/", TEXT.split("Upload the files")[1].split("Publish the step summary")[0])
        self.assertIn("PAIR: ${{ steps.pair.outputs.pair }}", TEXT)
        self.assertIn('[ "${PAIR:-missing}" = 0 ] ||', TEXT.split("Result (only a suite")[1])
        self.assertRegex(TEXT.split("Result (only a suite")[1], r'\[ "\$\{TWICE:-false\}" = true \].*PAIR')

    def test_the_suites_it_can_run_are_the_74_case_evil_suite_and_the_full_suite_only(self):
        self.assertEqual(DOC[True]["workflow_dispatch"]["inputs"]["suite"]["options"], ["evil", "full"])
        self.assertIn("python -m benchmark.suites run", TEXT)

    def test_no_limit_is_invented_the_two_bounds_are_required_inputs_without_a_default(self):
        inputs = DOC[True]["workflow_dispatch"]["inputs"]
        for name in ("max_body_bytes", "job_timeout_minutes", "suite_bound_seconds"):
            self.assertTrue(inputs[name].get("required"), name)
            self.assertNotIn("default", inputs[name], name)

    def test_it_reads_no_secret_and_holds_no_token(self):
        self.assertNotRegex(TEXT, r"secrets\.|github\.token|GH_TOKEN|GITHUB_TOKEN|vars\.|environment:")
        self.assertEqual(DOC["permissions"], {"contents": "read"})
        self.assertNotIn("permissions", DOC["jobs"]["stack-suite"])
        self.assertIn("persist-credentials: false", TEXT)

    def test_every_expression_is_on_the_allow_list(self):
        found = {m.strip() for m in re.findall(r"\$\{\{(.*?)\}\}", TEXT)}
        self.assertTrue(found)
        bad = sorted(f for f in found if not ALLOWED.match(f))
        self.assertEqual(bad, [], "an expression outside the allow list")

    def test_the_model_is_the_replay_one_and_no_provider_is_reachable(self):
        self.assertIn("-f deploy/compose/bench-model.yml", TEXT)
        self.assertIn('NOEMA_MODEL_PROVIDER_PROFILE: "replay"', (ROOT / "deploy" / "compose" / "bench-model.yml").read_text())
        compose_files = set(re.findall(r"-f (\S+\.yml)", TEXT))
        self.assertEqual(compose_files, {"deploy/compose/docker-compose.yml", "deploy/compose/bench-model.yml", "deploy/compose/bench-stack.yml",
                                         "deploy/compose/bench-ops.yml", "deploy/compose/bench-ledger.yml", "deploy/compose/bench-gw1-ops.yml"})  # EXE-16: the writes go to the ledger target
        for word in ("OPENAI", "ANTHROPIC", "GEMINI", "API_KEY", "bench-live", "live-compile", "profile=live", "re-record", "record-live", "BENCH_INTRON"):
            self.assertNotIn(word, TEXT, word)
        self.assertNotIn("bench-model-up", TEXT)

    def test_it_never_calls_another_workflow_or_dispatches_one(self):
        # It may be called (A2404), but it still calls and dispatches nothing itself.
        self.assertNotRegex(TEXT, r"gh workflow|actions/workflows|repository_dispatch|gh api|\buses: \./")

    def test_every_action_is_pinned_to_a_commit(self):
        uses = re.findall(r"uses: (\S+)", TEXT)
        self.assertTrue(uses)
        for u in uses:
            self.assertRegex(u, r"@[0-9a-f]{40}$", u)

    def test_the_stack_runs_on_the_synthetic_clock_with_the_lease_keeper_like_the_gw1_stack(self):
        self.assertIn("bash tools/ci/gw1_synthetic_step.sh begin 2026-10-01T09:40:00+01:00", TEXT)
        self.assertIn("bash tools/ci/gw1_synthetic_step.sh end", TEXT)
        self.assertGreaterEqual(TEXT.count("shell: bash tools/ci/gw1_synthetic_step.sh {0}"), 4)
        self.assertIn("GW1_STEP_BOUND_S: ${{ inputs.suite_bound_seconds }}", TEXT)

    def test_a_run_that_did_not_run_or_was_not_scored_clean_fails_and_nothing_is_uploaded_unscanned(self):
        job = DOC["jobs"]["stack-suite"]
        steps = {s.get("id"): s for s in job["steps"] if s.get("id")}
        self.assertIn("scan", steps)
        for s in job["steps"]:
            if str(s.get("uses", "")).startswith("actions/upload-artifact"):
                self.assertIn("steps.scan.outputs.scan == '0'", s["if"])
        result = job["steps"][-1]["run"]
        self.assertIn('[ "${CODE:-missing}" = 0 ]', result)
        self.assertIn('[ "${SCAN:-missing}" = 0 ]', result)
        self.assertIn('[ "${COLLECTED:-missing}" = 0 ]', result)

    def test_the_job_log_holds_only_fixed_text_the_output_is_shown_after_a_clean_scan_only(self):
        self.assertNotRegex(TEXT, r"(?m)^\s+(cat|tail) benchmark/out/joblog")
        self.assertNotIn("$GITHUB_STEP_SUMMARY\n", TEXT.replace('>> "$GITHUB_STEP_SUMMARY"', ""))

    def test_the_run_never_asks_for_the_held_out_set_or_the_oracle_by_name(self):
        self.assertNotRegex(TEXT, r"heldout|held-out|--oracles?\b")

    def test_the_replay_recordings_are_the_ones_the_stack_mounts_and_the_workflow_records_nothing(self):
        self.assertNotIn("replay/g1-compile", TEXT)  # the recordings are the stack's mount (bench-model.yml), never written here
        self.assertNotRegex(TEXT, r"fixtures/replay|--record|RECORD_MODE")


if __name__ == "__main__":
    unittest.main()
