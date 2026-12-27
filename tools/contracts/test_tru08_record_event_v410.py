"""TRU-08, record-event.v4 minor 4.10 (rulings A1593, A1546, A1752, A1754, A1828, Interim; PERD REQ-TRU-005, REQ-TRU-007, REQ-AUD-001; SoT §43.6; INV-09; AGENT-15): the payload of POLICY_EVALUATED.

The event type is in the record-event enum since v1 and no minor defined what it carries. A1546, A1752 and A1754 say the event names the rule IDs; A1593 says the contract comes before the
producer. One event stands for one policy version: `policy_id`, `policy_version` (written "<policy_id>@<version>"), the IDs of that version's rules that applied, and the reasons those rules
state. PRODUCER_PAYLOADS are the payloads the producer's own tests expect (trust/recorder policy_evaluated_test.go, TRU-08), so that the contract and the producer cannot part unseen.
Minor 4.14 admits an empty `rule_ids`: the version was evaluated and no rule of it matched (TRU-08, "if no rule matched, record an empty rule list"), which an absent event does not say.
The definition goes into v5 byte for byte (A1062) and into v6 with its references read from common.v3 (A1828). SYNTHETIC data only (AGENT-25)."""
import copy
import json
import re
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

TYPE = "POLICY_EVALUATED"
PAYLOAD = "PolicyEvaluatedPayload"
VERSIONS = ("v4", "v5", "v6")
REQUIRED = {"policy_id", "policy_version", "rule_ids"}
MEMBERS = REQUIRED | {"reason_codes"}
PRODUCER_PAYLOADS = [json.loads(p) for p in (
    '{"policy_id":"fin.pol","policy_version":"fin.pol@3.1","reason_codes":["fin.reason.admission_hold"],"rule_ids":["fin.pol.tenant.admission_hold"]}',
    '{"policy_id":"fin.pol","policy_version":"fin.pol@3.2","reason_codes":["fin.reason.permitted"],"rule_ids":["fin.pol.default.permit_case_writes","fin.pol.default.permit_reads"]}',
    '{"policy_id":"fin.other","policy_version":"fin.other@3.1","reason_codes":["NOT_AUTHORIZED"],"rule_ids":["fin.other.rule"]}',
    '{"policy_id":"fin.pol","policy_version":"fin.pol@3.1","reason_codes":["NOT_AUTHORIZED"],"rule_ids":["fin.pol.rule"]}',
    '{"policy_id":"fin.pol","policy_version":"fin.pol@3.2","reason_codes":["fin.reason.permitted"],"rule_ids":["fin.pol.default.permit_reads"]}',
    '{"policy_id":"fin.pol","policy_version":"fin.pol@3.1","rule_ids":["fin.pol.default.permit_case_writes"]}',
)]


def defs(version):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


def event(version, schema_version):
    path = ROOT / "contracts" / "fixtures" / "valid" / f"record-event.{version}"
    for p in sorted(path.glob("*.json")):
        doc = json.loads(p.read_text(encoding="utf-8"))
        if doc.get("written_by") == "core-trust" and doc.get("actor") == "core-trust" and "kind" not in doc and "reason" not in doc:
            return dict(doc, schema_version=schema_version, event_type=TYPE)
    raise AssertionError(f"no core-trust event among the valid fixtures of record-event.{version}")


class PolicyEvaluated(unittest.TestCase):
    def setUp(self):
        for version in VERSIONS:
            self.assertIn(PAYLOAD, defs(version), f"record-event.{version} defines no payload for {TYPE} (A1593)")

    def errs(self, doc, version="v4"):
        return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, PAYLOAD).iter_errors(doc))

    def refused(self, doc):
        for version in VERSIONS:
            self.assertNotEqual(self.errs(doc, version), [], f"record-event.{version} admits {doc}")

    def payload(self, **over):
        return dict(copy.deepcopy(PRODUCER_PAYLOADS[1]), **over)


class TheMinor(PolicyEvaluated):
    def test_the_table_names_the_minor_and_the_payload(self):  # A1136: a writer of the type puts 4.14 on it, the minor that admits an empty rule_ids; an event of 4.10 stays readable
        self.assertEqual(TABLE[TYPE], {"schema_version": "4.14", "payload": PAYLOAD, "also_written_as": ["4.10"]})
        self.assertEqual(drift.PAYLOAD_MINOR[PAYLOAD], "4.14")

    def test_a_two_digit_minor_is_a_version_of_every_pattern_that_reads_it(self):  # 4.10 is the first; a pattern of one digit would refuse the event
        for name in ("record-event-versions.v1.json", "record-event-versions.v2.json"):
            pattern = SCHEMAS[name]["$defs"]["Entry"]["properties"]["schema_version"]["pattern"]
            self.assertTrue(re.fullmatch(pattern, "4.10"), name)
        for written in ("4.10", "4.14"):
            self.assertEqual(list(validator_for("record-event.v4", SCHEMAS, REGISTRY).iter_errors(event("v4", written))), [])

    def test_it_adds_no_event_type(self):  # the type is of v3 already
        self.assertIn(TYPE, SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"])
        self.assertNotIn(TYPE, drift.MINOR_EVENT_TYPES)

    def test_a_recorded_event_of_three_point_zero_stays_valid(self):  # AGENT-15: the payload is not part of the hashed body, only its hash is
        self.assertEqual(list(validator_for("record-event.v3", SCHEMAS, REGISTRY).iter_errors(event("v3", "3.0"))), [])

    def test_each_description_names_the_minor(self):
        for version in VERSIONS:
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in ("Minor 4.10", "A1593", TYPE, PAYLOAD):
                with self.subTest(version=version, needle=needle):
                    self.assertIn(needle, text)
            self.assertIn("Written by Trust", defs(version)[PAYLOAD]["description"])

    def test_each_description_says_what_an_empty_list_means(self):  # 4.14, TRU-08
        for version in VERSIONS:
            minor = SCHEMAS[f"record-event.{version}.json"]["description"].split("Minor 4.14", 1)[1]
            d = defs(version)[PAYLOAD]
            for text in (minor, d["description"], d["properties"]["rule_ids"]["description"]):
                with self.subTest(version=version, text=text[:40]):
                    self.assertIn("evaluated, no rule matched", text)
            self.assertIn("which an absent event does not say", d["description"])
            for old in ("a decision that applied no rule has none", "at least one"):  # what 4.10 said ends at 4.14
                self.assertEqual(d["description"].count(old), d["description"].count(old + " until minor 4.14"), old)


class TheDefinition(PolicyEvaluated):
    def test_it_is_a_closed_object(self):
        d = defs("v4")[PAYLOAD]
        self.assertEqual((d["type"], set(d["properties"]), set(d["required"]), d["additionalProperties"]), ("object", MEMBERS, REQUIRED, False))

    def test_v5_and_v6_carry_it(self):  # A1062, A1828
        self.assertEqual(defs("v5")[PAYLOAD], defs("v4")[PAYLOAD])
        self.assertEqual(json.dumps(defs("v6")[PAYLOAD]), json.dumps(defs("v4")[PAYLOAD]).replace("/common.v1.json", "/common.v3.json"))

    def test_every_shape_is_one_the_contracts_already_have(self):  # no limit is invented here (AGENT-16)
        props = defs("v4")[PAYLOAD]["properties"]
        pack_id = "https://contracts.noema.invalid/common.v1.json#/$defs/PackId"
        self.assertEqual(props["policy_id"]["$ref"], pack_id)  # policy-version.v1 policy_id
        self.assertEqual(props["rule_ids"]["items"]["$ref"], pack_id)  # policy-rule.v2 rule_id
        self.assertEqual(props["policy_version"]["pattern"], defs("v4")["RevalidationFailedPayload"]["properties"]["policy_version"]["pattern"])
        decision = SCHEMAS["decision-record.v3.json"]["properties"]["reason_codes"]
        self.assertEqual(json.dumps(props["reason_codes"]["items"]["oneOf"]), json.dumps(decision["items"]["oneOf"]).replace("/enums.v5.json", "/enums.v3.json"))  # A2285: the record's list has one code more, CAPABILITY_MODE_NOT_SET, which a policy never states
        self.assertEqual(SCHEMAS["enums.v3.json"]["$defs"]["CoreReasonCode"]["enum"], SCHEMAS["enums.v1.json"]["$defs"]["CoreReasonCode"]["enum"])
        self.assertEqual((props["reason_codes"]["type"], props["reason_codes"]["minItems"], props["reason_codes"]["uniqueItems"]), ("array", 1, True))
        self.assertEqual({k: v for k, v in props["rule_ids"].items() if k != "description"}, {"type": "array", "items": {"$ref": pack_id}, "uniqueItems": True})  # 4.14: no minItems
        for name in ("rule_ids", "reason_codes"):
            self.assertNotIn("maxItems", props[name], "no record-event definition bounds a list of rules or reasons, so none is invented")


class ThePayload(PolicyEvaluated):
    def test_every_payload_the_producers_tests_expect_is_valid(self):  # A1593
        for version in VERSIONS:
            for doc in PRODUCER_PAYLOADS:
                with self.subTest(version=version, doc=doc):
                    self.assertEqual(self.errs(doc, version), [])

    def test_a_required_member_may_not_be_left_out(self):
        for member in REQUIRED:
            with self.subTest(member):
                doc = self.payload()
                del doc[member]
                self.refused(doc)

    def test_no_rule_matched_is_an_empty_list(self):  # 4.14, TRU-08: recorded, and never a member left out
        for version in VERSIONS:
            with self.subTest(version):
                self.assertEqual(self.errs({"policy_id": "fin.pol", "policy_version": "fin.pol@3.1", "rule_ids": []}, version), [])

    def test_each_rule_is_an_id_and_once(self):
        for rules in (None, {}, "", [None], "fin.pol.rule", ["fin.pol.rule", "fin.pol.rule"], [""], ["Fin.pol.rule"], ["a rule"], ["rule"], [1], [["fin.pol.rule"]]):
            with self.subTest(rules):
                self.refused(self.payload(rule_ids=rules))

    def test_no_reason_is_an_absent_member_and_never_an_empty_list(self):  # A1752: absent stays absent
        doc = self.payload()
        del doc["reason_codes"]
        self.assertEqual(self.errs(doc), [])
        for reasons in ([], None):
            self.refused(self.payload(reason_codes=reasons))

    def test_a_reason_is_a_core_or_a_pack_code_and_never_text(self):  # AGENT-09, AGENT-13
        core = SCHEMAS["enums.v3.json"]["$defs"]["CoreReasonCode"]["enum"]
        self.assertEqual(self.errs(self.payload(reason_codes=core + ["fin.reason.permitted"])), [])
        for reason in ("the user said so", "NOT_A_CODE", "fin.permitted", "FIN.reason.permitted", "fin.reason.", "", 7):
            with self.subTest(reason):
                self.refused(self.payload(reason_codes=[reason]))
        self.refused(self.payload(reason_codes=["NOT_AUTHORIZED", "NOT_AUTHORIZED"]))

    def test_the_version_names_its_policy(self):  # INV-09: "<policy_id>@<version>", the form of the Decision Record and the grant
        for version in ("3.1", "@3.1", "fin.pol@", "fin.pol", "fin.pol@v3", "fin.pol@3", "fin.pol@3.1@3.2", "fin.pol @3.1", None, 3):
            with self.subTest(version):
                self.refused(self.payload(policy_version=version))

    def test_it_is_closed(self):  # the event carries the outcome, the time and the tenant nowhere in its payload: DECISION_MADE and the event itself do
        for extra, value in (("outcome", "ALLOW"), ("tenant_id", "ten_synth01"), ("at", "2026-12-23T10:00:00Z"), ("effect", "PERMIT"), ("note", "x"), ("amount", 1), ("rules", [])):
            with self.subTest(extra):
                self.refused(self.payload(**{extra: value}))


if __name__ == "__main__":
    unittest.main()
