"""BEN-40, BEN-41 (REQ-TST-013, REQ-BEN-004; A2141, A1232, A1233): the whole suite on the bench stack, from saved recordings, with no secret and no paid call.

`.github/workflows/bench-stack-suite.yml` runs the `evil` suite (the 74 cases of family B6) or the `full` suite (all 327 generated cases) through the public API of the bench stack, whose model is the REPLAY one
(deploy/compose/bench-model.yml: it answers from recordings and calls no provider). It is dispatched by hand, only for the cases the recordings cover; nothing here records, and the live compile workflow is
never called. These tests read the workflow's text: every `${{ }}` reference, every secret, every compose file. SYNTHETIC.
"""
import os
import pathlib
import re
import shutil
import subprocess
import tempfile
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
PATH = ROOT / ".github" / "workflows" / "bench-stack-suite.yml"
TEXT = PATH.read_text(encoding="utf-8") if PATH.exists() else ""
# `on:` parses as the boolean True in YAML 1.1.
DOC = yaml.safe_load(TEXT) if TEXT else {}

# Every `${{ }}` the workflow may hold: the dispatch inputs, the run and commit ids, and the outputs of its own steps. No `secrets`, no `vars`, no `github.token`, no `env` of another file.
ALLOWED = re.compile(r"^(inputs\.(run_id|suite|mode|max_body_bytes|job_timeout_minutes|suite_bound_seconds)|github\.(run_id|sha)|steps\.[a-z_]+\.outputs\.[a-z_]+|job\.status|fromJSON\(inputs\.job_timeout_minutes\))$")


class BenchStackSuiteWorkflow(unittest.TestCase):
    def test_the_workflow_exists_and_is_started_by_hand_or_called_by_another_workflow_only(self):
        # A2404: callable, but still never started by a push, a pull request or a schedule.
        self.assertTrue(TEXT, "no bench-stack-suite.yml")
        self.assertEqual(sorted(DOC[True]), ["workflow_call", "workflow_dispatch"])

    def test_the_suites_it_can_run_are_the_named_suites_of_the_stack_and_never_g1_or_an_evil_mode(self):
        # g1 has its own workflow; an evil-<mode> suite needs that mode's provider instance (bench-evil-modes.yml).
        self.assertEqual(DOC[True]["workflow_dispatch"]["inputs"]["suite"]["options"], ["smoke", "us", "chaos", "evil", "full"])
        self.assertIn("python -m benchmark.suites run", TEXT)

    def test_no_limit_is_invented_the_two_bounds_are_required_inputs_without_a_default(self):
        for trigger in ("workflow_dispatch", "workflow_call"):
            inputs = DOC[True][trigger]["inputs"]
            for name in ("max_body_bytes", "job_timeout_minutes", "suite_bound_seconds"):
                self.assertTrue(inputs[name].get("required"), (trigger, name))
                self.assertNotIn("default", inputs[name], (trigger, name))

    def test_a_caller_gives_the_same_inputs_as_a_dispatch_and_passes_no_secret(self):
        call, dispatch = DOC[True]["workflow_call"], DOC[True]["workflow_dispatch"]
        self.assertEqual(sorted(call["inputs"]), sorted(dispatch["inputs"]))
        self.assertEqual(sorted(call), ["inputs"])  # no `secrets:`, no `outputs:`
        self.assertEqual({k: v["type"] for k, v in call["inputs"].items()}, {k: "string" for k in call["inputs"]})  # a called workflow has no choice type: the first step checks the values
        self.assertEqual(call["inputs"]["mode"]["default"], "single")
        self.assertEqual(dispatch["inputs"]["mode"]["default"], "single")
        self.assertEqual(dispatch["inputs"]["mode"]["options"], ["single", "pair"])
        self.assertNotRegex(TEXT, r"secrets:\s*inherit")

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
        # It may BE called (workflow_call, A2404); it calls nobody: no job-level `uses`, no local action, no dispatch.
        self.assertNotRegex(TEXT, r"gh workflow|actions/workflows|repository_dispatch|gh api|uses: \./")
        for name, job in DOC["jobs"].items():
            self.assertNotIn("uses", job, name)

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



STEPS = DOC["jobs"]["stack-suite"]["steps"] if TEXT else []


def step(key: str, value: str) -> dict:
    found = [s for s in STEPS if value in str(s.get(key, ""))]
    assert len(found) == 1, f"{key} {value!r}: {len(found)} steps"
    return found[0]


def bash(script: str, **env: str) -> "subprocess.CompletedProcess[str]":
    with tempfile.TemporaryDirectory() as empty:
        return subprocess.run(["bash", "-c", script], cwd=empty, env={"PATH": os.environ.get("PATH", ""), **env}, capture_output=True, text=True, check=False)


@unittest.skipIf(shutil.which("bash") is None, "bash is needed")
class Inputs(unittest.TestCase):
    """CI-01 (A2404): the suite and the mode are checked in the first step, because a called workflow has no choice type."""
    GOOD = {"GIVEN_RUN_ID": "", "SUITE": "evil", "MODE": "single", "BENCH_MAX_BODY_BYTES": "1", "SUITE_BOUND": "1", "JOB_MINUTES": "1"}

    def run_validation(self, **change: str) -> int:
        return bash(step("name", "Validate the inputs")["run"], **{**self.GOOD, **change}).returncode

    def test_every_named_suite_and_both_modes_pass(self):
        for suite in ("smoke", "us", "chaos", "evil", "full"):
            for mode in ("single", "pair"):
                self.assertEqual(0, self.run_validation(SUITE=suite, MODE=mode), (suite, mode))

    def test_g1_an_evil_mode_a_wrong_case_a_blank_and_a_list_are_refused(self):
        for suite in ("g1", "all", "rows", "evil-wrong_principal", "evil-decide_confident_wrong:intent", "Evil", "", "evil full", "evil|full", "../full"):
            self.assertEqual(2, self.run_validation(SUITE=suite), repr(suite))

    def test_a_mode_that_is_not_single_or_pair_is_refused(self):
        for mode in ("", "Pair", "pair ", "twice", "single|pair", "both"):
            self.assertEqual(2, self.run_validation(MODE=mode), repr(mode))

    def test_a_pair_run_id_leaves_room_for_the_two_suffixes(self):
        self.assertEqual(0, self.run_validation(MODE="pair", GIVEN_RUN_ID="a" * 62))
        self.assertEqual(2, self.run_validation(MODE="pair", GIVEN_RUN_ID="a" * 63))
        self.assertEqual(0, self.run_validation(MODE="single", GIVEN_RUN_ID="a" * 64))
        self.assertEqual(2, self.run_validation(MODE="single", GIVEN_RUN_ID="a" * 65))

    def test_the_limits_are_still_refused_when_unset_or_malformed(self):
        for name in ("BENCH_MAX_BODY_BYTES", "SUITE_BOUND", "JOB_MINUTES"):
            for value in ("", "0", "01", "-1", "1.5", "1 2"):
                self.assertEqual(2, self.run_validation(**{name: value}), (name, value))


class PairMode(unittest.TestCase):
    """CI-01 (A2404; BEN-29, SR2 on noema#1918): a pair is two runs of one suite, each from a reset with its own run id, and a replay diff of every case of the two. Not run here."""

    def test_leg_a_keeps_the_id_for_a_single_run_and_adds_a_for_a_pair(self):
        run = next(s for s in STEPS if s.get("id") == "run")["run"]
        self.assertIn('if [ "$MODE" = pair ]; then run_id="${base_run_id}-a"; leg_dir="${SUITE}-a"; fi', run)
        self.assertIn('--out "/bench-out/suites/$leg_dir" --run-id "$run_id"', run)
        self.assertEqual(1, run.count("benchmark.generator generate"))  # one suite, generated once, run twice

    def test_leg_b_resets_the_stack_and_the_ledger_before_it_starts_and_says_so(self):
        leg = next(s for s in STEPS if s.get("id") == "legb")
        self.assertEqual("always() && inputs.mode == 'pair' && (steps.run.outputs.code == '0' || steps.run.outputs.code == '1')", leg["if"])
        run = leg["run"]
        order = [run.index(c) for c in ("make bench-down", "down --volumes --remove-orphans", "make reset", "make bench-up", "ledger_stack.sh qualify", "benchmark.suites run")]
        self.assertEqual(order, sorted(order))
        self.assertIn('--out "/bench-out/suites/${SUITE}-b" --run-id "$b_id" --commit-sha "$COMMIT" --reset-done', run)
        self.assertIn('b_id="${BASE_RUN_ID}-b"', run)
        self.assertEqual(leg["env"]["BASE_RUN_ID"], "${{ steps.run.outputs.base_run_id }}")
        # a failed reset or start is a failed leg, never a run on the old stack
        self.assertIn("make reset >> benchmark/out/joblog/reset-b.log 2>&1 || up=2", run)
        self.assertIn('[ "$up" -ne 0 ] || make bench-up', run)
        # the clock is the synthetic span's own: leg B sets none
        self.assertNotIn("date -s", run)
        self.assertNotIn("timedatectl", run)
        self.assertIn("shell: bash tools/ci/gw1_synthetic_step.sh {0}", TEXT[TEXT.index("id: legb"):TEXT.index("id: legreplay")])

    def test_leg_b_runs_after_leg_a_logs_are_captured_and_before_the_stack_is_stopped(self):
        ids = [s.get("id") or s.get("name", "")[:20] for s in STEPS]
        self.assertLess(ids.index("logs"), ids.index("legb"))
        self.assertLess(ids.index("legb"), ids.index("legreplay"))
        self.assertLess(ids.index("legreplay"), ids.index("Stop the stack (insi"))

    def test_leg_b_logs_are_collected_and_a_missing_one_fails_the_leg(self):
        run = next(s for s in STEPS if s.get("id") == "legb")["run"]
        self.assertIn('[ -s "benchmark/out/service-logs-b/$svc.log" ] || code=3', run)
        self.assertIn("kill -0 \"$logpid\" 2>/dev/null || code=3", run)

    def test_the_replay_diffs_every_case_of_the_legs_own_selection_and_applies_no_exclusion(self):
        replay = next(s for s in STEPS if s.get("id") == "legreplay")
        self.assertEqual("always() && inputs.mode == 'pair' && steps.legb.outputs.leg_b != ''", replay["if"])
        run = replay["run"]
        self.assertIn('python -m benchmark.replay --suite "/bench-out/suites/${SUITE}-a/subset" --first "/bench-out/suites/${SUITE}-a/run" --second "/bench-out/suites/${SUITE}-b/run" --all', run)
        self.assertNotIn("--exclude-mutated", run)
        self.assertNotIn("--story", run)

    def test_the_pair_files_are_scanned_and_uploaded(self):
        self.assertIn("benchmark/out/service-logs-b", next(s for s in STEPS if s.get("id") == "scan")["run"])
        upload = next(s for s in STEPS if str(s.get("uses", "")).startswith("actions/upload-artifact"))
        self.assertIn("benchmark/out/service-logs-b/", upload["with"]["path"])
        self.assertIn("benchmark/out/suites/", upload["with"]["path"])

    @unittest.skipIf(shutil.which("bash") is None, "bash is needed")
    def test_the_result_of_a_pair_needs_both_legs_and_an_identical_replay(self):
        result = STEPS[-1]["run"]
        good = {"MODE": "pair", "CODE": "0", "SCAN": "0", "COLLECTED": "0", "LEG_B": "0", "LEG_REPLAY": "0"}
        self.assertEqual(0, bash(result, **good).returncode)
        for name, value in (("CODE", "1"), ("CODE", "3"), ("CODE", ""), ("LEG_B", "1"), ("LEG_B", "3"), ("LEG_B", ""), ("LEG_REPLAY", "1"), ("LEG_REPLAY", "2"), ("LEG_REPLAY", "3"), ("LEG_REPLAY", ""), ("SCAN", "1"), ("COLLECTED", "1")):
            self.assertEqual(1, bash(result, **{**good, name: value}).returncode, (name, value))

    @unittest.skipIf(shutil.which("bash") is None, "bash is needed")
    def test_a_single_run_does_not_need_the_pair_outputs(self):
        result = STEPS[-1]["run"]
        single = {"MODE": "single", "CODE": "0", "SCAN": "0", "COLLECTED": "0"}
        self.assertEqual(0, bash(result, **single).returncode)
        self.assertEqual(1, bash(result, **{**single, "CODE": "1"}).returncode)

    def test_the_summary_names_both_run_ids_and_both_legs_files(self):
        summary = step("name", "Write the summary")
        self.assertIn("BASE_RUN_ID", summary["env"])
        self.assertIn("${BASE_RUN_ID}-a", summary["run"])
        self.assertIn("${BASE_RUN_ID}-b", summary["run"])
        self.assertIn('legs="${SUITE}-a ${SUITE}-b"', summary["run"])
        self.assertIn("${SUITE}-replay/replay.json", summary["run"])


if __name__ == "__main__":
    unittest.main()
