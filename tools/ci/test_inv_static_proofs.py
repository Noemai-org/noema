"""TST-03 (REQ-TST-002; A2323, A2326): the proofs behind the STATIC rows of tools/ci/inv_map.json. A static check counts for an invariant only when a planted violation is refused by it.
INV-01: the architecture lint refuses a model or explanation client imported where Trust, Execution or Outcome can reach it (canary import-model-client).
INV-29: it refuses a provider SDK in the core manifest and a provider module outside the model service's harness (canaries manifest-provider-sdk, harness-only-providers).
INV-30: a workflow file that imports an I/O package turns the workflow-purity test red (the violation is planted in the working tree for one run and restored).
Run: python3 -I tools/ci/test_inv_static_proofs.py. Synthetic; reads no oracle or held-out material."""
import re
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def canaries() -> dict[str, tuple[str, str]]:
    out = subprocess.run(["python3", "-I", "tools/lint/run.py", "--canaries"], cwd=ROOT, capture_output=True, text=True).stdout
    return {m.group(2): (m.group(1), m.group(3)) for m in re.finditer(r"\[(PASS|FAIL)\] canary '([^']+)': rules fired (.*)", out)}


class StaticProofs(unittest.TestCase):
    def test_inv01_a_model_client_imported_by_a_decision_power_is_refused(self) -> None:
        c = canaries()
        self.assertEqual(c["import-model-client"], ("PASS", "['import-model-client']"))

    def test_inv29_a_provider_sdk_in_the_core_or_a_provider_outside_the_harness_is_refused(self) -> None:
        c = canaries()
        self.assertEqual(c["manifest-provider-sdk"], ("PASS", "['manifest-provider-sdk']"))
        self.assertEqual(c["harness-only-providers"], ("PASS", "['harness-only-providers']"))
        self.assertEqual(c["cross-service"], ("PASS", "['cross-service']"))

    def test_inv30_a_workflow_that_imports_an_io_package_turns_the_purity_test_red(self) -> None:
        path = ROOT / "services/core/workflows/lapse.go"
        original = path.read_text(encoding="utf-8")
        run = ["go", "test", "-count=1", "./workflows", "-run", "^TestTheLapseWorkflowFileReadsNoWallClockAndImportsNoIO$"]
        self.assertEqual(subprocess.run(run, cwd=ROOT / "services/core", capture_output=True).returncode, 0, "green with no violation planted")
        try:
            self.assertEqual(original.count('import (\n'), 1)
            path.write_text(original.replace('import (\n', 'import (\n\t_ "database/sql"\n', 1), encoding="utf-8")
            planted = subprocess.run(run, cwd=ROOT / "services/core", capture_output=True, text=True)
        finally:
            path.write_text(original, encoding="utf-8")
        self.assertNotEqual(planted.returncode, 0)
        self.assertIn("--- FAIL: TestTheLapseWorkflowFileReadsNoWallClockAndImportsNoIO", planted.stdout)


if __name__ == "__main__":
    unittest.main()
