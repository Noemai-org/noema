"""TRU-14 (R28 of 2 Jan 2027; R29, R30, R35; AGENT-15; REQ-TRU-010, REQ-STM-001): enums.v8, with the core reason codes NO_AUTHORITY_ROUTE, OPERATOR_STOP, HOLD_CEILING_FULL and HOLD_EVENT_CAP_FULL.

What is proved here, against the schemas and never against code:
- enums.v8 is enums.v7 with four words added at the end of CoreReasonCode and nothing else; enums.v1 to v7 are not edited (AGENT-15);
- v7 refuses the four words, v8 accepts them and still refuses a word outside its list, the lower-case words they replace included;
- INVENTORY.md has the migration note.
No decision-record reads enums.v8 yet: a consumer adopts it by its own new version. SYNTHETIC values only (AGENT-25)."""
import hashlib
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
CONTRACTS = ROOT / "contracts"
NEW = ["NO_AUTHORITY_ROUTE", "OPERATOR_STOP", "HOLD_CEILING_FULL", "HOLD_EVENT_CAP_FULL"]
PINNED = {"enums.v7.json": "cd5d78abd58d6cf86228b6c0ee2b31e8b45a0d117451d3138270578b5f9488a0"}


def errs(name, value):
    return list(validator_for(name, SCHEMAS, REGISTRY, "CoreReasonCode").iter_errors(value))


class EnumsV8(unittest.TestCase):
    def setUp(self):
        self.assertIn("enums.v8.json", SCHEMAS, "there is no enums.v8")
        self.v7, self.v8 = SCHEMAS["enums.v7.json"]["$defs"], SCHEMAS["enums.v8.json"]["$defs"]

    def test_the_older_versions_are_not_edited(self):  # AGENT-15
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((CONTRACTS / "schemas" / name).read_bytes()).hexdigest(), digest)

    def test_it_is_v7_and_four_reason_codes(self):
        self.assertEqual(list(self.v8), list(self.v7))
        for name, definition in self.v7.items():
            with self.subTest(name):
                if name != "CoreReasonCode":
                    self.assertEqual(self.v8[name], definition)
        self.assertEqual(self.v8["CoreReasonCode"]["enum"], self.v7["CoreReasonCode"]["enum"] + NEW)
        self.assertEqual(self.v8["CoreReasonCode"]["type"], "string")

    def test_v8_accepts_the_words_and_v7_refuses_them(self):
        for word in NEW:
            with self.subTest(word):
                self.assertEqual(errs("enums.v8", word), [])
                self.assertNotEqual(errs("enums.v7", word), [])

    def test_v8_still_refuses_a_word_outside_its_list(self):
        for word in ("", "HOLD", "hold_ceiling_full", "hold_event_cap_full", "operator_stop", "NO_AUTHORITY_ROUTE ", None, 3):
            with self.subTest(repr(word)):
                self.assertNotEqual(errs("enums.v8", word), [])

    def test_inventory_has_the_migration_note(self):
        text = (CONTRACTS / "INVENTORY.md").read_text(encoding="utf-8")
        self.assertIn("enums.v8.json", text)
        self.assertIn("Migration note (AGENT-15), the reasons of a missing authority route, an operator stop and a full hold", text)


if __name__ == "__main__":
    unittest.main()
