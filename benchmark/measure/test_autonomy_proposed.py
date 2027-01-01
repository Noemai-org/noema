"""BEN-41 (REQ-TST-013; AGENT-02, AGENT-16, AGENT-27): `autonomy_settings` stays PROPOSED.

BO1 approved the names of the autonomy sweep as a benchmark-side label on 28 Dec 2026 and set one condition: the status stays PROPOSED until the operator mode-setting route (TRU-21, PLAT-FR-18) exists and its
real field names are known (SoT 39 says the mode is `read_enabled` plus `write_mode`); if they differ, the key changes to match. An approval of the label is not the end of PROPOSED, so nothing in the module, its
messages, its CLI help or its README may say or imply that the key is approved, confirmed or applied. SYNTHETIC."""
import unittest
from pathlib import Path

from benchmark.measure import autonomy as au
from benchmark.measure.test_autonomy import CAPS, REGISTRY, plan

HERE = Path(__file__).resolve().parent
CONDITION = "operator mode-setting route"


class StaysProposed(unittest.TestCase):
    def test_the_status_is_proposed_and_every_other_word_is_refused(self) -> None:
        self.assertEqual("PROPOSED", au.STATUS)
        self.assertEqual("PROPOSED", au.run_config(au.ladder(CAPS, run_prefix="run", source="FIXTURE")["points"][0])[au.CONFIG_KEY]["status"])
        for word in ("APPROVED", "APPLIED", "CONFIRMED", "ADOPTED", "ACTIVE", "proposed", "", None):
            p = plan()
            p["status"] = word
            with self.assertRaises(au.AutonomyError, msg=repr(word)):
                au.validate_plan(p, registry=REGISTRY)

    def test_the_refusal_names_the_real_condition_not_a_confirmation_that_has_happened(self) -> None:
        p = plan()
        p["status"] = "APPROVED"
        with self.assertRaises(au.AutonomyError) as caught:
            au.validate_plan(p, registry=REGISTRY)
        message = str(caught.exception)
        self.assertIn("PROPOSED", message)
        self.assertIn(CONDITION, message)
        self.assertIn("TRU-21", message)
        self.assertNotIn("until the Benchmark Owner confirms", message)

    def test_the_module_says_why_it_is_proposed_and_does_not_say_approved_or_applied(self) -> None:
        text = (HERE / "autonomy.py").read_text(encoding="utf-8")
        self.assertIn(CONDITION, text.split('"""')[1])
        for line in text.splitlines():
            if "autonomy_settings" in line or "PROPOSED" in line:
                self.assertNotRegex(line.lower(), r"\b(is|are|was|were|been|now) (approved|confirmed|applied|adopted)\b", line)

    def test_the_readme_and_the_cli_help_say_the_same(self) -> None:
        readme = (HERE / "README.md").read_text(encoding="utf-8")
        row = next(line for line in readme.splitlines() if line.startswith("| `autonomy.py`"))
        self.assertIn("PROPOSED", row)
        note = next(line for line in readme.splitlines() if "autonomy_settings" in line and "PROPOSED until" in line)
        self.assertIn(CONDITION, note)
        self.assertNotIn("until the Benchmark Owner confirm", note)
        cli = (HERE / "__main__.py").read_text(encoding="utf-8")
        help_line = next(line for line in cli.splitlines() if line.lstrip().startswith("autonomy-plan"))
        self.assertIn("PROPOSED", help_line)
        self.assertIn(CONDITION, help_line)


if __name__ == "__main__":
    unittest.main()
