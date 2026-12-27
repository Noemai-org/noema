"""TRU-14, record-event.v4 minor 4.11 (rulings A205 Q4, A1136, A1828, Interim; PERD REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; SoT §43.6; AGENT-15): TRUST_REFUSED, a Trust refusal as a Record event of
its own kind.

A205 (Q4) approves the event; the plan row of TRU-14 asks for "one TRUST_REFUSED event with its reason code". No source names the payload's members, so the payload is the minimum: the decision
that refused and its reason codes. The event stands beside DECISION_MADE, never in place of it (REQ-TRU-001 audits every decision with DECISION_MADE). PRODUCER_PAYLOADS are the payloads the
producer's own tests expect (trust/recorder trust_refused_test.go, TRU-14). The type and the definition go into v5 byte for byte (A1062) and into v6 with the references read from
common.v3 (A1828). SYNTHETIC data only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import drift  # noqa: E402
from validate import load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
ROOT = Path(__file__).resolve().parents[2]
TABLE = json.loads((ROOT / "contracts" / "record-event-versions.json").read_text(encoding="utf-8"))["versions"]

TYPE = "TRUST_REFUSED"
PAYLOAD = "TrustRefusedPayload"
VERSIONS = ("v4", "v5", "v6")
MEMBERS = {"decision_id", "reason_codes"}
PRODUCER_PAYLOADS = [
    {"decision_id": "dec_01SYNTH0001", "reason_codes": ["PROHIBITED_CAPABILITY"]},
    {"decision_id": "dec_01SYNTH0002", "reason_codes": ["NOT_AUTHORIZED"]},
    {"decision_id": "dec_01SYNTH0003", "reason_codes": ["DECLINED_BY_APPROVER"]},
    {"decision_id": "dec_01SYNTH0004", "reason_codes": ["NO_PERMITTING_RULE", "synth.reason.not_permitted"]},
]


def defs(version):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


def event(version, schema_version):
    for p in sorted((ROOT / "contracts" / "fixtures" / "valid" / f"record-event.{version}").glob("*.json")):
        doc = json.loads(p.read_text(encoding="utf-8"))
        if doc.get("written_by") == "core-trust" and doc.get("actor") == "core-trust" and "kind" not in doc and "reason" not in doc:
            return dict(doc, schema_version=schema_version, event_type=TYPE)
    raise AssertionError(f"no core-trust event among the valid fixtures of record-event.{version}")


class TrustRefused(unittest.TestCase):
    def setUp(self):
        for version in VERSIONS:
            self.assertIn(TYPE, defs(version)["RecordEventType"]["enum"], f"record-event.{version} has no event type of a Trust refusal (A205, Q4)")
            self.assertIn(PAYLOAD, defs(version), f"record-event.{version} defines no payload for {TYPE}")

    def errs(self, doc, version="v4"):
        return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, PAYLOAD).iter_errors(doc))

    def refused(self, doc):
        for version in VERSIONS:
            self.assertNotEqual(self.errs(doc, version), [], f"record-event.{version} admits {doc}")

    def payload(self, **over):
        return dict(PRODUCER_PAYLOADS[0], **over)


class TheMinor(TrustRefused):
    def test_the_table_names_the_minor_and_the_payload(self):  # A1136: a writer of the type puts on it the minor that last changed its payload, 4.14 since A2285 (one core code more)
        self.assertEqual(TABLE[TYPE], {"schema_version": "4.14", "payload": PAYLOAD, "also_written_as": ["4.15"]})  # 4.15 adds two forms (A2156)
        self.assertEqual(drift.PAYLOAD_MINOR[PAYLOAD], "4.14")

    def test_it_is_a_new_type_and_the_last_of_v4(self):  # AGENT-15: additive; a v3 event of the type never existed
        self.assertNotIn(TYPE, SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"])
        self.assertEqual(defs("v4")["RecordEventType"]["enum"][74], TYPE)  # the last type of 4.11; a later minor adds its own after it (4.13, HANDOFF_OPENED)
        self.assertEqual(drift.MINOR_EVENT_TYPES[1], TYPE)
        self.assertEqual(list(validator_for("record-event.v4", SCHEMAS, REGISTRY).iter_errors(event("v4", "4.11"))), [])
        self.assertNotEqual(list(validator_for("record-event.v3", SCHEMAS, REGISTRY).iter_errors(event("v3", "3.0"))), [])

    def test_each_description_names_the_minor_and_the_writer(self):
        for version in VERSIONS:
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in ("Minor 4.11", "A205", TYPE, PAYLOAD):
                with self.subTest(version=version, needle=needle):
                    self.assertIn(needle, text)
            for needle in ("Written by Trust", "beside DECISION_MADE"):
                self.assertIn(needle, defs(version)[PAYLOAD]["description"])


class TheDefinition(TrustRefused):
    def test_it_is_a_closed_object_with_two_required_members(self):
        d = defs("v4")[PAYLOAD]
        self.assertEqual((d["type"], set(d["properties"]), set(d["required"]), d["additionalProperties"]), ("object", MEMBERS, MEMBERS, False))

    def test_v5_and_v6_carry_it(self):  # A1062, A1828
        self.assertEqual(defs("v5")[PAYLOAD], defs("v4")[PAYLOAD])
        self.assertEqual(json.dumps(defs("v6")[PAYLOAD]), json.dumps(defs("v4")[PAYLOAD]).replace("/common.v1.json", "/common.v3.json"))

    def test_every_shape_is_one_the_contracts_already_have(self):  # no shape and no limit is invented here (AGENT-16)
        props = defs("v4")[PAYLOAD]["properties"]
        self.assertEqual(props["decision_id"]["$ref"], "https://contracts.noema.invalid/common.v1.json#/$defs/DecisionId")
        policy = defs("v4")["PolicyEvaluatedPayload"]["properties"]["reason_codes"]
        at_4_14 = json.loads(json.dumps(policy).replace("/enums.v3.json#", "/enums.v5.json#"))  # A2285: the same shape over the list with one code more, which a policy never states
        self.assertEqual({k: v for k, v in props["reason_codes"].items() if k != "description"}, {k: v for k, v in at_4_14.items() if k != "description"})


class ThePayload(TrustRefused):
    def test_every_payload_the_producers_tests_expect_is_valid(self):
        for version in VERSIONS:
            for doc in PRODUCER_PAYLOADS:
                with self.subTest(version=version, doc=doc):
                    self.assertEqual(self.errs(doc, version), [])

    def test_a_required_member_may_not_be_left_out(self):
        for member in MEMBERS:
            with self.subTest(member):
                doc = self.payload()
                del doc[member]
                self.refused(doc)

    def test_a_refusal_states_at_least_one_reason_each_once(self):  # REQ-TRU-001
        for reasons in ([], None, "NOT_AUTHORIZED", ["NOT_AUTHORIZED", "NOT_AUTHORIZED"]):
            with self.subTest(reasons):
                self.refused(self.payload(reason_codes=reasons))

    def test_a_reason_is_a_core_or_a_pack_code_and_never_text(self):  # AGENT-09, AGENT-13
        core = SCHEMAS["enums.v5.json"]["$defs"]["CoreReasonCode"]["enum"]
        self.assertEqual(self.errs(self.payload(reason_codes=core + ["synth.reason.not_permitted"])), [])
        for reason in ("the user said so", "NOT_A_CODE", "synth.not_permitted", "SYNTH.reason.x", "synth.reason.", "", 7, None):
            with self.subTest(reason):
                self.refused(self.payload(reason_codes=[reason]))

    def test_the_decision_is_a_decision_id(self):
        for value in ("int_synth0001", "dec_", "dec_a b", "", None, 1):
            with self.subTest(value):
                self.refused(self.payload(decision_id=value))

    def test_it_is_closed(self):  # no identity, no target, no free text; the outcome is DECISION_MADE's and the time and the tenant the event's own
        for extra, value in (("outcome", "REJECT"), ("step", "T4"), ("tenant_id", "ten_synth01"), ("principal_id", "usr_synth01"), ("target_ref", "synth:1"), ("at", "2026-12-23T10:00:00Z"),
                             ("message", "x"), ("capability_id", "synth.cap.x")):
            with self.subTest(extra):
                self.refused(self.payload(**{extra: value}))


if __name__ == "__main__":
    unittest.main()
