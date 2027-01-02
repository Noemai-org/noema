"""TRU-RELEASE-2c, capability-evidence-record.v2 (A2134, A1895; PERD REQ-TRU-017; AGENT-15): the `founder_waiver` member is removed by a version bump.

There is no waiver route to GOVERNED for any tenant. Version 1 is unchanged byte for byte (it is still read, to refuse a record that carries a waiver value); version 2 is version 1 without the member
and with schema_version "2.0". A version 2 document that carries the member, with any value or null, is not valid. SYNTHETIC data only (AGENT-25)."""
import copy
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import load_schemas, make_registry, validator_for  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
V1 = "capability-evidence-record.v1.json"
V2 = "capability-evidence-record.v2.json"
V1_SHA256 = "66a1191515715917fe3bf80983c6634a611f55c09dd617a6323c0431e5eaa2d8"
TEMPLATE = ROOT / "contracts" / "fixtures" / "valid" / "capability-evidence-record.v2" / "synthetic_committed.json"


def errors(name, doc):
    return list(validator_for(name[:-5], SCHEMAS, REGISTRY).iter_errors(doc))


class WaiverRemoved(unittest.TestCase):
    def setUp(self):
        self.doc = json.loads(TEMPLATE.read_text(encoding="utf-8"))

    def test_version_two_has_no_waiver_member(self):  # A2134
        s = SCHEMAS[V2]
        self.assertNotIn("founder_waiver", s["properties"])
        self.assertNotIn("founder_waiver", s["required"])
        self.assertIs(s["additionalProperties"], False)
        self.assertEqual(s["properties"]["schema_version"]["enum"], ["2.0"])

    def test_the_fixture_is_valid_and_carries_no_waiver(self):
        self.assertEqual(errors(V2, self.doc), [])
        self.assertNotIn("founder_waiver", self.doc)

    def test_a_version_two_record_with_the_member_is_refused_whatever_the_value(self):  # A2134
        for value in (None, "DEC-2026-12-22-example-waiver", "yes", "", 0, False, {}, []):
            doc = copy.deepcopy(self.doc)
            doc["founder_waiver"] = value
            self.assertNotEqual(errors(V2, doc), [], f"founder_waiver={value!r} was accepted")

    def test_a_version_one_record_is_not_a_version_two_record_and_the_reverse(self):
        v1 = copy.deepcopy(self.doc)
        v1["schema_version"] = "1.0"
        v1["founder_waiver"] = None
        for block in ("evidence_to_enter_governed", "evidence_to_raise_autonomy_or_exposure"):  # version 1 names the count independent_case_count (A2309)
            v1[block]["independent_case_count"] = v1[block].pop("independent_scenario_count")
        self.assertNotEqual(errors(V2, v1), [])
        self.assertEqual(errors("capability-evidence-record.v1.json", v1), [])
        self.assertNotEqual(errors("capability-evidence-record.v1.json", self.doc), [], "a version 2 record validated as version 1")

    def test_version_one_is_unchanged_byte_for_byte(self):  # AGENT-15: an existing version is not edited
        self.assertEqual(hashlib.sha256((ROOT / "contracts" / "schemas" / V1).read_bytes()).hexdigest(), V1_SHA256)

    def test_version_two_is_version_one_without_the_member(self):  # nothing else changed
        a, b = copy.deepcopy(SCHEMAS[V1]), copy.deepcopy(SCHEMAS[V2])
        for s in (a, b):
            for k in ("$id", "description"):
                s.pop(k)
            s["properties"].pop("schema_version")
        a["properties"].pop("founder_waiver")
        a["required"].remove("founder_waiver")
        # A2309: version 2 also names the count independent_scenario_count (version 1: independent_case_count) and words its
        # descriptions without 'case'. Normalise exactly those two things and compare everything else, so any other change fails.
        for s in (a, b):
            for block in ("evidence_to_enter_governed", "evidence_to_raise_autonomy_or_exposure"):
                node = s["properties"][block]
                node["properties"] = {("independent_count" if k.startswith("independent_") else k): v for k, v in node["properties"].items()}
                node["required"] = ["independent_count" if k.startswith("independent_") else k for k in node["required"]]
                for member in node["properties"].values():
                    member.pop("description", None)
        self.assertEqual(a, b)


if __name__ == "__main__":
    unittest.main()
