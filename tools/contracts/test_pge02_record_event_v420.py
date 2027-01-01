"""PGE-02, record-event.v4 minor 4.20 (design v3.4 sections 8.3C item 3 and 8.3D; PERD REQ-AUD-001, REQ-PGE-003; SoT INV-12, INV-25; AGENT-13, AGENT-15; the Architect's order of 1 Jan 2027):
CONNECTION_CHANGED, the one Record event a change to an agent's connection to a person writes (an invitation made, used or withdrawn, a sign-in result, a consent, a completed or failed connection, a
revocation, a key change). The payload repeats connection-event-payload.v1 without the members the event already has (the tenant, the person and the time). It is the last type of v4 (4.19 is the
held-decision event of noema#2057; whichever merges second renumbers, A2304). The type and the definition go into v5 byte for byte (A1062) and into v6 (A1828). SYNTHETIC data only (AGENT-25)."""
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
TYPE = "CONNECTION_CHANGED"
PAYLOAD = "ConnectionChangedPayload"
VERSIONS = ("v4", "v5", "v6")
GOOD = {"event": "CONNECTION_COMPLETED", "connection_ref": "cnx_synth0001", "invitation_ref": "inv_synth0001", "before": "invited", "after": "connected"}
EVENTS = ["INVITATION_CREATED", "INVITATION_CONSUMED", "INVITATION_REVOKED", "CONNECTION_SIGNIN_RESULT", "CONNECTION_CONSENTED", "CONNECTION_COMPLETED", "CONNECTION_FAILED", "CONNECTION_REVOKED", "CONNECTION_KEY_CHANGED"]


def defs(version):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


class Connection(unittest.TestCase):
    def setUp(self):
        for version in VERSIONS:
            self.assertIn(TYPE, defs(version)["RecordEventType"]["enum"], f"record-event.{version} has no event type for a connection change")
            self.assertIn(PAYLOAD, defs(version), f"record-event.{version} defines no payload for {TYPE}")

    def errs(self, doc, version="v4"):
        return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, PAYLOAD).iter_errors(doc))

    def refused(self, doc):
        for version in VERSIONS:
            self.assertNotEqual(self.errs(doc, version), [], f"record-event.{version} admits {doc}")

    def test_the_table_names_the_minor_and_the_payload(self):
        self.assertEqual(TABLE[TYPE], {"schema_version": "4.20", "payload": PAYLOAD})
        self.assertEqual(drift.PAYLOAD_MINOR[PAYLOAD], "4.20")

    def test_it_is_a_new_type_and_the_last_of_v4(self):
        self.assertNotIn(TYPE, SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"])
        self.assertEqual(defs("v4")["RecordEventType"]["enum"][-1], TYPE)
        self.assertEqual(drift.MINOR_EVENT_TYPES[-1], TYPE)

    def test_each_description_names_the_minor(self):
        for version in VERSIONS:
            self.assertIn("Minor 4.20", SCHEMAS[f"record-event.{version}.json"]["description"])

    def test_every_event_kind_is_admitted_and_the_good_one_passes(self):
        for version in VERSIONS:
            self.assertEqual(self.errs(GOOD, version), [])
            for e in EVENTS:
                with self.subTest(event=e):
                    self.assertEqual(self.errs(dict(GOOD, event=e), version), [])

    def test_the_kinds_equal_those_of_the_connection_contract(self):
        self.assertEqual(defs("v4")[PAYLOAD]["properties"]["event"]["enum"], SCHEMAS["connection-event-payload.v1.json"]["properties"]["event"]["enum"])
        self.assertEqual(defs("v4")[PAYLOAD]["properties"]["failure_reason"]["enum"], SCHEMAS["connection-event-payload.v1.json"]["properties"]["failure_reason"]["enum"])

    def test_the_payload_is_closed_and_carries_no_person_or_words(self):
        for extra in ("who", "email", "subject", "key", "code", "note", "reason"):
            with self.subTest(extra=extra):
                self.refused(dict(GOOD, **{extra: "x"}))

    def test_an_unknown_event_or_reason_or_a_long_state_is_refused(self):
        self.refused(dict(GOOD, event="CONNECTION_GRANTED"))
        self.refused(dict(GOOD, failure_reason="because"))
        self.refused(dict(GOOD, after="connected " * 20))
        self.refused(dict(GOOD, before="0123456789"))  # a state word, never digits: no run of digits in a Record payload here

    def test_the_references_are_references(self):
        for name in ("connection_ref", "invitation_ref"):
            for value in ("", "x", "CNX_1", "cnx-1", "cnx_" + "a" * 70, None, 3):
                with self.subTest(name=name, value=value):
                    self.refused(dict(GOOD, **{name: value}))

    def test_the_kind_and_the_connection_are_required(self):
        for name in ("event", "connection_ref"):
            self.refused({k: v for k, v in GOOD.items() if k != name})

    def test_v5_and_v6_carry_it(self):
        self.assertEqual(defs("v5")[PAYLOAD], defs("v4")[PAYLOAD])
        self.assertEqual(json.dumps(defs("v6")[PAYLOAD]), json.dumps(defs("v4")[PAYLOAD]).replace("common.v1.json", "common.v3.json"))


if __name__ == "__main__":
    unittest.main()
