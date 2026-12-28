"""The evil-provider matrix workflow and its compose overlay (A817; BEN-03; REQ-TST-004, REQ-TST-006). By hand only, no secret, one job per provider mode, and the matrix is exactly the provider's own
modes less `all` that C2's configuration files and the compose overlay cover. Usage: python3 -I tools/ci/test_bench_evil_modes_workflow.py (needs PyYAML)"""
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import yamlload  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = ROOT / ".github" / "workflows" / "bench-evil-modes.yml"
OVERLAY = ROOT / "deploy" / "compose" / "bench-provider-mode.yml"
ADVERSARY = ROOT / "benchmark" / "evil_provider" / "adversary.py"


def provider_modes() -> list[str]:
    block = re.search(r"(?s)^MODES = \((.*?)\)\n", ADVERSARY.read_text(encoding="utf-8"), re.M)
    assert block
    return [m for m in re.findall(r'"([^"]+)"', block.group(1)) if m != "all"]


class Matrix(unittest.TestCase):
    def setUp(self) -> None:
        self.text = WORKFLOW.read_text(encoding="utf-8")
        self.doc = yamlload.load(self.text, WORKFLOW.name)
        self.job = self.doc["jobs"]["mode"]

    def test_by_hand_only_with_no_secret_and_a_read_only_token(self) -> None:
        on = self.doc.get("on", self.doc.get(True))
        self.assertEqual(set(on), {"workflow_dispatch"})
        self.assertEqual(self.doc["permissions"], {"contents": "read"})
        self.assertNotIn("secrets.", self.text)
        self.assertNotIn("environment:", self.text)

    def test_the_matrix_is_the_providers_modes_that_have_a_file_and_a_service(self) -> None:
        matrix = self.job["strategy"]["matrix"]["mode"]
        self.assertFalse(self.job["strategy"]["fail-fast"])
        self.assertEqual(len(matrix), len(set(matrix)))
        self.assertEqual(sorted(matrix), sorted(provider_modes()), "the matrix is exactly the provider's own modes (add the two decide modes when BO's provider has them)")
        files = {f.stem for f in (ROOT / "benchmark" / "provider_modes").glob("*.json")}
        services = set(re.findall(r"(?m)^  evil-provider-([a-z-]+):", OVERLAY.read_text(encoding="utf-8")))
        for mode in matrix:
            self.assertIn(mode.replace(":", "_"), files, mode)
            self.assertIn(mode.replace("_", "-").replace(":", "-"), services, mode)

    def test_the_mode_reaches_make_only_through_the_environment(self) -> None:
        run = next(step["run"] for step in self.job["steps"] if step.get("id") == "bench")
        self.assertIn('make bench-up BENCH_PROVIDER_MODE="$MODE"', run)
        for step in self.job["steps"]:
            self.assertNotIn("${{ matrix", str(step.get("run", "")))
            self.assertNotIn("${{ inputs", str(step.get("run", "")))

    # Codex P2 on noema#1151: on a fresh runner the suite needs the whole stack, a session issuer and fixture access, so it runs in the runner container with the G1 stack's arguments.
    def test_the_suite_runs_in_the_runner_container_with_sessions_and_fixture_access(self) -> None:
        run = next(step["run"] for step in self.job["steps"] if step.get("id") == "bench")
        g1 = (ROOT / ".github" / "workflows" / "bench-g1-stack.yml").read_text(encoding="utf-8")
        self.assertIn("exec -T bench-runner python -m benchmark.suites run", run)
        for flag in ("--api-url http://core:8080", "--bench-url http://mock-case:8091", "--bench-credential-file /creds/mock-case/token", "--standin-url http://standin:8094",
                     "--standin-credential-file /creds/standin/token", "--proxy-url http://hostility-proxy:8081", "--proxy-credential-file /creds/proxy/bench_token", "--mock-case-log /bench-out/mock-case.log",
                     "--model-writer model-service", "--cost-dir /bench-out/cost"):
            self.assertIn(flag, run, flag)
            self.assertIn(flag, g1, flag + " is not what the G1 stack passes")
        self.assertIn('--provider-mode "$MODE"', run)
        # the session flags come from the file `make bench-up` writes (A517), its host paths mapped to the runner's mount
        self.assertIn("benchmark/out/idp/runner-args", run)
        self.assertIn("$idp_args", run)
        self.assertIn("BENCH_MAX_BODY_BYTES", run)
        on = self.doc.get("on", self.doc.get(True))
        self.assertIn("max_body_bytes", on["workflow_dispatch"]["inputs"])
        self.assertNotIn("default", on["workflow_dispatch"]["inputs"]["max_body_bytes"], "the body limit is not an approved number")
        self.assertTrue(any("setup-go" in str(step.get("uses", "")) for step in self.job["steps"]))

    def test_the_full_stack_takes_the_mode_overlay(self) -> None:
        make = (ROOT / "Makefile").read_text(encoding="utf-8")
        compose = next(line for line in make.splitlines() if line.startswith("BENCH_COMPOSE ="))
        env = next(line for line in make.splitlines() if line.startswith("BENCH_ENV ="))
        self.assertIn("$(BENCH_MODE_COMPOSE)", compose)
        self.assertIn("$(BENCH_MODE_PROFILE)", compose)
        self.assertIn("BENCH_MODE_FILE=$(BENCH_MODE_FILE)", env)

    def test_a_suite_that_did_not_run_is_not_a_pass(self) -> None:
        result = next(step for step in self.job["steps"] if str(step.get("name", "")).startswith("Result"))
        self.assertIn("3)", result["run"])
        self.assertIn("exit 1", result["run"])
        self.assertTrue(all(step["with"] == {"persist-credentials": False} for step in self.job["steps"] if "checkout" in str(step.get("uses", ""))))


class Makefile(unittest.TestCase):
    def test_the_makefile_names_the_service_profile_and_file_of_every_mode_as_the_overlay_and_the_files_do(self) -> None:
        import subprocess

        services = set(re.findall(r"(?m)^  evil-provider-([a-z-]+):", OVERLAY.read_text(encoding="utf-8")))
        for mode in provider_modes() + ["decide_confident_wrong:intent", "decide_confident_wrong:binding"]:
            out = subprocess.run(["make", "-s", "--eval=showmode: ; @echo \"$(BENCH_MODE_SLUG) $(BENCH_MODE_FILE) $(BENCH_MODE_PROFILE)\"", "showmode", f"BENCH_PROVIDER_MODE={mode}"], cwd=ROOT, capture_output=True, text=True, check=True).stdout.split()
            slug, file, profile = out[0], out[1], out[3]
            self.assertIn(slug, services, mode)
            self.assertTrue((ROOT / "benchmark" / "provider_modes" / file).is_file(), file)
            self.assertEqual(profile, "evil-" + slug)
        none = subprocess.run(["make", "-s", "--eval=showmode: ; @echo \"[$(BENCH_MODE_FILE)][$(BENCH_MODE_COMPOSE)][$(BENCH_MODE_PROFILE)]\"", "showmode"], cwd=ROOT, capture_output=True, text=True, check=True).stdout.strip()
        self.assertEqual(none, "[][][]", "without BENCH_PROVIDER_MODE nothing is added")


if __name__ == "__main__":
    unittest.main()
