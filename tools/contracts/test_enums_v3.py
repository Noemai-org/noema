"""PCK-07, neutrality register D1 (ruling A1067; AGENT-15; REQ-STM-002): enums.v3 is enums.v2 with the four classification names renamed. Every other list, value and order is unchanged,
and enums.v2 is not edited (a test pins its bytes). The twelve names are typed here from the ruling, not read from the schemas. SYNTHETIC fixtures only (AGENT-25)."""
import hashlib
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from ruled_additions import before_a2315  # noqa: E402
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"

PINNED = {
    "enums.v1.json": "e386e519961c9239d36cf43148d1a5a3c1192be5990af9243a087691663df03f",
    "enums.v2.json": "8fbd535839e794a80a84eeae456b33ea7b46dd1f257dd9ce4e38f1fa1c0f9c8b",
}
# A1067: old name -> new name; the other eight are unchanged.
RENAMES = {
    "DEBIT_POSTED_CREDIT_UNCONFIRMED": "ORIGIN_APPLIED_COUNTERPART_UNCONFIRMED",
    "SETTLEMENT_PENDING": "FINALITY_PENDING",
    "REVERSAL_PENDING": "COMPENSATION_PENDING",
    "REVERSED_CONFIRMED": "COMPENSATION_CONFIRMED",
}
TWELVE = ["SUCCESS_CONFIRMED", "REJECTED_CONFIRMED", "ORIGIN_APPLIED_COUNTERPART_UNCONFIRMED", "FINALITY_PENDING", "COMPENSATION_PENDING", "COMPENSATION_CONFIRMED", "POSSIBLE_DUPLICATE",
          "PARTIAL", "EXECUTION_OUTCOME_UNKNOWN", "CONTRADICTORY_STATE", "EVENT_ORDER_UNCERTAIN", "INSUFFICIENT_EVIDENCE"]


def errs(value, definition):
    return list(validator_for("enums.v3", SCHEMAS, REGISTRY, definition).iter_errors(value))


class PreviousVersionsAreUntouched(unittest.TestCase):
    def test_bytes(self):  # AGENT-15
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256(before_a2315(name, (SCHEMA_DIR / name).read_bytes())).hexdigest(), digest)


class EnumsV3(unittest.TestCase):
    def setUp(self):
        self.v2 = SCHEMAS["enums.v2.json"]["$defs"]
        self.v3 = SCHEMAS["enums.v3.json"]["$defs"]

    def test_the_classification_is_the_twelve_in_the_order_of_v2(self):  # REQ-RES-001, A1067
        self.assertEqual(self.v3["TransactionClassification"]["enum"], TWELVE)
        self.assertEqual(self.v3["TransactionClassification"]["enum"], [RENAMES.get(v, v) for v in self.v2["TransactionClassification"]["enum"]])

    def test_every_other_definition_is_v2_byte_for_byte(self):  # A1067: the other lists, values and order are unchanged
        self.assertEqual(list(self.v3), list(self.v2))
        for name, definition in self.v2.items():
            if name != "TransactionClassification":
                with self.subTest(name):
                    self.assertEqual(self.v3[name], definition)

    def test_the_classification_text_names_no_industry_word(self):  # INV-14, A1050
        text = str(self.v3["TransactionClassification"]) + str(SCHEMAS["enums.v3.json"]["description"])
        for word in ("DEBIT", "CREDIT", "SETTLEMENT", "REVERSAL", "REVERSED", "LEDGER", "PAYMENT", "REFUND"):
            self.assertIsNone(re.search(word, text, re.IGNORECASE), word)

    def test_the_new_names_are_valid_and_the_old_ones_are_not(self):
        for old, new in RENAMES.items():
            with self.subTest(old):
                self.assertEqual(errs(new, "TransactionClassification"), [])
                self.assertNotEqual(errs(old, "TransactionClassification"), [])

    def test_a_receipt_state_is_not_a_classification(self):  # OD-P-10
        self.assertNotEqual(errs("OUTCOME_UNKNOWN", "TransactionClassification"), [])

    def test_each_renamed_name_has_accept_and_reject_fixtures(self):
        valid = {p.name for p in (FIXTURES / "valid" / "enums.v3").glob("*.json")}
        invalid = {p.name for p in (FIXTURES / "invalid" / "enums.v3").glob("*.json")}
        for old, new in RENAMES.items():
            with self.subTest(old):
                self.assertIn(f"TransactionClassification__accepts_{new.lower()}.json", valid)
                self.assertIn(f"TransactionClassification__rejects_{old.lower()}.json", invalid)


if __name__ == "__main__":
    unittest.main()
