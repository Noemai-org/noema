"""CI-01 (A976, A2404; REQ-UI-001, REQ-TST-004; INV-22): the `journeys` mode of the G1 stack workflow. These tests parse the workflow with the pinned YAML parser of the safeguards job
(tools/ci/requirements.lock), which the benchmark's requirements do not hold, so they live here and not in benchmark/runner/test_g1_workflow.py (a new dependency needs an approval, AGENT-14).
SYNTHETIC."""
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

import yaml

WORKFLOW = Path(__file__).resolve().parents[2] / ".github" / "workflows" / "bench-g1-stack.yml"


class JourneysMode(unittest.TestCase):
    """CI-01 (A976, A2404): the `journeys` mode of the G1 stack workflow: the J1-J8 cases of the journeys manifest and the browser checks, against the stack of a full run, with nothing scored and nothing claimed for G1.
    The workflow is not run here; this reads it and runs its own validation and result scripts in bash. SYNTHETIC. REQ-UI-001, REQ-TST-004; INV-22."""

    def setUp(self) -> None:
        self.text = WORKFLOW.read_text(encoding="utf-8")
        self.doc = yaml.safe_load(self.text)
        self.steps = self.doc["jobs"]["g1-stack"]["steps"]

    def step(self, key: str, value: str) -> dict:
        found = [s for s in self.steps if value in str(s.get(key, ""))]
        self.assertEqual(1, len(found), f"{key} {value!r}: {len(found)} steps")
        return found[0]

    def bash(self, script: str, **env: str) -> subprocess.CompletedProcess:
        with tempfile.TemporaryDirectory() as empty:
            return subprocess.run(["bash", "-c", script], cwd=empty, env={"PATH": os.environ.get("PATH", ""), **env}, capture_output=True, text=True, check=False)

    def test_journeys_is_a_mode_beside_full_and_stack_check_and_full_stays_the_default(self) -> None:
        mode = self.doc[True]["workflow_dispatch"]["inputs"]["mode"]
        self.assertEqual(["full", "stack-check", "journeys"], mode["options"])
        self.assertEqual("full", mode["default"])
        self.assertIn("NOT EVIDENCE for G1", mode["description"])

    @unittest.skipIf(shutil.which("bash") is None, "bash is needed")
    def test_the_input_check_takes_the_three_modes_and_nothing_else(self) -> None:
        script = self.step("name", "Validate the inputs")["run"]
        good = {"GIVEN_RUN_ID": "", "BENCH_MAX_BODY_BYTES": "1"}
        for mode in ("full", "stack-check", "journeys"):
            self.assertEqual(0, self.bash(script, MODE=mode, **good).returncode, mode)
        for mode in ("", "journey", "Journeys", "journeys ", "full|journeys", "all"):
            self.assertEqual(2, self.bash(script, MODE=mode, **good).returncode, repr(mode))

    def test_the_journeys_mode_keeps_the_composition_of_the_full_run_and_adds_no_second_stack(self) -> None:
        # main's stack already carries the overlay with the UI's proxy to the core (ui/browser-stack/compose.reconstruction.yml), the ledger target and the capability modes. A journeys run that replaced the
        # Compose command (a BENCH_COMPOSE argument) would drop the ledger binding and the operator overlay, and every write would end without a write.
        self.assertNotIn("BENCH_COMPOSE=", self.text)
        self.assertNotIn("compose.real-core.yml", self.text)
        self.assertEqual(1, len([s for s in self.steps if str(s.get("run", "")).strip() == "make bench-up"]))
        self.assertNotIn("if", [s for s in self.steps if str(s.get("run", "")).strip() == "make bench-up"][0])
        qualify = self.step("name", "Qualify the writes with the kit")
        self.assertNotIn("if", qualify)
        self.assertIn("ui/browser-stack/compose.reconstruction.yml", self.doc["jobs"]["g1-stack"]["env"]["BENCH_OVERLAY"])

    @unittest.skipIf(shutil.which("bash") is None, "bash is needed")
    def test_the_runner_is_given_exactly_the_manifests_cases_and_only_this_run_gets_the_webhook_bodies(self) -> None:
        run = next(s for s in self.steps if s.get("id") == "run")["run"]
        found = re.search(r"python3 -I -c '(import json[^']*)' benchmark/journeys/j1-j8\.v1\.json > benchmark/out/journeys-cases\.txt", run)
        assert found, "the case list is not taken from the manifest"
        manifest = Path(__file__).resolve().parents[2] / "benchmark" / "journeys" / "j1-j8.v1.json"
        out = subprocess.run([sys.executable, "-I", "-c", found.group(1), str(manifest)], capture_output=True, text=True, check=True).stdout.split()
        want = [case["case_id"] for journey in json.loads(manifest.read_text(encoding="utf-8"))["journeys"] for case in journey["cases"]]
        self.assertEqual(want, out)
        self.assertTrue(want)
        copy = "cp ui/journeys/webhook-payloads.synthetic.json benchmark/out/journey-webhooks.synthetic.json"
        option = "--webhook-payloads /bench-out/journey-webhooks.synthetic.json"
        self.assertEqual((1, 1), (self.text.count(copy), self.text.count(option)))
        block = run[run.index('if [ "$MODE" = journeys ]'):]
        self.assertLess(block.index(copy), block.index("--only-file /bench-out/journeys-cases.txt"))
        self.assertLess(block.index("--only-file /bench-out/journeys-cases.txt"), block.index(option))
        self.assertIn("--cost-dir /bench-out/cost --model-writer model-service", block)
        self.assertIn("$(bash tools/ci/ledger_stack.sh runner /bench-out/ledger.log)", block)
        self.assertTrue((Path(__file__).resolve().parents[2] / "ui" / "journeys" / "webhook-payloads.synthetic.json").is_file())

    def test_nothing_is_scored_in_a_journeys_run(self) -> None:
        run = next(s for s in self.steps if s.get("id") == "run")["run"]
        self.assertIn('if [ "$MODE" = full ] && [ "$code" -le 1 ]; then', run)  # the scorer
        self.assertIn('if [ "$MODE" = full ] && [ "$gen" -eq 0 ]', run)  # the G1 selection
        for ident in ("evidence", "restart", "recovery", "package", "access", "count", "legb", "legreplay"):
            self.assertIn("inputs.mode == 'full'", next(s for s in self.steps if s.get("id") == ident)["if"], ident)

    def test_the_browser_run_uses_the_journeys_config_after_fresh_tokens_and_keeps_its_output_off_the_artifact(self) -> None:
        step = next(s for s in self.steps if s.get("id") == "journeys")
        self.assertEqual("always() && inputs.mode == 'journeys'", step["if"])
        run = step["run"]
        self.assertLess(run.index("make bench-journey-tokens"), run.index("npx playwright test -c playwright.journeys.config.mjs"))
        self.assertLess(run.index("npm run build"), run.index("npx playwright test"))
        self.assertEqual("http://127.0.0.1:8082", step["env"]["NOEMA_UI_URL"])
        self.assertEqual("../benchmark/out/run", step["env"]["NOEMA_UI_E2E_RUN_DIR"])
        self.assertIn('raw="$RUNNER_TEMP/journeys-raw"', run)
        for command, kept in (("npm ci", "npm.log"), ("npm run build", "build.log"), ("npx playwright test -c playwright.journeys.config.mjs --reporter=json", "browser.log")):
            self.assertIn(f'{command} > "$raw/{kept}" 2>&1', run)
        self.assertIn('PLAYWRIGHT_JSON_OUTPUT_NAME="$raw/report.json"', run)
        self.assertIn('python3 -I ../benchmark/runner/journeys_summary.py "$raw/report.json" >> ../benchmark/out/joblog/journeys.log 2>&1', run)
        self.assertNotIn("benchmark/out/joblog/journeys.log\n          cat", run)
        self.assertTrue((Path(__file__).resolve().parents[2] / "ui" / "playwright.journeys.config.mjs").is_file())
        node = next(s for s in self.steps if str(s.get("uses", "")).startswith("actions/setup-node"))
        self.assertIn("inputs.mode == 'journeys'", node["if"])
        self.assertIn("inputs.playwright", node["if"])

    @unittest.skipIf(shutil.which("bash") is None, "bash is needed")
    def test_a_missing_summary_script_is_not_run_and_never_a_pass(self) -> None:
        run = next(s for s in self.steps if s.get("id") == "journeys")["run"]
        with tempfile.TemporaryDirectory() as empty:
            out = Path(empty) / "out"
            out.write_text("", encoding="utf-8")
            done = subprocess.run(["bash", "-c", run], cwd=empty, env={"PATH": os.environ.get("PATH", ""), "GITHUB_OUTPUT": str(out), "BENCH_MAX_BODY_BYTES": "1"}, capture_output=True, text=True, check=False)
            self.assertEqual("journeys=3\n", out.read_text(encoding="utf-8"), done.stdout + done.stderr)

    def test_the_record_access_file_is_scanned_only_in_a_full_run(self) -> None:
        self.assertIn('[ "$MODE" = journeys ] || [ "$MODE" = stack-check ] || set -- "$@" benchmark/out/record-accessed.txt', self.text)

    def result(self, **env: str) -> subprocess.CompletedProcess:
        step = self.step("name", "Result (")
        good = {"MODE": "journeys", "CODE": "0", "JOURNEYS": "0", "SCAN": "0", "COLLECTED": "0", "FILES_MATCH": "0", "WANT_PLAYWRIGHT": "false", "READINESS_REQUIRED": "false"}
        return self.bash(step["run"], **{**good, **env})

    @unittest.skipIf(shutil.which("bash") is None, "bash is needed")
    def test_a_journeys_run_passes_only_when_the_cases_ran_and_the_browser_passed_and_it_says_it_is_not_evidence(self) -> None:
        passed = self.result()
        self.assertEqual(0, passed.returncode, passed.stdout + passed.stderr)
        self.assertIn("not evidence for G1", passed.stdout)
        for name, value in (("CODE", "1"), ("CODE", "2"), ("CODE", "3"), ("CODE", ""), ("JOURNEYS", "1"), ("JOURNEYS", "3"), ("JOURNEYS", ""), ("SCAN", "1"), ("SCAN", ""), ("COLLECTED", "1"), ("COLLECTED", ""), ("FILES_MATCH", "1"), ("FILES_MATCH", "")):
            self.assertEqual(1, self.result(**{name: value}).returncode, f"{name}={value!r}")

    @unittest.skipIf(shutil.which("bash") is None, "bash is needed")
    def test_the_full_mode_result_still_asks_for_everything_it_asked_for(self) -> None:
        # a journeys run's green outputs do not make a full run pass: the recovery, replay, leg B, package and access outputs are still required
        self.assertEqual(1, self.result(MODE="full").returncode)

    def test_the_summary_does_not_call_a_journeys_run_complete_and_scored(self) -> None:
        summary = next(s for s in self.steps if s.get("name") == "Summary")["run"]
        self.assertIn('[ "$MODE" = journeys ] || case "$CODE" in', summary)
        self.assertIn("NOT EVIDENCE for G1: nothing was scored", summary)


if __name__ == "__main__":
    unittest.main()
