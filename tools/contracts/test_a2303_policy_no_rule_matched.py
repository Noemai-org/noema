"""Record-event.v4 minor 4.14 (A2303, A1062, A1828, Interim; TRU-08; REQ-TRU-005, REQ-AUD-001; INV-09; AGENT-15): POLICY_NO_RULE_MATCHED, a policy version was evaluated and no rule of it matched.

A POLICY_EVALUATED event names at least one rule, as minor 4.10 says, so a reader that relies on that keeps working. That a version was evaluated and matched nothing is a fact of its own, with an
event type of its own. SYNTHETIC data only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import drift  # noqa: E402
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
TABLE = json.loads((ROOT / "contracts" / "record-event-versions.json").read_text(encoding="utf-8"))["versions"]
TYPE, PAYLOAD = "POLICY_NO_RULE_MATCHED", "PolicyNoRuleMatchedPayload"
VERSIONS = ("v4", "v5", "v6")
GOOD = {"policy_id": "syn.policy", "policy_version": "syn.policy@1.0.0"}


def defs(version):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


def errs(version, definition, doc):
    return {e.validator for e in validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, definition).iter_errors(doc)}


class PolicyEvaluatedKeepsItsRule(unittest.TestCase):
    def test_an_evaluation_that_applied_rules_names_at_least_one(self):  # AGENT-15: no reader of 4.10 meets an empty list
        for version in VERSIONS:
            with self.subTest(version=version):
                self.assertEqual(defs(version)["PolicyEvaluatedPayload"]["properties"]["rule_ids"]["minItems"], 1)
                self.assertEqual(errs(version, "PolicyEvaluatedPayload", dict(GOOD, rule_ids=[])), {"minItems"})

    def test_it_is_written_at_4_10_as_before(self):
        self.assertEqual(TABLE["POLICY_EVALUATED"], {"schema_version": "4.10", "payload": "PolicyEvaluatedPayload"})
        self.assertEqual(drift.PAYLOAD_MINOR["PolicyEvaluatedPayload"], "4.10")


class NoRuleMatched(unittest.TestCase):
    def setUp(self):
        for version in VERSIONS:
            self.assertIn(TYPE, defs(version)["RecordEventType"]["enum"], f"record-event.{version} has no event for an evaluation that matched no rule (A2303)")
            self.assertIn(PAYLOAD, defs(version))

    def test_it_is_a_new_type_and_the_last_of_v4(self):
        for version in ("v1", "v2", "v3"):
            self.assertNotIn(TYPE, defs(version)["RecordEventType"]["enum"])
        self.assertEqual(defs("v4")["RecordEventType"]["enum"][-2], TYPE)  # the last of 4.14; 4.17 (A2133) appends SIGNING_OUTAGE_RECOVERED after it
        self.assertEqual(drift.MINOR_EVENT_TYPES[-2], TYPE)

    def test_the_table_names_the_minor_and_the_payload(self):  # A1136
        self.assertEqual(TABLE[TYPE], {"schema_version": "4.14", "payload": PAYLOAD})
        self.assertEqual(drift.PAYLOAD_MINOR[PAYLOAD], "4.14")

    def test_the_payload_is_the_version_evaluated_and_nothing_else(self):
        d = defs("v4")[PAYLOAD]
        self.assertEqual((list(d["properties"]), d["required"], d["additionalProperties"]), (["policy_id", "policy_version"], ["policy_id", "policy_version"], False))
        for version in VERSIONS:
            with self.subTest(version=version):
                for member in GOOD:  # the same members as POLICY_EVALUATED has, not a second definition of them
                    here, there = defs(version)[PAYLOAD]["properties"][member], defs(version)["PolicyEvaluatedPayload"]["properties"][member]
                    self.assertEqual({k: v for k, v in here.items() if k != "description"}, {k: v for k, v in there.items() if k != "description"})
                self.assertEqual(errs(version, PAYLOAD, GOOD), set())
                for member in GOOD:
                    self.assertEqual(errs(version, PAYLOAD, {k: v for k, v in GOOD.items() if k != member}), {"required"})
                for extra in ({"rule_ids": []}, {"rule_ids": ["syn.rule"]}, {"reason_codes": ["POLICY_LIMIT"]}, {"outcome": "ALLOW"}, {"note": "synthetic"}):
                    self.assertEqual(errs(version, PAYLOAD, dict(GOOD, **extra)), {"additionalProperties"})

    def test_v5_and_v6_carry_it(self):  # A1062, A1828
        self.assertEqual(defs("v5")[PAYLOAD], defs("v4")[PAYLOAD])
        self.assertEqual(json.dumps(defs("v6")[PAYLOAD]), json.dumps(defs("v4")[PAYLOAD]).replace("/common.v1.json", "/common.v3.json"))

    def test_each_description_names_the_type_and_the_ruling(self):
        for version in VERSIONS:
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in (TYPE, PAYLOAD, "A2303"):
                self.assertIn(needle, text, version)


if __name__ == "__main__":
    unittest.main()
