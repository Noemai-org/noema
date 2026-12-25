"""TRU-RELEASE-2c, record-event.v4 minor 4.16: the SecurityKind PRINCIPAL_REFUSED (A2135, Interim; PERD REQ-SEC-001, REQ-AUD-001; SoT v1.18 §43.6; AGENT-15).

A principal whose id holds a colon cannot sign in or act (A2135): the refusal is a SECURITY_EVENT of this kind, written by Trust, with the session reference as its object and a payload of the reason and a
digest of the id (the id is never in the Record). The kind is of record-event.v4 and v6 (v5 byte for byte, A1062); a "3.0" event never carries it. No type is added, no payload definition changes. SYNTHETIC."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import load_schemas, make_registry, validator_for  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
TABLE = json.loads((ROOT / "contracts" / "record-event-versions.json").read_text(encoding="utf-8"))["versions"]
KIND = "PRINCIPAL_REFUSED"


class PrincipalRefusedKind(unittest.TestCase):
    def test_the_kind_is_in_v4_v5_and_v6_and_in_none_of_the_older_schemas(self):
        for name in ("record-event.v4.json", "record-event.v5.json", "record-event.v6.json"):
            self.assertIn(KIND, SCHEMAS[name]["$defs"]["SecurityKind"]["enum"], name)
        for name in ("record-event.v1.json", "record-event.v2.json", "record-event.v3.json"):
            self.assertNotIn(KIND, json.dumps(SCHEMAS[name]), name)

    def test_the_kind_is_appended_at_the_end_so_no_earlier_value_moves(self):
        v4 = SCHEMAS["record-event.v4.json"]["$defs"]["SecurityKind"]["enum"]
        self.assertEqual(v4[-1], KIND)
        self.assertEqual(v4[-2], "TRIPWIRE_RULES_REFUSED")

    def test_v5_is_v4_byte_for_byte_in_this_definition(self):  # A1062
        self.assertEqual(SCHEMAS["record-event.v5.json"]["$defs"]["SecurityKind"], SCHEMAS["record-event.v4.json"]["$defs"]["SecurityKind"])

    def test_the_versions_table_names_4_16_for_security_event(self):
        self.assertEqual(TABLE["SECURITY_EVENT"]["schema_version"], "3.0")  # the writers of the older kinds do not change
        self.assertEqual(TABLE["SECURITY_EVENT"]["also_written_as"], ["4.14", "4.16"])

    def test_the_fixtures_are_valid_in_v4_and_v6_and_a_wrong_kind_is_not(self):
        for version in ("v4", "v5", "v6"):
            doc = json.loads((ROOT / "contracts" / "fixtures" / "valid" / f"record-event.{version}" / "security_event_principal_refused.json").read_text(encoding="utf-8"))
            self.assertEqual(doc["kind"], KIND)
            self.assertEqual(list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY).iter_errors(doc)), [])
            bad = dict(doc)
            bad["kind"] = "PRINCIPAL_REFUSAL"
            self.assertNotEqual(list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY).iter_errors(bad)), [])


if __name__ == "__main__":
    unittest.main()
