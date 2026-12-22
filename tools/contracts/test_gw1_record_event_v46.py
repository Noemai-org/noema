"""UND-GW1, record-event.v4 minor 4.6 (A1662; INV-31, INV-32, INV-34; AGENT-15): EffectSlotDispatchedPayload gains six optional members, the facts the governed-write gates read from the real
dispatch path. A merged definition never gains a required member (A1193(a)), so the four slot members stay the only required ones and a 4.1 payload stays valid. record-event.v5 carries the same
definition byte for byte (A1062). SYNTHETIC values only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
DEF = "EffectSlotDispatchedPayload"
SLOT = {"slot_key", "slot_epoch", "grant_id", "capability_id"}
ADDED = {"decision_id", "mode", "qualified_tier", "qualification_current", "correction", "rests_on_absence"}
TABLE = Path(__file__).resolve().parents[2] / "contracts" / "record-event-versions.json"


def errs(version, doc):
    return list(validator_for(version, SCHEMAS, REGISTRY, DEF).iter_errors(doc))


def slot():
    return {"slot_key": "syn.slot.remedy:syn.thing:T1", "slot_epoch": 1, "grant_id": "grt_01SYNTHETIC", "capability_id": "syn.cap.write"}


def full():
    return {**slot(), "decision_id": "dec_01SYNTHETIC", "mode": "APPROVED", "qualified_tier": "B", "qualification_current": True, "correction": True, "rests_on_absence": False}


class TheDefinition(unittest.TestCase):
    def test_the_four_slot_members_stay_the_only_required_ones_and_six_optional_are_added(self):
        for version in ("record-event.v4.json", "record-event.v5.json"):
            with self.subTest(version):
                d = SCHEMAS[version]["$defs"][DEF]
                self.assertEqual(set(d["properties"]), SLOT | ADDED)
                self.assertEqual(set(d["required"]), SLOT)
                self.assertIs(d["additionalProperties"], False)

    def test_v4_and_v5_carry_the_same_definition(self):  # A1062
        self.assertEqual(SCHEMAS["record-event.v4.json"]["$defs"][DEF], SCHEMAS["record-event.v5.json"]["$defs"][DEF])

    def test_mode_is_the_tier_gates_need_and_never_a_handoff(self):  # a handoff never dispatches
        p = SCHEMAS["record-event.v4.json"]["$defs"][DEF]["properties"]
        self.assertEqual(p["mode"]["enum"], ["AUTONOMOUS", "APPROVED"])
        self.assertEqual(p["qualified_tier"]["enum"], ["A", "B", "C"])
        for name in ("qualification_current", "correction", "rests_on_absence"):
            self.assertEqual(p[name]["type"], "boolean")
        self.assertEqual(p["decision_id"]["$ref"], "https://contracts.noema.invalid/common.v1.json#/$defs/DecisionId")

    def test_the_writer_writes_4_6(self):
        self.assertEqual(json.loads(TABLE.read_text(encoding="utf-8"))["versions"]["EFFECT_SLOT_DISPATCHED"], {"schema_version": "4.6", "payload": DEF})


class Payloads(unittest.TestCase):
    def test_a_4_1_payload_and_a_4_6_payload_are_valid(self):
        for version in ("record-event.v4", "record-event.v5"):
            with self.subTest(version):
                self.assertEqual(errs(version, slot()), [])
                self.assertEqual(errs(version, full()), [])

    def test_wrong_values_and_extra_members_are_refused(self):
        for bad in ({"mode": "HANDOFF"}, {"mode": "autonomous"}, {"qualified_tier": "D"}, {"qualification_current": "yes"}, {"correction": 1}, {"rests_on_absence": None},
                    {"decision_id": "grt_01SYNTHETIC"}, {"absence": None}, {"amount_minor": 1}):
            with self.subTest(bad):
                self.assertNotEqual(errs("record-event.v4", {**full(), **bad}), [])

    def test_the_minor_is_described_in_the_file(self):
        description = SCHEMAS["record-event.v4.json"]["description"]
        for needle in ("Minor 4.6", "A1662", "EFFECT_SLOT_DISPATCHED", "rests_on_absence", "COMPENSATING"):
            self.assertIn(needle, description)


if __name__ == "__main__":
    unittest.main()
