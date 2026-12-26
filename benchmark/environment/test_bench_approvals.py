"""A2274 (US-18, TRU-07; AGENT-16, AGENT-25): the second person's approval life and leeway are SYNTHETIC, for the bench alone, and stand in one overlay that no deployable stack uses. SYNTHETIC."""
import json
import subprocess
import unittest
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[2]
OVERLAY = ROOT / "deploy" / "compose" / "bench-approvals.yml"
VALUES = {"NOEMA_APPROVAL_MAX_LIFETIME_MS": "300000", "NOEMA_APPROVAL_SKEW_MS": "60000"}


class TheApprovalSettings(unittest.TestCase):
    def test_the_overlay_gives_the_core_the_approved_values_and_the_bench_profile_and_nothing_else(self) -> None:
        text = OVERLAY.read_text(encoding="utf-8")
        doc = yaml.safe_load(text)
        self.assertEqual((list(doc), list(doc["services"]), list(doc["services"]["core"])), (["services"], ["core"], ["environment"]))
        env = doc["services"]["core"]["environment"]
        self.assertEqual({k: env[k] for k in VALUES}, VALUES)
        self.assertEqual(env["NOEMA_PROFILE"], "bench", "the core refuses the two values in any other profile")
        self.assertEqual(sorted(k for k in env if k not in VALUES), ["NOEMA_APPROVAL_EVIDENCE_PATH", "NOEMA_APPROVAL_ISSUER", "NOEMA_APPROVAL_KEY_FILE", "NOEMA_APPROVAL_KID", "NOEMA_PROFILE"])
        for word in ("SYNTHETIC", "A2274", "OD-P-339"):
            self.assertIn(word, text)

    def test_the_packs_document_is_the_one_its_manifest_pins(self) -> None:
        env = yaml.safe_load(OVERLAY.read_text(encoding="utf-8"))["services"]["core"]["environment"]
        pinned = json.loads((ROOT / "packs" / "fintech" / "manifest.v3.json").read_text(encoding="utf-8"))
        self.assertIn(env["NOEMA_APPROVAL_EVIDENCE_PATH"], json.dumps(pinned))

    def test_no_other_file_sets_them(self) -> None:
        listed = subprocess.run(["git", "-C", str(ROOT), "grep", "-lE", "NOEMA_APPROVAL_(MAX_LIFETIME|SKEW)_MS", "--", ".github", "deploy", "Makefile", "benchmark", "tools", "packs"], capture_output=True, text=True, check=False).stdout.split()
        self.assertEqual(sorted(set(listed) | {str(OVERLAY.relative_to(ROOT)), str(Path(__file__).relative_to(ROOT))}), sorted([str(OVERLAY.relative_to(ROOT)), str(Path(__file__).relative_to(ROOT))]))


if __name__ == "__main__":
    unittest.main()
