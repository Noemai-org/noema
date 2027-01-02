"""ING-01: SR's first read of noema#1860 (25 Dec 2026), conditions 2, 3 and 5. Written before the contract change and seen failing.
SYNTHETIC values only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
FIXTURES = ROOT / "contracts" / "fixtures" / "valid"
HEX128 = "ab" * 64


def errors(schema: str, doc, definition: str | None = None) -> list:
    return list(validator_for(f"{schema}.v1", SCHEMAS, REGISTRY, definition).iter_errors(doc))


class Text(unittest.TestCase):
    """design §8.1, A2063, A2218 point 3: text in any script, refused when it holds a character that breaks a line or hides how it reads."""

    def test_a_line_or_paragraph_separator_is_refused(self):
        for ch in ("\u2028", "\u2029"):
            self.assertNotEqual(errors("agent-access-common", f"SYNTHETIC{ch}text", "Text"), [], repr(ch))

    def test_a_trailing_newline_is_refused_by_the_repositorys_validator(self):
        # Python's `$` also matches before a final newline; validate.py anchors every pattern to the whole string (A138), as ECMA 262 and Go do.
        self.assertNotEqual(errors("agent-access-common", "SYNTHETIC text\n", "Text"), [])

    def test_text_in_other_scripts_stays_valid(self):
        for text in ("SYNTHETIC نص", "SYNTHETIC טקסט", "SYNTHETIC पाठ", "SYNTHETIC 文本", "SYNTHETIC ข้อความ", "SYNTHETIC می\u200cخواهم"):
            self.assertEqual(errors("agent-access-common", text, "Text"), [], text)

    def test_the_description_names_what_is_left_to_the_compiler(self):
        description = SCHEMAS["agent-access-common.v1.json"]["$defs"]["Text"]["description"]
        for name in ("U+200B", "U+200E", "U+200F", "U+061C"):
            self.assertIn(name, description)


class ReceiptSignature(unittest.TestCase):
    """DEC-2026-11-01 D4: sig.value is the 64-byte Ed25519 signature as 128 lower-case hex characters."""

    def test_every_power_signature_value_is_128_lower_case_hex(self):
        defs = SCHEMAS["agent-receipt.v1.json"]["$defs"]
        for name in ("TrustSig", "ExecutionSig", "OutcomeSig"):
            self.assertEqual(defs[name]["properties"]["value"].get("pattern"), "^[0-9a-f]{128}$", name)

    def test_other_spellings_are_refused(self):
        key = {"TrustSig": "core-trust.ed25519.1", "ExecutionSig": "core-execution.ed25519.1", "OutcomeSig": "core-outcome.ed25519.1"}
        for name, key_id in key.items():
            self.assertEqual(errors("agent-receipt", {"key_id": key_id, "value": HEX128}, name), [], name)
            for value in ("U1lOVEhFVElD", HEX128.upper(), HEX128[:-2], HEX128 + "ab", "zz" * 64):
                self.assertNotEqual(errors("agent-receipt", {"key_id": key_id, "value": value}, name), [], (name, value))


class Nonce(unittest.TestCase):
    """A2248: the request signature's nonce is 22 to 128 base64url characters. The lower end guarantees at least 128 bits of randomness; the upper end
    only stops oversized input. A format rule, like RFC 9421's own, not a safety threshold."""

    def doc(self, nonce: str) -> dict:
        d = json.loads((FIXTURES / "agent-request-signature" / "without_pass.json").read_text())
        d["nonce"] = nonce
        return d

    def test_the_pattern_is_the_ruled_format(self):
        nonce = SCHEMAS["agent-request-signature.v1.json"]["properties"]["nonce"]
        self.assertEqual(nonce.get("pattern"), "^[A-Za-z0-9_-]{22,128}$")
        self.assertIn("A2248", nonce.get("description", ""))

    def test_the_bounds_and_the_alphabet(self):
        for ok in ("A" * 22, "SYNTHETIC_nonce-0123456", "z" * 128):
            self.assertEqual(errors("agent-request-signature", self.doc(ok)), [], ok)
        for bad in ("A" * 21, "z" * 129, "SYNTHETICnonce01", "SYNTHETIC+nonce/0123456", "SYNTHETIC.nonce~0123456", "SYNTHETICnonce012345==", ""):
            self.assertNotEqual(errors("agent-request-signature", self.doc(bad)), [], bad)

    def test_each_character_outside_the_alphabet_is_refused_on_its_own(self):
        """SR on noema#1860 (27 Dec): an alphabet mutant that adds only `+` was caught by the exact-pattern test alone, because the mixed bad value above also holds `/`.
        One bad value per character, so a widened class (`+`, `/`, `=`, `.`, `~`, a space, a newline or a Unicode letter) fails on its own."""
        for ch in ("+", "/", "=", ".", "~", " ", "\n", "\u00e9", "\u2028", "!", "@", "%"):
            bad = "A" * 11 + ch + "A" * 11
            self.assertNotEqual(errors("agent-request-signature", self.doc(bad)), [], repr(ch))


if __name__ == "__main__":
    unittest.main()
