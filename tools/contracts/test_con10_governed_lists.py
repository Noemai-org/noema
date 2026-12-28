"""CON-10, governed-write lists (PERD v1.34 REQ-EXE-009, REQ-VER-007, REQ-CAP-007, REQ-AUD-008; SoT v1.13 INV-31, INV-32, INV-34, INV-37, INV-38; rulings A870, A871, A879; AGENT-15):
enums.v2 (the effect state, finality, slot state and the five gate names) and record-event.v4 (sixteen new Record event types). Each is a new version beside the old, which is not edited (a test pins
its bytes). The value lists are typed here from the Architect's rulings, not read from the schemas. SYNTHETIC fixtures only (AGENT-25)."""
import copy
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import drift  # noqa: E402
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"

PINNED = {
    "enums.v1.json": "e386e519961c9239d36cf43148d1a5a3c1192be5990af9243a087691663df03f",
    "record-event.v3.json": "27357ec579db94c35a0abc28d144856419a5d3c3fd9f8a547cc8c1470a9d6228",
    "reconstruction.v3.json": "6ce857fcde6ae8e0c9fb86b607075beb922e8e0807fa1e20429b6998421ae14a",
}
# A870 (state-registry section 11).
EFFECT_STATES = ["EFFECT_CONFIRMED", "EFFECT_ABSENT_CONFIRMED", "EFFECT_PENDING", "EFFECT_UNKNOWN", "CORRECTION_CONFIRMED", "CORRECTION_PENDING", "CONTRADICTORY", "ORDER_UNCERTAIN",
                 "INSUFFICIENT_EVIDENCE"]
FINALITY = ["IRREVOCABLE", "REVOCABLE_WITHIN", "UNDECLARED"]
SLOT_STATES = ["RESERVED", "DISPATCHED", "APPLIED", "UNKNOWN", "RELEASED"]
# A871.
GATES = ["ONE_REMEDY_PER_EFFECT", "NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE", "INDEPENDENT_VERIFICATION"]
# A870 plus A879 (sixteen; none is in record-event.v3).
NEW_EVENT_TYPES = ["EFFECT_SLOT_RESERVED", "EFFECT_SLOT_DISPATCHED", "EFFECT_SLOT_APPLIED", "EFFECT_SLOT_UNKNOWN", "EFFECT_SLOT_RELEASED", "APPROVAL_PACKET_ISSUED", "APPROVAL_GRANTED",
                   "APPROVAL_EXPIRED", "EXPOSURE_RESERVED", "EXPOSURE_RELEASED", "POST_REMEDY_WATCH_OPENED", "POST_REMEDY_WATCH_CLOSED", "INCIDENT_OPENED", "CONNECTOR_QUALIFIED",
                   "EXPOSURE_RECORDED", "WORK_ORDER_ISSUED"]
MINOR_EVENT_TYPES = ["TRIPWIRE_FIRED", "TRUST_REFUSED", "HANDOFF_OPENED", "POLICY_NO_RULE_MATCHED", "SIGNING_OUTAGE_RECOVERED"]  # SIGNING_OUTAGE_RECOVERED: minor 4.17 (A2133; test_sec24_record_event_v417.py); POLICY_NO_RULE_MATCHED: minor 4.14 (A2303; test_a2303_policy_no_rule_matched.py); HANDOFF_OPENED: minor 4.13 (A1891; test_exe18_record_event_v413.py); the others added by minor 4.9 (A1768, Interim; test_exe13_record_event_v49.py) and 4.11 (A205; test_tru14_record_event_v411.py), after the sixteen; drift.py MINOR_EVENT_TYPES


def errs(name, doc, definition=None):
    return list(validator_for(name, SCHEMAS, REGISTRY, definition).iter_errors(doc))


def fixtures(kind, name):
    return sorted((FIXTURES / kind / name).glob("*.json"))


def v4_event(**over):
    base = {"schema_version": "4.0", "tenant_id": "ten_demo", "correlation_id": "corr_4c21f9", "event_id": "recev_2001", "seq": 1,
            "prev_hash": "sha256:214fe86072737c56f28c9cabda0aa25914a680a82584aacf38bce57e7055e05c", "written_by": "core-execution", "actor": "core-execution",
            "event_type": "EFFECT_SLOT_RESERVED", "object_ref": "slot_01J9X3",
            "payload_hash": "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a", "at": "2026-12-05T09:47:50.100Z",
            "hash": "sha256:962b3ef5e2622467abaf0a4d7e8491c82869c44840306dcdc20d7d880b694d2f"}
    base.update(over)
    return base


class PreviousVersionsAreUntouched(unittest.TestCase):
    def test_bytes(self):  # AGENT-15
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((SCHEMA_DIR / name).read_bytes()).hexdigest(), digest)


class EnumsV2(unittest.TestCase):
    """A870, A871: enums.v1 plus the named lists (A870, A871, A889); a value of one list is never valid for another (OD-P-10)."""

    def test_the_definitions_are_v1_plus_the_four_lists(self):
        v1, v2 = SCHEMAS["enums.v1.json"]["$defs"], SCHEMAS["enums.v2.json"]["$defs"]
        for name, definition in v1.items():
            with self.subTest(name):
                self.assertEqual(v2[name], definition)
        self.assertEqual(sorted(set(v2) - set(v1)), ["ActorKind", "Assurance", "EffectState", "Finality", "GovernedWriteGate", "SlotState"])
        self.assertEqual(v2["EffectState"]["enum"], EFFECT_STATES)
        self.assertEqual(v2["Finality"]["enum"], FINALITY)
        self.assertEqual(v2["SlotState"]["enum"], SLOT_STATES)
        self.assertEqual(v2["GovernedWriteGate"]["enum"], GATES)

    def test_a_value_of_one_list_is_not_valid_for_another(self):
        self.assertNotEqual(errs("enums.v2", "UNKNOWN", "EffectState"), [])  # a slot state, not an effect state
        self.assertEqual(errs("enums.v2", "UNKNOWN", "SlotState"), [])
        self.assertNotEqual(errs("enums.v2", "EFFECT_UNKNOWN", "SlotState"), [])
        self.assertNotEqual(errs("enums.v2", "UNDECLARED", "EffectState"), [])
        self.assertNotEqual(errs("enums.v2", "ORDER_UNCERTAIN", "Finality"), [])

    def test_each_list_has_accept_and_reject_fixtures(self):
        for definition in ("EffectState", "Finality", "SlotState", "GovernedWriteGate"):
            with self.subTest(definition):
                self.assertTrue([f for f in fixtures("valid", "enums.v2") if f.name.startswith(definition + "__accepts_")])
                self.assertTrue([f for f in fixtures("invalid", "enums.v2") if f.name.startswith(definition + "__rejects_")])

    def test_no_value_carries_an_amount_a_window_or_a_threshold(self):  # AGENT-16: those are pack data
        for name in ("EffectState", "Finality", "SlotState", "GovernedWriteGate"):
            for value in SCHEMAS["enums.v2.json"]["$defs"][name]["enum"]:
                self.assertRegex(value, r"^[A-Z_]+$")


class RecordEventV4(unittest.TestCase):
    """A870, A879: v3 plus sixteen event types and the major 4. Nothing else differs."""

    def test_the_types_are_v3_plus_the_sixteen(self):
        v3 = SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"]
        v4 = SCHEMAS["record-event.v4.json"]["$defs"]["RecordEventType"]["enum"]
        self.assertEqual(v4, v3 + NEW_EVENT_TYPES + MINOR_EVENT_TYPES)
        self.assertEqual((len(v3), len(v4)), (57, 78))  # 73 to 74: TRIPWIRE_FIRED at 4.9 (A1768); 74 to 75: TRUST_REFUSED at 4.11 (A205); 75 to 76: HANDOFF_OPENED at 4.13 (A1891); 76 to 77: POLICY_NO_RULE_MATCHED at 4.14 (A2303); 77 to 78: SIGNING_OUTAGE_RECOVERED at 4.17 (A2133)
        self.assertEqual(len(set(v4)), 78)

    def test_every_new_type_is_a_valid_v4_event_and_not_a_v3_event(self):
        for t in NEW_EVENT_TYPES:
            with self.subTest(t):
                self.assertEqual(errs("record-event.v4", v4_event(event_type=t)), [])
                self.assertNotEqual(errs("record-event.v3", v4_event(event_type=t, schema_version="3.0")), [])

    def test_the_major_is_four(self):
        self.assertNotEqual(errs("record-event.v4", v4_event(schema_version="3.0")), [])
        self.assertEqual(errs("record-event.v4", v4_event(schema_version="4.7")), [])
        self.assertNotEqual(errs("record-event.v3", v4_event()), [])

    def test_every_valid_v3_event_is_a_valid_v4_event_with_the_major_bumped(self):
        for f in fixtures("valid", "record-event.v3"):
            with self.subTest(f.name):
                doc = json.loads(f.read_text())
                doc["schema_version"] = "4.0"
                self.assertEqual(errs("record-event.v4", doc), [])

    def test_the_rest_of_the_v3_rules_still_hold(self):
        for bad in (v4_event(actor="free text"), v4_event(written_by="someone-else", actor="someone-else"), v4_event(extra="x"),
                    v4_event(event_type="GRANT_VOIDED"), v4_event(event_type="EFFECT_SLOT_FREED")):
            with self.subTest(str(bad)[:60]):
                self.assertNotEqual(errs("record-event.v4", bad), [])
        gv = v4_event(event_type="GRANT_VOIDED", reason="EXPIRED")
        self.assertEqual(errs("record-event.v4", gv), [])
        self.assertNotEqual(errs("record-event.v4", dict(gv, reason="NOT_A_REASON")), [])

    def test_the_three_exposure_events_and_the_work_order_are_distinct_types(self):  # A879: one writer each
        v4 = SCHEMAS["record-event.v4.json"]["$defs"]["RecordEventType"]["enum"]
        for t in ("EXPOSURE_RESERVED", "EXPOSURE_RELEASED", "EXPOSURE_RECORDED", "WORK_ORDER_ISSUED"):
            self.assertEqual(v4.count(t), 1)


def descriptor(**over):
    base = json.loads((FIXTURES / "valid" / "capability-descriptor.v3" / "write_inverse_capability.json").read_text())
    base["revalidation_reads"] = [{"name": "subject_resource.status", "comparison": "EQUALS_GRANT"}]
    base.update(over)
    return base


class DescriptorV3AdapterBindingAndRevalidation(unittest.TestCase):
    """A869: `adapter_binding` is {connector_ref, command, param_map}; each `revalidation_reads` entry is {name, comparison} with comparison EQUALS_GRANT or IN_SET. A write without a fresh value is
    refused by the code that reads it; the schema only fixes the shape. capability-descriptor.v3 is not merged, so it is completed in place (the v2 bytes stay pinned)."""

    def test_the_two_comparisons_are_valid(self):
        for cmp in ("EQUALS_GRANT", "IN_SET"):
            with self.subTest(cmp):
                self.assertEqual(errs("capability-descriptor.v3", descriptor(revalidation_reads=[{"name": "balance.available", "comparison": cmp}])), [])

    def test_a_bare_string_a_third_comparison_or_a_missing_one_is_refused(self):
        for bad in (["subject_resource.status"], [{"name": "x", "comparison": "NEAR"}], [{"name": "x"}], [{"comparison": "IN_SET"}], [{"name": "x", "comparison": "IN_SET", "fallback": 1}],
                    [{"name": "x", "comparison": "in_set"}]):
            with self.subTest(str(bad)):
                self.assertNotEqual(errs("capability-descriptor.v3", descriptor(revalidation_reads=bad)), [])

    def test_the_adapter_binding_has_exactly_three_members(self):
        binding = {"connector_ref": "ledger.primary", "command": "ledger.reverse", "param_map": {"original": "original_ref", "amount": "amount_minor"}}
        self.assertEqual(errs("capability-descriptor.v3", descriptor(adapter_binding=binding)), [])
        for name, bad in (("extra", dict(binding, credential="x")), ("no connector", {k: v for k, v in binding.items() if k != "connector_ref"}),
                          ("no command", {k: v for k, v in binding.items() if k != "command"}), ("no map", {k: v for k, v in binding.items() if k != "param_map"}),
                          ("command upper", dict(binding, command="Ledger.Reverse")), ("map value not a name", dict(binding, param_map={"a": "has space"})),
                          ("map value a number", dict(binding, param_map={"a": 1})), ("empty command", dict(binding, command=""))):
            with self.subTest(name):
                self.assertNotEqual(errs("capability-descriptor.v3", descriptor(adapter_binding=bad)), [])

    def test_a_prohibited_capability_has_no_adapter_binding(self):  # INV-05, BD-08: no adapter and no callable path
        doc = json.loads((FIXTURES / "valid" / "capability-descriptor.v3" / "prohibited_no_compensation.json").read_text())
        self.assertEqual(errs("capability-descriptor.v3", doc), [])
        doc["adapter_binding"] = {"connector_ref": "ledger.primary", "command": "ledger.reverse", "param_map": {}}
        self.assertNotEqual(errs("capability-descriptor.v3", doc), [])


class DriftGuard(unittest.TestCase):
    """The drift guard binds enums.v2 to the registry's section 11 and record-event.v4 to the registry's event-type row (A870)."""

    def test_the_committed_contracts_agree_with_the_vendored_registry(self):
        self.assertEqual(drift.check(SCHEMAS, REGISTRY), [])

    def test_a_missing_event_type_is_found(self):
        schemas = copy.deepcopy(SCHEMAS)
        schemas["record-event.v4.json"]["$defs"]["RecordEventType"]["enum"].remove("WORK_ORDER_ISSUED")
        self.assertTrue([p for p in drift.check(schemas, REGISTRY) if "WORK_ORDER_ISSUED" in p])

    def test_a_changed_list_is_found(self):
        schemas = copy.deepcopy(SCHEMAS)
        schemas["enums.v2.json"]["$defs"]["Finality"]["enum"].append("MAYBE")
        self.assertTrue([p for p in drift.check(schemas, REGISTRY) if "Finality" in p])
        schemas = copy.deepcopy(SCHEMAS)
        schemas["enums.v2.json"]["$defs"]["GovernedWriteGate"]["enum"].remove("AUTHORITATIVE_ABSENCE")
        self.assertTrue([p for p in drift.check(schemas, REGISTRY) if "GovernedWriteGate" in p])


if __name__ == "__main__":
    unittest.main()
