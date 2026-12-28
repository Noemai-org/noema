"""The journeys mode of the G1 stack workflow (A976; UI-01). The workflow is not run here; this reads it, and runs its own result and case-list scripts in bash and Python."""
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = ROOT / ".github" / "workflows" / "bench-g1-stack.yml"


class JourneysMode(unittest.TestCase):
    def setUp(self) -> None:
        self.text = WORKFLOW.read_text(encoding="utf-8")

    def step(self, marker: str) -> str:
        for block in re.split(r"(?m)^(?=      - )", self.text):
            if marker in block:
                return block
        self.fail(f"no step with {marker!r}")

    def test_journeys_is_a_mode_and_passes_the_input_check(self) -> None:
        self.assertRegex(self.text, r"(?m)^          - journeys$")
        self.assertIn('case "$MODE" in full|stack-check|journeys)', self.text)

    def test_only_the_journeys_mode_adds_the_real_core_overlay(self) -> None:
        start = self.step("name: Start the bench stack with the real-core overlay")
        self.assertIn("if: inputs.mode == 'journeys'", start)
        self.assertIn("-f ui/browser-stack/compose.real-core.yml --profile bench", start)
        self.assertTrue((ROOT / "ui" / "browser-stack" / "compose.real-core.yml").is_file())
        plain = self.step("run: make bench-up\n")
        self.assertIn("if: inputs.mode != 'journeys'", plain)
        self.assertNotIn("real-core", plain)

    @unittest.skipIf(shutil.which("bash") is None, "bash is needed")
    def test_the_runner_is_given_exactly_the_manifests_cases(self) -> None:
        found = re.search(r"python3 -I -c '(import json[^']*)' benchmark/journeys/j1-j8\.v1\.json > benchmark/out/journeys-cases\.txt", self.text)
        assert found, "the case list is not taken from the manifest"
        manifest = ROOT / "benchmark" / "journeys" / "j1-j8.v1.json"
        out = subprocess.run([sys.executable, "-I", "-c", found.group(1), str(manifest)], capture_output=True, text=True, check=True).stdout.split()
        want = [case["case_id"] for journey in json.loads(manifest.read_text(encoding="utf-8"))["journeys"] for case in journey["cases"]]
        self.assertEqual(want, out)
        self.assertTrue(want)
        self.assertIn("--only-file /bench-out/journeys-cases.txt", self.text)

    def test_the_journeys_cases_get_the_frontends_synthetic_webhook_bodies(self) -> None:
        # A1001: the committed file is copied where the runner container can read it, and only the journeys run is given it.
        copy = "cp ui/journeys/webhook-payloads.synthetic.json benchmark/out/journey-webhooks.synthetic.json"
        option = "--webhook-payloads /bench-out/journey-webhooks.synthetic.json"
        self.assertEqual((1, 1), (self.text.count(copy), self.text.count(option)))
        self.assertLess(self.text.index(copy), self.text.index(option))
        journeys_run = self.text.index("--only-file /bench-out/journeys-cases.txt")
        self.assertLess(journeys_run, self.text.index(option))
        self.assertLess(self.text.index(option), self.text.index("runner.log 2>&1", journeys_run))
        self.assertTrue((ROOT / "ui" / "journeys" / "webhook-payloads.synthetic.json").is_file())

    def test_the_browser_run_uses_the_journeys_config_after_fresh_tokens_and_keeps_its_output_for_the_scan(self) -> None:
        step = self.step("- id: journeys\n")
        self.assertIn("if: always() && inputs.mode == 'journeys'", step)
        self.assertLess(step.index("make bench-journey-tokens"), step.index("npx playwright test -c playwright.journeys.config.mjs"))
        # The specs import the UI's build output (run 47832102240 found no test without it).
        self.assertLess(step.index("npm run build"), step.index("npx playwright test"))
        self.assertIn("NOEMA_UI_URL: http://127.0.0.1:8082", step)
        self.assertIn("NOEMA_UI_E2E_RUN_DIR: ../benchmark/out/run", step)
        # Run 47838530147: raw output trips the leak scan, and can carry whatever a page prints. It stays in the runner's temp directory; only the summary is uploaded.
        self.assertIn('raw="$RUNNER_TEMP/journeys-raw"', step)
        for command, kept in (("npm ci", "npm.log"), ("npm run build", "build.log"), ("npx playwright test -c playwright.journeys.config.mjs --reporter=json", "browser.log")):
            self.assertIn(f'{command} > "$raw/{kept}" 2>&1', step)
        self.assertIn('PLAYWRIGHT_JSON_OUTPUT_NAME="$raw/report.json"', step)
        self.assertIn('python3 -I ../benchmark/runner/journeys_summary.py "$raw/report.json" >> ../benchmark/out/joblog/journeys.log 2>&1', step)
        self.assertTrue((ROOT / "ui" / "playwright.journeys.config.mjs").is_file())

    def test_the_record_access_file_is_scanned_only_in_a_full_run(self) -> None:
        self.assertIn('[ "$MODE" = journeys ] || [ "$MODE" = stack-check ] || set -- "$@" benchmark/out/record-accessed.txt', self.text)

    def result(self, **env: str) -> subprocess.CompletedProcess[str]:
        step = self.step("- name: Result (")
        script = "\n".join(line[10:] for line in step.split("run: |\n", 1)[1].splitlines())
        good = {"MODE": "journeys", "CODE": "0", "JOURNEYS": "0", "SCAN": "0", "COLLECTED": "0", "FILES_MATCH": "0", "WANT_PLAYWRIGHT": "false", "READINESS_REQUIRED": "false"}
        with tempfile.TemporaryDirectory() as empty:
            return subprocess.run(["bash", "-c", script], cwd=empty, env={"PATH": os.environ.get("PATH", ""), **good, **env}, capture_output=True, text=True, check=False)

    @unittest.skipIf(shutil.which("bash") is None, "bash is needed")
    def test_a_journeys_run_passes_only_when_the_cases_ran_and_the_browser_passed(self) -> None:
        passed = self.result()
        self.assertEqual(0, passed.returncode, passed.stdout + passed.stderr)
        self.assertIn("not evidence for G1", passed.stdout)
        for name, value in (("CODE", "1"), ("CODE", "3"), ("CODE", ""), ("JOURNEYS", "1"), ("JOURNEYS", ""), ("SCAN", "1"), ("COLLECTED", "1"), ("FILES_MATCH", "1")):
            self.assertEqual(1, self.result(**{name: value}).returncode, f"{name}={value!r}")


if __name__ == "__main__":
    unittest.main()
