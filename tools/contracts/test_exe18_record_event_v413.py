"""EXE-18, record-event.v4 minor 4.13 (rulings A1879, A1891, A1828, A1863; PERD v1.42 §32.2, REQ-TRU-010, REQ-AUD-001; SoT §43.6, INV-12; AGENT-15): HANDOFF_OPENED, an authorised operator
opened a console-only handoff.

A1891 names what the event carries: the handoff reference, the operator's identity from the session and the time. The operator is the event's own `actor` and the time is its own `at`, both in the
hashed body, so the payload holds the reference alone: no second copy exists that could disagree. The type and the definition go into v5 byte for byte (A1062) and into v6 (A1828). SYNTHETIC data
only (AGENT-25)."""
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

TYPE = "HANDOFF_OPENED"
PAYLOAD = "HandoffOpenedPayload"
VERSIONS = ("v4", "v5", "v6")
OPERATOR = "operator:op_synth_7"
GOOD = {"handoff_ref": "hof_01SYNTH0001"}


def defs(version):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


def event(version, schema_version, **over):
    for p in sorted((ROOT / "contracts" / "fixtures" / "valid" / f"record-event.{version}").glob("*.json")):
        doc = json.loads(p.read_text(encoding="utf-8"))
        if doc.get("written_by") == "core-trust" and doc.get("actor") == "core-trust" and "kind" not in doc and "reason" not in doc:
            return dict(doc, schema_version=schema_version, event_type=TYPE, written_by="admin", actor=OPERATOR, object_ref=GOOD["handoff_ref"], **over)
    raise AssertionError(f"no core-trust event among the valid fixtures of record-event.{version}")


class HandoffOpened(unittest.TestCase):
    def setUp(self):
        for version in VERSIONS:
            self.assertIn(TYPE, defs(version)["RecordEventType"]["enum"], f"record-event.{version} has no event type of an opened handoff (A1891)")
            self.assertIn(PAYLOAD, defs(version), f"record-event.{version} defines no payload for {TYPE}")

    def errs(self, doc, version="v4"):
        return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, PAYLOAD).iter_errors(doc))

    def refused(self, doc):
        for version in VERSIONS:
            self.assertNotEqual(self.errs(doc, version), [], f"record-event.{version} admits {doc}")


class TheMinor(HandoffOpened):
    def test_the_table_names_the_minor_and_the_payload(self):  # A1136: a writer of the type puts 4.13 on it
        self.assertEqual(TABLE[TYPE], {"schema_version": "4.13", "payload": PAYLOAD})
        self.assertEqual(drift.PAYLOAD_MINOR[PAYLOAD], "4.13")

    def test_it_is_a_new_type_and_the_last_of_v4(self):  # AGENT-15: additive; a v3 event of the type never existed
        self.assertNotIn(TYPE, SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"])
        self.assertEqual(defs("v4")["RecordEventType"]["enum"][75], TYPE)  # the last type of 4.13; later minors add their own after it (4.14 POLICY_NO_RULE_MATCHED, 4.18 SIGNING_OUTAGE_RECOVERED)
        self.assertEqual(drift.MINOR_EVENT_TYPES[2], TYPE)

    def test_an_operators_event_is_valid_and_carries_the_operator_and_the_time(self):  # A1891, INV-12
        check = validator_for("record-event.v4", SCHEMAS, REGISTRY)
        doc = event("v4", "4.13")
        self.assertEqual(list(check.iter_errors(doc)), [])
        for member in ("actor", "at", "object_ref"):
            with self.subTest(member=member):
                self.assertNotEqual(list(check.iter_errors({k: v for k, v in doc.items() if k != member})), [])

    def test_each_description_names_the_minor_and_the_rules(self):
        for version in VERSIONS:
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in ("Minor 4.13", "A1891", TYPE, PAYLOAD):
                with self.subTest(version=version, needle=needle):
                    self.assertIn(needle, text)
            for needle in ("never by loading or listing", "The first opening counts", "SHADOW"):
                self.assertIn(needle, defs(version)[PAYLOAD]["description"])


class TheDefinition(HandoffOpened):
    def test_it_is_a_closed_object_with_the_reference_alone(self):
        d = defs("v4")[PAYLOAD]
        self.assertEqual((d["type"], list(d["properties"]), d["required"], d["additionalProperties"]), ("object", ["handoff_ref"], ["handoff_ref"], False))
        for version in VERSIONS:
            self.assertEqual(self.errs(GOOD, version), [])

    def test_v5_and_v6_carry_it(self):  # A1062, A1828
        for name in (PAYLOAD, "HandoffRef"):
            self.assertEqual(defs("v5")[name], defs("v4")[name])
            self.assertEqual(defs("v6")[name], defs("v4")[name])

    def test_the_reference_is_a_handoff_reference(self):
        self.refused({})
        for ref in ("", "hof_", "inv_01SYNTH0001", "hof_01-SYNTH", "hof_" + "0" * 33, 7, None):
            with self.subTest(ref=ref):
                self.refused({"handoff_ref": ref})

    def test_no_second_copy_and_no_case_word_is_admitted(self):  # A1854, A1873, A1875, A1900; AGENT-13
        for member in ("opened_by", "opened_at", "operator", "owner", "queue", "priority", "category", "deadline_at", "assignee", "channel", "message", "note"):
            with self.subTest(member=member):
                self.refused(dict(GOOD, **{member: "synthetic"}))


if __name__ == "__main__":
    unittest.main()
