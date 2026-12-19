"""DEBT-72 slice A (ruling A1099, A1487, A1544; AGENT-15; INV-14; INV-21): context-snapshot.v2 is context-snapshot.v1 with three kinds of change and nothing else: the major version of
schema_version, the references to common.v2 instead of common.v1 (a new schema may not reference a legacy version, A1383), and the classification pointing at enums.v3 (the four names renamed
in A1067). context-snapshot.v1 is not edited (a test pins its bytes). evidence_set_hash is unchanged: the classification is not an input to it. SYNTHETIC fixtures only (AGENT-25)."""
import copy
import hashlib
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"
V1_SHA256 = "dcbdd49b0134eacbde4b947ca46a48a50201c3c6c16a396c271480423b9e3293"
OLD_FOUR = ["DEBIT_POSTED_CREDIT_UNCONFIRMED", "SETTLEMENT_PENDING", "REVERSAL_PENDING", "REVERSED_CONFIRMED"]
NEW_FOUR = ["ORIGIN_APPLIED_COUNTERPART_UNCONFIRMED", "FINALITY_PENDING", "COMPENSATION_PENDING", "COMPENSATION_CONFIRMED"]
UNCHANGED_EIGHT = ["SUCCESS_CONFIRMED", "REJECTED_CONFIRMED", "POSSIBLE_DUPLICATE", "PARTIAL", "EXECUTION_OUTCOME_UNKNOWN", "CONTRADICTORY_STATE", "EVENT_ORDER_UNCERTAIN",
                   "INSUFFICIENT_EVIDENCE"]
EMPTY_HASH = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"


def base() -> dict:
    return json.loads((FIXTURES / "valid" / "context-snapshot.v2" / "three_items.json").read_text())


def errs(doc, name="context-snapshot.v2"):
    return list(validator_for(name, SCHEMAS, REGISTRY).iter_errors(doc))


def with_class(value, version="2.0"):
    d = base()
    d["schema_version"] = version
    d["reconciliation"]["classification"] = value
    return d


def expected_v2_from_v1(v1: dict) -> dict:
    """What v2 must be: v1 with the $id, the schema_version member and the references changed, and nothing else."""

    def swap(node):
        if isinstance(node, dict):
            return {k: (v.replace("common.v1.json", "common.v2.json").replace("enums.v1.json", "enums.v3.json") if k == "$ref" else swap(v)) for k, v in node.items()}
        if isinstance(node, list):
            return [swap(x) for x in node]
        return node

    out = swap(copy.deepcopy(v1))
    out["$id"] = "https://contracts.noema.invalid/context-snapshot.v2.json"
    out["properties"]["schema_version"] = {
        "description": "Contract version of this snapshot: major 2. A v1 snapshot carries major 1 and is not valid here.",
        "type": "string",
        "pattern": "^2\\.[0-9]+$",
    }
    return out


class V1IsUntouched(unittest.TestCase):
    def test_bytes(self):  # AGENT-15: a published version is never edited in place
        self.assertEqual(hashlib.sha256((SCHEMA_DIR / "context-snapshot.v1.json").read_bytes()).hexdigest(), V1_SHA256)


class ContextSnapshotV2Shape(unittest.TestCase):
    def test_it_is_v1_with_the_three_changes_and_nothing_else(self):
        self.assertIn("context-snapshot.v2.json", SCHEMAS)
        self.assertEqual(SCHEMAS["context-snapshot.v2.json"], expected_v2_from_v1(SCHEMAS["context-snapshot.v1.json"]))

    def test_it_references_no_legacy_version(self):  # A1383: no new schema may depend on common.v1 or enums.v1
        text = json.dumps(SCHEMAS["context-snapshot.v2.json"])
        for legacy in ("common.v1.json", "enums.v1.json", "enums.v2.json"):
            self.assertNotIn(legacy, text)
        self.assertIn("enums.v3.json#/$defs/TransactionClassification", text)

    def test_the_text_names_no_industry_word(self):  # INV-14, A1050
        text = json.dumps(SCHEMAS["context-snapshot.v2.json"])
        for word in ("debit", "credit", "settlement", "reversal", "reversed", "ledger", "payment", "refund", "customer", "beneficiary", "dispute", "loan", "NGN"):
            self.assertIsNone(re.search(word, text, re.IGNORECASE), word)


class ContextSnapshotV2Validation(unittest.TestCase):
    def test_the_twelve_names_of_enums_v3_are_valid_under_major_two(self):  # A1067
        for name in UNCHANGED_EIGHT + NEW_FOUR:
            with self.subTest(name):
                self.assertEqual(errs(with_class(name)), [])

    def test_the_four_old_names_are_refused_by_v2_and_still_valid_in_v1(self):  # A1067, AGENT-15
        for name in OLD_FOUR:
            with self.subTest(name):
                self.assertNotEqual(errs(with_class(name)), [])
                self.assertEqual(errs(with_class(name, "1.0"), "context-snapshot.v1"), [])

    def test_the_four_new_names_are_refused_by_v1(self):  # a v1 snapshot never carries a new name; nothing already stored changes meaning
        for name in NEW_FOUR:
            with self.subTest(name):
                self.assertNotEqual(errs(with_class(name, "1.0"), "context-snapshot.v1"), [])

    def test_v2_pins_major_two_where_v1_accepts_any_major(self):  # v1's SchemaVersion is any major.minor (common.v1), so only v2 tells the two apart by the version string
        self.assertNotEqual(errs(with_class("SUCCESS_CONFIRMED", "1.0")), [])
        self.assertNotEqual(errs(with_class("SUCCESS_CONFIRMED", "3.0")), [])
        self.assertNotEqual(errs(with_class("SUCCESS_CONFIRMED", "2")), [])
        self.assertEqual(errs(with_class("SUCCESS_CONFIRMED", "2.7")), [])
        self.assertEqual(errs(with_class("SUCCESS_CONFIRMED", "1.0"), "context-snapshot.v1"), [])

    def test_a_receipt_state_null_and_other_spellings_are_not_a_classification(self):  # OD-P-10
        for value in ("OUTCOME_UNKNOWN", None, "", "success_confirmed", " FINALITY_PENDING", "FINALITY_PENDING ", 7, ["FINALITY_PENDING"]):
            with self.subTest(repr(value)):
                self.assertNotEqual(errs(with_class(value)), [])

    def test_an_unknown_or_missing_member_is_refused(self):
        extra = base()
        extra["classification"] = "SUCCESS_CONFIRMED"
        self.assertNotEqual(errs(extra), [])
        nested = base()
        nested["reconciliation"]["extra"] = 1
        self.assertNotEqual(errs(nested), [])
        for member in ("schema_version", "tenant_id", "correlation_id", "snapshot_id", "evidence_ids", "reconciliation", "evidence_set_hash", "sealed_at"):
            doc = base()
            del doc[member]
            with self.subTest(member):
                self.assertNotEqual(errs(doc), [])

    def test_the_empty_set_rule_of_the_hash_is_unchanged(self):  # DEC-2026-10-16 C1; REQ-CTX-004
        empty = base()
        empty["evidence_ids"] = []
        empty["evidence_set_hash"] = EMPTY_HASH
        self.assertEqual(errs(empty), [])
        empty["evidence_set_hash"] = "sha256:" + "5" * 64
        self.assertNotEqual(errs(empty), [])
        full = base()
        full["evidence_set_hash"] = EMPTY_HASH
        self.assertNotEqual(errs(full), [])


class Fixtures(unittest.TestCase):
    def test_each_new_name_has_an_accept_fixture_and_each_old_name_a_reject_fixture(self):
        valid = {p.name for p in (FIXTURES / "valid" / "context-snapshot.v2").glob("*.json")}
        invalid = {p.name for p in (FIXTURES / "invalid" / "context-snapshot.v2").glob("*.json")}
        for name in NEW_FOUR:
            self.assertIn(name.lower() + ".json", valid)
        for name in OLD_FOUR:
            self.assertIn("old_name_" + name.lower() + ".json", invalid)
        self.assertIn("schema_version_major_one.json", invalid)

    def test_the_v1_fixtures_are_untouched(self):  # AGENT-15
        self.assertEqual(sorted(p.name for p in (FIXTURES / "valid" / "context-snapshot").glob("*.json")), ["empty_set_hash.json", "three_items.json"])
        self.assertEqual(len(list((FIXTURES / "invalid" / "context-snapshot").glob("*.json"))), 8)


if __name__ == "__main__":
    unittest.main()
