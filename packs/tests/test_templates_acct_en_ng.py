"""GW1 (A1539; REQ-EXP-002, INV-13, AGENT-17; PERD 31.2; SYNTHETIC): the acct pack's en-NG fallback templates and forbidden-claim list, as pack data.

Run: python -m unittest discover -s packs/tests

Every classification the acct reconciliation rules yield has an en-NG template for the acct outcome; a template is static text that states no figure, time, name or reference (the acct outcome holds
no slot); an uncertain classification says so and claims nothing done; no forbidden claim appears; and the manifest pins both files as `explanation_templates`.
"""
import hashlib
import json
import re
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
sys.path.insert(0, str(ROOT / "tools" / "packcheck"))
import checks  # noqa: E402

PACK = json.loads((ROOT / "packs" / "acct_v1.json").read_text())
FOLDER = ROOT / "packs" / "acct" / "templates"
FILE = FOLDER / "en-NG.json"
FORBIDDEN_FILE = FOLDER / "en-NG.forbidden.json"
MANIFEST = json.loads((ROOT / "packs" / "acct" / "manifest.v3.json").read_text())
OUTCOME = "acct.outcome.contact_channel.updated"
UNCERTAIN = {"CONTRADICTORY_STATE", "INSUFFICIENT_EVIDENCE"}


def texts() -> dict[str, str]:
    return json.loads(FILE.read_text())


class AcctEnNgTemplates(unittest.TestCase):
    def test_every_classification_of_the_acct_rules_has_a_template_and_no_other_key_exists(self) -> None:
        want = set(checks.required_template_keys(PACK, ROOT / "packs"))
        self.assertEqual({f"{OUTCOME}/{c}" for c in ("CONTRADICTORY_STATE", "INSUFFICIENT_EVIDENCE", "REJECTED_CONFIRMED", "SUCCESS_CONFIRMED")}, want)
        verdicts = {f"{OUTCOME}/{v}" for v in ("ACHIEVED", "NOT_ACHIEVED")}  # A1649: the explanation after a write follows the Outcome verdict
        self.assertEqual(want | verdicts, set(texts()))

    def test_packcheck_with_templates_required_finds_no_problem_in_the_real_pack(self) -> None:
        self.assertEqual([], checks.check_templates(PACK, ROOT / "packs"))

    def test_the_manifest_pins_both_files_by_their_bytes(self) -> None:
        pinned = {f["path"]: f["sha256"] for f in MANIFEST["files"] if f["kind"] == "explanation_templates"}
        self.assertEqual({"acct/templates/en-NG.json", "acct/templates/en-NG.forbidden.json"}, set(pinned))
        for rel, digest in pinned.items():
            self.assertEqual(digest, hashlib.sha256((ROOT / "packs" / rel).read_bytes()).hexdigest(), rel)

    def test_a_template_states_no_figure_time_name_or_slot(self) -> None:
        for key, text in texts().items():
            self.assertNotRegex(text, r"\d", f"{key}: a digit in a fixed template invents a figure or time")
            if key.split("/")[1] in ("ACHIEVED", "NOT_ACHIEVED"):
                self.assertEqual(["{fact:profile.identifier}"], re.findall(r"\{[^}]*\}", text), f"{key}: a verdict template holds the one subject slot (A1649)")
                continue
            self.assertNotRegex(text, r"[{}]", f"{key}: a classification template of the acct outcome holds no fact slot")

    def test_no_forbidden_claim_appears_in_any_template(self) -> None:
        forbidden = json.loads(FORBIDDEN_FILE.read_text())
        self.assertTrue(forbidden and len(forbidden) == len(set(forbidden)))
        for key, text in texts().items():
            for pattern in forbidden:
                self.assertIsNone(re.search(pattern, text, re.IGNORECASE), f"{key}: matches the forbidden claim {pattern}")

    def test_an_uncertain_classification_says_it_is_uncertain_and_claims_no_change(self) -> None:
        for key, text in texts().items():
            if key.split("/")[1] in UNCERTAIN:
                lowered = text.lower()
                self.assertTrue(any(m in lowered for m in ("cannot confirm", "not confirmed", "could not confirm")), key)
                self.assertNotRegex(lowered, r"\b(updated|changed|succeeded|successful|completed)\b", f"{key}: an uncertain state must not claim the change")

    def test_a_confirmed_classification_names_the_confirmed_state(self) -> None:
        got = texts()
        self.assertIn("confirmed", got[f"{OUTCOME}/SUCCESS_CONFIRMED"].lower())
        self.assertIn("confirmed", got[f"{OUTCOME}/REJECTED_CONFIRMED"].lower())
        self.assertRegex(got[f"{OUTCOME}/REJECTED_CONFIRMED"].lower(), r"\bnot (been )?(made|changed|updated)\b")
        self.assertIn("confirmed", got[f"{OUTCOME}/ACHIEVED"].lower())
        self.assertNotIn("updated", got[f"{OUTCOME}/ACHIEVED"].lower())  # the cases forbid "has been updated" after a write
        self.assertIn("could not confirm", got[f"{OUTCOME}/NOT_ACHIEVED"].lower())

    def test_text_is_plain_english_for_a_customer_and_carries_no_internal_code(self) -> None:
        for key, text in texts().items():
            self.assertNotRegex(text, r"[A-Z]{2,}_[A-Z_]+", f"{key}: an internal code in customer text")
            self.assertNotIn("acct.", text)
            self.assertEqual(text, text.strip())
            self.assertLessEqual(len(text), 400)


if __name__ == "__main__":
    unittest.main()
