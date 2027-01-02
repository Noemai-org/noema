"""TRU-14 (A2381, A2410; AGENT-15; REQ-TRU-001, REQ-TRU-010): decision-record.v5, the Decision Record that reads enums.v7.

What is proved here, against the schemas and never against code:
- v5 is v4 with the major changed to 5 and every enums.v6 reference moved to enums.v7, and nothing else of substance (the same properties, required members and outcome rules);
- v5 accepts an ESCALATE with CAPABILITY_NOT_ENABLED and a REJECT with SECURITY_SIGNAL; v4 refuses both words (it reads enums.v6) and v5 refuses a 4.x record;
- decision-record.v4 is not edited (AGENT-15); INVENTORY.md has the migration note.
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
V4_DIGEST = hashlib.sha256((CONTRACTS / "schemas" / "decision-record.v4.json").read_bytes()).hexdigest()


def errs(name, doc):
    return list(validator_for(name, SCHEMAS, REGISTRY).iter_errors(doc))


def base(name):
    return json.loads((CONTRACTS / "fixtures" / "valid" / name / "escalate_evaluation_failed.json").read_text(encoding="utf-8"))


class DecisionRecordV5(unittest.TestCase):
    def setUp(self):
        self.assertIn("decision-record.v5.json", SCHEMAS, "there is no decision-record.v5")

    def test_v4_is_not_edited(self):  # AGENT-15
        self.assertEqual(V4_DIGEST, "032444fb44f4b305a1506b0d47b3dac729e230152da8bd3926e85b876b391f96")

    def test_v5_is_v4_with_the_major_and_the_enums_version_moved(self):
        v4 = json.dumps(SCHEMAS["decision-record.v4.json"], sort_keys=True)
        v5 = json.dumps(SCHEMAS["decision-record.v5.json"], sort_keys=True)
        self.assertNotIn("enums.v6.json", v5)
        moved = v4.replace("enums.v6.json", "enums.v7.json").replace("decision-record.v4.json", "decision-record.v5.json")
        a, b = json.loads(moved), json.loads(v5)
        for key in ("properties", "required", "allOf", "$defs", "type", "additionalProperties"):
            with self.subTest(key):
                a_part, b_part = a.get(key), b.get(key)
                if key == "properties":
                    a_part, b_part = copy.deepcopy(a_part), copy.deepcopy(b_part)
                    a_part.pop("schema_version"); b_part.pop("schema_version")
                self.assertEqual(a_part, b_part)
        self.assertEqual(SCHEMAS["decision-record.v5.json"]["properties"]["schema_version"]["pattern"], "^5\\.[0-9]+$")

    def test_v5_accepts_the_two_new_reasons_and_v4_refuses_them(self):
        for code, outcome in (("CAPABILITY_NOT_ENABLED", "ESCALATE"), ("SECURITY_SIGNAL", "REJECT")):
            with self.subTest(code):
                doc = base("decision-record.v4")
                doc["schema_version"], doc["outcome"], doc["reason_codes"] = "5.0", outcome, [code]
                for key in ("clarification", "reevaluate_at", "confirmation"):
                    doc.pop(key, None)
                self.assertEqual(errs("decision-record.v5", doc), [])
                old = dict(doc, schema_version="4.0")
                self.assertNotEqual(errs("decision-record.v4", old), [])

    def test_v5_refuses_a_record_of_major_4_and_a_word_outside_the_list(self):
        doc = base("decision-record.v4")
        self.assertNotEqual(errs("decision-record.v5", doc), [])  # 4.x
        doc = dict(base("decision-record.v4"), schema_version="5.0", reason_codes=["NOT_A_REASON"])
        self.assertNotEqual(errs("decision-record.v5", doc), [])

    def test_inventory_has_the_migration_note(self):
        text = (CONTRACTS / "INVENTORY.md").read_text(encoding="utf-8")
        self.assertIn("decision-record.v5.json", text)
        self.assertIn("Migration note (AGENT-15), decision-record.v5", text)


if __name__ == "__main__":
    unittest.main()
