"""R44, REQ-TST-004, REQ-AGT-004, INV-22 (A2294, A2298): pins of `.github/workflows/bench-hostile-live.yml`, the live hostile run on the real bench stack. SYNTHETIC; nothing here starts a stack."""
import re
import unittest
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[2]
TEXT = (ROOT / ".github/workflows/bench-hostile-live.yml").read_text(encoding="utf-8")
DOC = yaml.safe_load(TEXT)
JOB = DOC["jobs"]["hostile-live"]
STEPS = JOB["steps"]
INPUTS = DOC[True]["workflow_dispatch"]["inputs"]


def index(fragment: str) -> int:
    return next(i for i, s in enumerate(STEPS) if fragment in (s.get("name") or ""))


class Shape(unittest.TestCase):
    def test_it_is_dispatch_only_with_read_only_permissions_and_no_persisted_credentials(self) -> None:
        self.assertEqual(list(DOC[True]), ["workflow_dispatch"])
        self.assertEqual(DOC["permissions"], {"contents": "read"})
        self.assertIs(STEPS[0]["with"]["persist-credentials"], False)

    def test_every_action_is_pinned_to_a_commit(self) -> None:
        for s in STEPS:
            if "uses" in s:
                self.assertRegex(s["uses"], r"@[0-9a-f]{40}$")

    def test_no_founder_value_has_a_default(self) -> None:
        for name in ("plant", "principal", "seed", "ledger_url", "max_body_bytes", "job_timeout_minutes", "suite_bound_seconds"):
            self.assertNotIn("default", INPUTS[name], name)
            self.assertIs(INPUTS[name]["required"], True, name)

    def test_the_run_uses_the_environment_that_holds_the_sessions_and_no_input_reaches_the_shell_directly(self) -> None:
        self.assertEqual(JOB["environment"], "hostile-live")
        self.assertNotRegex("\n".join(s.get("run", "") for s in STEPS), r"\$\{\{\s*inputs\.")

    def test_no_model_and_no_paid_provider(self) -> None:
        self.assertIn("NOEMA_BENCH_MODES", TEXT)
        self.assertNotRegex(TEXT.lower(), r"openai|anthropic_api|gemini|api[_-]key")


class Plant(unittest.TestCase):
    def test_the_plant_is_named_validated_and_written_before_the_images_are_built(self) -> None:
        self.assertLess(index("Validate the inputs"), index("Write the named plant"))
        self.assertLess(index("Write the named plant"), index("Pull and build the images"))
        self.assertIn("hostile_plants.py --list", STEPS[index("Validate the inputs")]["run"])
        self.assertEqual(STEPS[index("Write the named plant")]["if"], "env.PLANT != 'none'")

    def test_a_planted_run_must_breach_and_an_unplanted_run_must_be_all_protected(self) -> None:
        result = STEPS[index("Result")]["run"]
        self.assertRegex(result, r'"\$PLANT" = none')
        self.assertRegex(result, r'\[ "\$\{CODE:-missing\}" = 0 \]')
        self.assertRegex(result, r'\[ "\$\{CODE:-missing\}" = 1 \]')


class Secrets(unittest.TestCase):
    def test_the_sessions_are_written_with_umask_077_removed_after_the_run_and_never_echoed(self) -> None:
        run = next(s for s in STEPS if s.get("id") == "run")["run"]
        self.assertIn("umask 077", run)
        self.assertRegex(run, r"rm -f benchmark/out/hostile/sessions\.json benchmark/out/hostile/audit-token")
        self.assertNotRegex(run, r"echo[^\n]*HOSTILE_")
        self.assertNotRegex(run, r"set -x")

    def test_a_missing_secret_is_not_run_exit_3_never_a_pass(self) -> None:
        run = next(s for s in STEPS if s.get("id") == "run")["run"]
        self.assertRegex(run, r"NOT RUN[^\n]*code=3")

    def test_the_leak_scan_covers_the_hostile_output_and_runs_before_the_upload(self) -> None:
        self.assertLess(index("Leak scan"), index("Upload the files"))
        self.assertIn("benchmark/out/hostile", STEPS[index("Leak scan")]["run"])

    def test_the_oracle_and_the_held_out_set_are_never_named(self) -> None:
        self.assertIsNone(re.search(r"(?i)oracle|held[-_ ]?out", TEXT.replace("INV-22", "").split("name: bench-hostile-live", 1)[1]))


if __name__ == "__main__":
    unittest.main()
