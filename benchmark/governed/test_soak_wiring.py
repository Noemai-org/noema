"""The soak's three wiring pieces, read from the files that wire them (REQ-TST-012, INV-31, INV-32, A957). Text checks only: they show what the files say, never that a stack runs. SYNTHETIC."""
import re
import unittest
from pathlib import Path

from benchmark.governed import pieces

ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = ROOT / ".github/workflows/bench-soak.yml"
OVERLAY = ROOT / "benchmark/governed/soak_overlay.yml"
MAKEFILE = ROOT / "Makefile"


def _read(path: Path) -> str:
    return path.read_text(encoding="utf-8") if path.is_file() else ""


def _target(name: str) -> str:
    m = re.search(rf"^{re.escape(name)}:.*?(?=^\S[^\n]*:|\Z)", _read(MAKEFILE), re.S | re.M)
    return m.group(0) if m else ""


class SoakEntry(unittest.TestCase):
    def test_workflow_is_dispatch_only(self) -> None:
        text = _read(WORKFLOW)
        self.assertIn("workflow_dispatch:", text)
        for trigger in ("schedule:", "push:", "pull_request:", "pull_request_target:", "workflow_run:"):
            self.assertNotIn(trigger, text)

    def test_workflow_runs_the_soak_with_a_truth_url_and_a_file_credential(self) -> None:
        text = _read(WORKFLOW)
        self.assertIn("make bench-soak", text)
        self.assertNotIn("secrets.", text)
        self.assertNotIn("--truth-credential ", text)

    def test_makefile_target_runs_the_soak_module_with_a_file_credential(self) -> None:
        body = _target("bench-soak")
        self.assertIn("python -m benchmark.governed.soak", body)
        self.assertIn("--truth-url", body)
        self.assertIn("--truth-credential-file", body)
        self.assertNotIn("--truth-credential ", body)

    def test_no_run_here_is_more_than_a_dry_run_below_3000(self) -> None:
        self.assertIn("DRY RUN", _read(WORKFLOW))

    def test_no_live_or_paid_provider(self) -> None:
        for path in (WORKFLOW, OVERLAY):
            text = _read(path)
            self.assertNotIn("bench-live", text)
            self.assertNotIn("OPENAI", text)
            self.assertNotIn("ANTHROPIC", text)


class TenantPackSet(unittest.TestCase):
    def test_tenant_is_created_and_bound_to_gwsyn_only(self) -> None:
        text = _read(OVERLAY)
        self.assertIn("ten_gwsynbench=gwsyn@1", text)
        self.assertIn("gwsyn@1=benchmark/gwsyn/manifest.v1.json", text)
        self.assertNotRegex(text, r"ten_gwsynbench=[^\s\"]*fin@1")
        self.assertNotRegex(text, r"ten_(alpha|beta|gamma)=[^\s\"]*gwsyn@1")

    def test_check_bindings_runs_before_the_stack_binds(self) -> None:
        body = _target("bench-soak")
        self.assertIn("soak_bindings", body)
        self.assertLess(body.index("soak_bindings"), body.index("bench-up"))


class ScriptedProvider(unittest.TestCase):
    def test_overlay_selects_no_model_harness_and_adds_no_provider(self) -> None:  # A362, A875, A1233: the harness choice is closed to everything that starts a run
        text = _read(OVERLAY)
        self.assertNotRegex(text, r"(?im)^\s*(?:-\s+)?[A-Za-z0-9_.-]*harness[A-Za-z0-9_.-]*\s*[:=]")
        self.assertNotIn("scripted-provider:", text)
        self.assertNotIn("scripted_provider", text)


class Probe(unittest.TestCase):
    def test_the_entry_and_the_tenant_pack_set_read_as_wired_and_no_scripted_provider_is_a_piece(self) -> None:
        wired = {p["name"]: p["wired"] for p in pieces.probe()}
        for name in ("soak entry", "tenant pack set"):
            self.assertTrue(wired[name], name)
        self.assertNotIn("scripted provider", wired)  # A2324: the soak has no model path; the harness choice stays closed (A362, A875, A1233)

    def test_the_qualification_record_is_still_not_in_the_tree(self) -> None:
        rec = {p["name"]: p for p in pieces.probe()}["qualification record"]
        self.assertFalse(rec["in_tree"])


if __name__ == "__main__":
    unittest.main()
