"""TRU-14 (R28, R50 of 2 Jan 2027; AGENT-15; REQ-TRU-001, REQ-TRU-010): decision-record.v6, the Decision Record that reads enums.v8.

What is proved here, against the schemas and never against code:
- v6 is v5 with the major changed to 6 and every enums.v7 reference moved to enums.v8, and nothing else of substance (the same properties, required members and outcome rules);
- v6 accepts a REJECT with each of the four new reasons; v5 refuses those words (it reads enums.v7) and v6 refuses a 5.x record;
- decision-record.v5 is not edited (AGENT-15); INVENTORY.md has the migration note.
SYNTHETIC values only (AGENT-25)."""
import copy
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
CONTRACTS = ROOT / "contracts"
V5_DIGEST = hashlib.sha256((CONTRACTS / "schemas" / "decision-record.v5.json").read_bytes()).hexdigest()
NEW = ["NO_AUTHORITY_ROUTE", "OPERATOR_STOP", "HOLD_CEILING_FULL", "HOLD_EVENT_CAP_FULL"]


def errs(name, doc):
    return list(validator_for(name, SCHEMAS, REGISTRY).iter_errors(doc))


def base():
    return json.loads((CONTRACTS / "fixtures" / "valid" / "decision-record.v5" / "reject_capability_mode_not_set.json").read_text(encoding="utf-8"))


class DecisionRecordV6(unittest.TestCase):
    def setUp(self):
        self.assertIn("decision-record.v6.json", SCHEMAS, "there is no decision-record.v6")

    def test_v5_is_not_edited(self):  # AGENT-15
        self.assertEqual(V5_DIGEST, "858c26235e8258e4a1028be72e246dcb3f93a5759ec09c7aaf0bd4757fcc6cd8")

    def test_v6_is_v5_with_the_major_and_the_enums_version_moved(self):
        v5 = json.dumps(SCHEMAS["decision-record.v5.json"], sort_keys=True)
        v6 = json.dumps(SCHEMAS["decision-record.v6.json"], sort_keys=True)
        self.assertNotIn("enums.v7.json", v6)
        moved = v5.replace("enums.v7.json", "enums.v8.json").replace("decision-record.v5.json", "decision-record.v6.json")
        a, b = json.loads(moved), json.loads(v6)
        for key in ("properties", "required", "allOf", "$defs", "type", "additionalProperties"):
            with self.subTest(key):
                a_part, b_part = a.get(key), b.get(key)
                if key == "properties":
                    a_part, b_part = copy.deepcopy(a_part), copy.deepcopy(b_part)
                    a_part.pop("schema_version")
                    b_part.pop("schema_version")
                self.assertEqual(a_part, b_part)
        self.assertEqual(SCHEMAS["decision-record.v6.json"]["properties"]["schema_version"]["pattern"], "^6\\.[0-9]+$")

    def test_v6_accepts_the_four_new_reasons_and_v5_refuses_them(self):
        for code in NEW:
            with self.subTest(code):
                doc = base()
                doc["schema_version"], doc["reason_codes"] = "6.0", [code]
                self.assertEqual(errs("decision-record.v6", doc), [])
                old = dict(doc, schema_version="5.0")
                self.assertNotEqual(errs("decision-record.v5", old), [])

    def test_v6_refuses_a_record_of_major_5_and_a_word_outside_the_list(self):
        self.assertNotEqual(errs("decision-record.v6", base()), [])  # 5.x
        doc = dict(base(), schema_version="6.0", reason_codes=["NOT_A_REASON"])
        self.assertNotEqual(errs("decision-record.v6", doc), [])
        doc = dict(base(), schema_version="6.0", reason_codes=["hold_ceiling_full"])
        self.assertNotEqual(errs("decision-record.v6", doc), [])

    def test_inventory_has_the_migration_note(self):
        text = (CONTRACTS / "INVENTORY.md").read_text(encoding="utf-8")
        self.assertIn("decision-record.v6.json", text)
        self.assertIn("Migration note (AGENT-15), decision-record.v6", text)


if __name__ == "__main__":
    unittest.main()
