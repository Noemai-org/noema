"""RCV-05, record-event.v4 minor 4.2 (A1047, A888, A945; REQ-VER-008; INV-37; AGENT-15): the payload of a VERIFICATION_READ event that records one find_effect answer.

A minor change is made in place and keeps the file name (contracts/README.md; AGENT-15), as 4.1 did (test_con10_record_event_v41.py, which pins the 4.0 content without this definition). The payload is a
`$defs` member of `record-event.v4.json`; a fixture named `<Def>__<case>.json` targets it. The chain writer is untouched. SYNTHETIC fixtures only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
V4 = SCHEMAS["record-event.v4.json"]
DEF = "EffectFindingPayload"
MEMBERS = {"finding_answer", "capability", "target_ref", "as_of", "in_flight_horizon_seconds"}
ANSWERS = ["FOUND", "ABSENT_AUTHORITATIVE", "NOT_YET_KNOWN"]


def errs(doc):
    return list(validator_for("record-event.v4", SCHEMAS, REGISTRY, DEF).iter_errors(doc))


def valid():
    return {"finding_answer": "ABSENT_AUTHORITATIVE", "capability": "fin.cap.create_escalation_case", "target_ref": "fin.transaction:txn_synth1", "as_of": "2026-12-09T10:15:30Z", "in_flight_horizon_seconds": 120}


class TheDefinition(unittest.TestCase):
    def test_it_is_a_closed_object_of_five_required_members(self):  # AGENT-15; minor 4.5 adds one optional member, predicate_result (A1192)
        definition = V4["$defs"][DEF]
        self.assertEqual(definition["type"], "object")
        self.assertEqual(set(definition["properties"]), MEMBERS | {"predicate_result"})
        self.assertEqual(set(definition["required"]), MEMBERS)
        self.assertIs(definition["additionalProperties"], False)

    def test_the_answers_are_the_three_the_connector_gives_and_the_horizon_is_a_whole_number(self):  # A888, PERD 39.5
        properties = V4["$defs"][DEF]["properties"]
        self.assertEqual(properties["finding_answer"]["enum"], ANSWERS)
        self.assertEqual((properties["in_flight_horizon_seconds"]["type"], properties["in_flight_horizon_seconds"]["minimum"]), ("integer", 0))

    def test_the_description_names_the_minor(self):
        self.assertIn("4.2", V4["description"])
        self.assertIn("A1047", V4["description"])
        self.assertIn("VERIFICATION_READ", V4["description"])

    def test_the_version_pattern_already_accepts_a_minor_of_four(self):
        doc = json.loads((FIXTURES / "valid" / "record-event.v4" / "effect_slot_reserved_4_1.json").read_text())
        self.assertEqual(list(validator_for("record-event.v4", SCHEMAS, REGISTRY).iter_errors(dict(doc, schema_version="4.2"))), [])


class ThePayloads(unittest.TestCase):
    def test_a_valid_payload_validates(self):
        self.assertEqual(errs(valid()), [])

    def test_each_answer_validates(self):
        for answer in ANSWERS:
            with self.subTest(answer):
                self.assertEqual(errs(dict(valid(), finding_answer=answer)), [])

    def test_a_horizon_of_zero_and_an_instant_with_a_fraction_validate(self):
        self.assertEqual(errs(dict(valid(), in_flight_horizon_seconds=0, as_of="2026-12-09T10:15:30.5Z")), [])

    def test_no_money_and_no_free_text_member(self):  # INV-05, AGENT-09
        for extra in ("amount", "currency", "note", "receipt_ack"):
            with self.subTest(extra):
                self.assertNotEqual(errs(dict(valid(), **{extra: "x"})), [])

    def test_a_member_may_not_be_left_out(self):
        for member in MEMBERS:
            with self.subTest(member):
                doc = valid()
                del doc[member]
                self.assertNotEqual(errs(doc), [])


if __name__ == "__main__":
    unittest.main()
