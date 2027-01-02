"""TRU-RELEASE-2b, reconstruction.v7 (A2382; REQ-AUD-001, REQ-AUD-003, REQ-TRU-001; AGENT-15; SYNTHETIC data only, AGENT-25).

DECISION_MADE (record-event minor 4.16) and SIGNING_OUTAGE_RECOVERED (minor 4.18) have payload definitions in record-event.v6.json. A reconstruction names a
payload by event type, so a new major binds them: reconstruction.v7.json is reconstruction.v6.json plus those two bindings and the major 7. v4, v5 and v6 are
shipped and are not edited (test_ben39_p11 pins v4's bytes); they refuse both types."""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
VALID = ROOT / "contracts" / "fixtures" / "valid" / "reconstruction.v7"
DM = "decision_made_with_its_payload.json"
SO = "signing_outage_recovered_with_its_payload.json"


def errors(name: str, body: dict) -> list:
    return sorted(validator_for(name, SCHEMAS, REGISTRY).iter_errors(body), key=lambda e: [str(p) for p in e.absolute_path])


def fixture(name: str) -> dict:
    return json.loads((VALID / name).read_text())


def as_major(body: dict, major: str) -> dict:
    body = copy.deepcopy(body)
    body["schema_version"] = major
    return body


class ReconstructionV7(unittest.TestCase):
    def test_v7_admits_both_payloads(self):
        for name in (DM, SO):
            self.assertEqual([e.message for e in errors("reconstruction.v7", fixture(name))], [], name)

    def test_v4_v5_and_v6_refuse_both_types_and_only_there(self):
        for schema, major in (("reconstruction.v4", "1.0"), ("reconstruction.v5", "5.0"), ("reconstruction.v6", "6.0")):
            for name in (DM, SO):
                errs = errors(schema, as_major(fixture(name), major))
                self.assertTrue(errs, (schema, name))
                self.assertTrue(all(list(e.absolute_path)[:1] == ["payloads"] for e in errs), (schema, name))

    def test_v7_binds_each_type_to_the_definition_of_record_event_v6(self):
        allof = SCHEMAS["reconstruction.v7.json"]["$defs"]["PayloadEntry"]["allOf"]
        bound = {a["if"]["properties"]["event_type"]["const"]: a["then"]["properties"]["payload"]["$ref"] for a in allof}
        self.assertEqual(bound["DECISION_MADE"], "https://contracts.noema.invalid/record-event.v6.json#/$defs/DecisionMadePayload")
        self.assertEqual(bound["SIGNING_OUTAGE_RECOVERED"], "https://contracts.noema.invalid/record-event.v6.json#/$defs/SigningOutageRecoveredPayload")

    def test_v7_is_v6_with_only_the_two_bindings_and_the_major(self):
        v6 = copy.deepcopy(SCHEMAS["reconstruction.v6.json"])
        v7 = copy.deepcopy(SCHEMAS["reconstruction.v7.json"])
        for s in (v6, v7):
            for k in ("$id", "title", "description"):
                s.pop(k)
            s["properties"].pop("schema_version")
        e6, e7 = v6["$defs"]["PayloadEntry"], v7["$defs"]["PayloadEntry"]
        self.assertEqual(e7["properties"]["event_type"]["enum"][: len(e6["properties"]["event_type"]["enum"])], e6["properties"]["event_type"]["enum"])
        self.assertEqual(e7["properties"]["event_type"]["enum"][-2:], ["DECISION_MADE", "SIGNING_OUTAGE_RECOVERED"])
        self.assertEqual(e7["allOf"][: len(e6["allOf"])], e6["allOf"])
        self.assertEqual(len(e7["allOf"]), len(e6["allOf"]) + 2)
        for e in (e6, e7):
            e["properties"].pop("event_type")
            e.pop("allOf")
        self.assertEqual(v6, v7)

    def test_the_major_is_seven_and_only_seven(self):
        for major, ok in (("7.0", True), ("7.12", True), ("6.0", False), ("8.0", False), ("7", False)):
            errs = [e for e in errors("reconstruction.v7", as_major(fixture(DM), major)) if list(e.absolute_path) == ["schema_version"]]
            self.assertEqual(not errs, ok, major)

    def test_a_decision_made_payload_must_be_the_defined_one(self):
        body = fixture(DM)
        body["payloads"][0]["payload"]["extra"] = 1
        self.assertTrue(errors("reconstruction.v7", body))
        body = fixture(DM)
        del body["payloads"][0]["payload"]["decision_outcome"]
        self.assertTrue(errors("reconstruction.v7", body))

    def test_an_outage_summary_must_refuse_something(self):
        body = fixture(SO)
        body["payloads"][0]["payload"]["refused"] = {}
        self.assertTrue(errors("reconstruction.v7", body))


if __name__ == "__main__":
    unittest.main()
