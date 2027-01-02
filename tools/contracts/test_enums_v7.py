"""TRU-14 (A2381, A2410; AGENT-15; REQ-TRU-010, REQ-TRU-001): enums.v7, with the core reason codes CAPABILITY_NOT_ENABLED and SECURITY_SIGNAL.

What is proved here, against the schemas and never against code:
- enums.v7 is enums.v6 with two words added at the end of CoreReasonCode and nothing else; enums.v1 to v6 are not edited (the ruling is not an edit in place, AGENT-15);
- the older list refuses both words, and v7 accepts both and still refuses a word outside its list;
- INVENTORY.md has the migration note.
No decision-record reads enums.v7 yet: a consumer adopts it by its own new version. SYNTHETIC values only (AGENT-25)."""
import hashlib
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
CONTRACTS = ROOT / "contracts"
NEW = ["CAPABILITY_NOT_ENABLED", "SECURITY_SIGNAL"]
PINNED = {"enums.v6.json": "e334390a94924e6fdac83aa5eb3cf922c070ac7b7f247e3d95fd6cd71f569f40"}


def errs(name, value):
    return list(validator_for(name, SCHEMAS, REGISTRY, "CoreReasonCode").iter_errors(value))


class EnumsV7(unittest.TestCase):
    def setUp(self):
        self.assertIn("enums.v7.json", SCHEMAS, "there is no enums.v7")
        self.v6, self.v7 = SCHEMAS["enums.v6.json"]["$defs"], SCHEMAS["enums.v7.json"]["$defs"]

    def test_the_older_versions_are_not_edited(self):  # AGENT-15
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((CONTRACTS / "schemas" / name).read_bytes()).hexdigest(), digest)

    def test_it_is_v6_and_two_reason_codes(self):
        self.assertEqual(list(self.v7), list(self.v6))
        for name, definition in self.v6.items():
            with self.subTest(name):
                if name != "CoreReasonCode":
                    self.assertEqual(self.v7[name], definition)
        self.assertEqual(self.v7["CoreReasonCode"]["enum"], self.v6["CoreReasonCode"]["enum"] + NEW)
        self.assertEqual(self.v7["CoreReasonCode"]["type"], "string")

    def test_v7_accepts_both_words_and_v6_refuses_them(self):
        for word in NEW:
            with self.subTest(word):
                self.assertEqual(errs("enums.v7", word), [])
                self.assertNotEqual(errs("enums.v6", word), [])

    def test_v7_still_refuses_a_word_outside_its_list(self):
        for word in ("", "HOLD", "capability_not_enabled", "SECURITY_SIGNAL ", None, 3):
            with self.subTest(repr(word)):
                self.assertNotEqual(errs("enums.v7", word), [])

    def test_inventory_has_the_migration_note(self):
        text = (CONTRACTS / "INVENTORY.md").read_text(encoding="utf-8")
        self.assertIn("enums.v7.json", text)
        self.assertIn("Migration note (AGENT-15), the reasons of a capability not enabled and of a security signal", text)


if __name__ == "__main__":
    unittest.main()
