"""BEN-39 P1d, ruling A1732 (DEC-2026-12-22-rulings-a1724-a1743 section 2; AGENT-15; A1680; REQ-AUD-001, REQ-AUD-004): the table of Record event versions takes a new major.

Admitting major 6 in an entry's schema_version is a contract change: a table that carries 6.0 does not validate under the v1 schema a consumer already holds. So:
- record-event-versions.v1.json is byte for byte what main holds (its pattern stays ^(3|4)), and it is marked legacy, superseded by v2;
- record-event-versions.v2.json is v1 with the major 2 and one change: an entry's schema_version also admits major 6; major 5 and every other form stay refused;
- contracts/record-event-versions.json is a document of v2 (schema_version 2.0) and validates under it; it does not validate under v1;
- contracts/README.md carries the migration note.
SYNTHETIC values only (AGENT-25)."""
import hashlib
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, load_strict, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"
TABLE_FILE = ROOT / "contracts" / "record-event-versions.json"
# The SHA-256 of record-event-versions.v1.json as main holds it (last changed by 0596ef9d7, REC-18; unchanged at main 12d73a1a3). AGENT-15: a merged version is never widened in place.
V1_ON_MAIN = "11255dd5e54b3edc07e18690a54f1a9fa58fdf0204d7921fdb9daf15e73c8125"


def errs(schema, doc):
    return list(validator_for(schema, SCHEMAS, REGISTRY).iter_errors(doc))


class A1732NewMajor(unittest.TestCase):
    def test_v1_is_byte_identical_to_main(self):  # A1732: no in-place widening of v1
        self.assertEqual(hashlib.sha256((SCHEMA_DIR / "record-event-versions.v1.json").read_bytes()).hexdigest(), V1_ON_MAIN)

    def test_v2_exists_and_is_major_two(self):  # A1732: the bump
        self.assertTrue((SCHEMA_DIR / "record-event-versions.v2.json").exists(), "record-event-versions.v2.json is missing")
        v2 = SCHEMAS["record-event-versions.v2.json"]
        self.assertEqual(v2["$id"], "https://contracts.noema.invalid/record-event-versions.v2.json")
        self.assertEqual(v2["properties"]["schema_version"], {"const": "2.0"})

    def test_v2_is_v1_with_major_six_admitted_and_nothing_else(self):  # AGENT-15: the one named change
        v1, v2 = SCHEMAS["record-event-versions.v1.json"], SCHEMAS.get("record-event-versions.v2.json")
        self.assertIsNotNone(v2, "record-event-versions.v2.json is missing")

        def shape(doc):
            doc = json.loads(json.dumps(doc))
            for node in (doc, doc["properties"]["versions"], doc["$defs"]["Entry"], doc["$defs"]["Entry"]["properties"]["schema_version"]):
                node.pop("description", None)
            doc.pop("$id"), doc.pop("title", None)
            doc["properties"]["schema_version"] = None
            doc["$defs"]["Entry"]["properties"]["schema_version"]["pattern"] = None
            return doc
        self.assertEqual(shape(v2), shape(v1))
        pattern = v2["$defs"]["Entry"]["properties"]["schema_version"]["pattern"]
        for good in ("3.0", "4.0", "4.4", "4.12", "6.0"):
            self.assertTrue(re.fullmatch(pattern, good), good)
        for bad in ("5.0", "4", "4.x", "v4.4", "4.4.1", "", "2.0", "4.4\n", "7.0", "6", "6.x", "56.0"):
            self.assertFalse(re.fullmatch(pattern, bad), bad)
        self.assertEqual(v2["$defs"]["Entry"]["properties"]["also_written_as"], v1["$defs"]["Entry"]["properties"]["also_written_as"])  # an earlier form is never 6.x

    def test_the_table_is_a_v2_document_and_not_a_v1_one(self):  # A1732: a v1 consumer refuses a table with 6.0, so the table moves to v2
        table = load_strict(TABLE_FILE)
        self.assertEqual(table["schema_version"], "2.0")
        self.assertEqual(errs("record-event-versions.v2", table), [])
        self.assertNotEqual(errs("record-event-versions.v1", table), [])

    def test_validate_checks_the_table_against_v2(self):  # A1732: the contract check reads the table with the v2 schema (a hand mutant pointing it at v1 survived the unit tests)
        import validate
        self.assertEqual(validate.check_event_versions_file(SCHEMAS, REGISTRY), [])

    def test_v1_is_marked_legacy_and_superseded_by_v2(self):  # A1383: a superseded version is marked
        registry = json.loads((ROOT / "contracts" / "legacy-versions.json").read_text(encoding="utf-8"))
        entry = registry["legacy"].get("contracts/schemas/record-event-versions.v1.json")
        self.assertIsNotNone(entry, "record-event-versions.v1.json is not marked legacy")
        self.assertEqual(entry["superseded_by"], "contracts/schemas/record-event-versions.v2.json")

    def test_the_readme_carries_the_migration_note(self):  # AGENT-15: a version bump, a migration note and regenerated models
        text = (ROOT / "contracts" / "README.md").read_text(encoding="utf-8")
        self.assertTrue("## record-event-versions.v2" in text, "contracts/README.md has no record-event-versions.v2 section")
        section = text.split("## record-event-versions.v2", 1)[1].split("\n## ", 1)[0]
        for needle in ("A1732", "Migration note", "record-event-versions.v1.json", "2.0", "6.0"):
            self.assertIn(needle, section)
        self.assertTrue("record-event-versions.v2.json" in (ROOT / "contracts" / "INVENTORY.md").read_text(encoding="utf-8"), "INVENTORY.md has no row for v2")


if __name__ == "__main__":
    unittest.main()
