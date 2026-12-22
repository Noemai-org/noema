"""REC-16, record-event.v4 minor 4.3 (A1090, A1101; REQ-AUD-008, REQ-EXE-010, REQ-CAP-007; INV-34, INV-37; AGENT-15): the payloads of CONNECTOR_QUALIFIED and WORK_ORDER_ISSUED.

The two event types are in the v4 enum since 4.0 (A870); this minor defines what each carries, in the pattern of 4.1 and 4.2 (a `$defs` member; a fixture named `<Def>__<case>.json` targets it), and
carries the two definitions into record-event.v5 byte for byte, as v5 is v4 plus the four named changes (A1062). The chain writer is untouched. SYNTHETIC fixtures only (AGENT-25)."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
HASH = "sha256:" + "ab" * 32

QUALIFIED = "ConnectorQualifiedPayload"
QUALIFIED_MEMBERS = {"connector_id", "command", "tier", "qualified_at", "valid_until", "qualification_hash"}
ORDER = "WorkOrderIssuedPayload"
ORDER_MEMBERS = {"grant_id", "capability_id", "connector_id", "tier", "slot_key", "slot_epoch"}


def errs(version, definition, doc):
    return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, definition).iter_errors(doc))


def qualified():
    return {"connector_id": "synth-core", "command": "synth.cap.reverse_debit", "tier": "A", "qualified_at": "2026-12-09T10:00:00Z", "valid_until": "2026-12-10T10:00:00Z", "qualification_hash": HASH}


def order():
    return {"grant_id": "grt_synth0001", "capability_id": "synth.cap.reverse_debit", "connector_id": "synth-core", "tier": "C", "slot_key": "synth.slot.original_debit:synth.transaction:TX1", "slot_epoch": 1}


class TheDefinitions(unittest.TestCase):
    def test_each_is_a_closed_object_with_every_member_required(self):  # AGENT-15
        for version in ("v4", "v5"):
            for definition, members in ((QUALIFIED, QUALIFIED_MEMBERS), (ORDER, ORDER_MEMBERS)):
                with self.subTest(version=version, definition=definition):
                    d = SCHEMAS[f"record-event.{version}.json"]["$defs"][definition]
                    self.assertEqual(d["type"], "object")
                    self.assertEqual(set(d["properties"]), members)
                    self.assertEqual(set(d["required"]), members)
                    self.assertIs(d["additionalProperties"], False)

    def test_v5_carries_the_definitions_byte_for_byte(self):  # A1062
        for definition in (QUALIFIED, ORDER):
            self.assertEqual(SCHEMAS["record-event.v5.json"]["$defs"][definition], SCHEMAS["record-event.v4.json"]["$defs"][definition])

    def test_the_description_names_the_minor(self):
        text = SCHEMAS["record-event.v4.json"]["description"]
        for needle in ("4.3", "A1090", "CONNECTOR_QUALIFIED", "WORK_ORDER_ISSUED"):
            self.assertIn(needle, text)

    def test_the_tier_of_a_qualification_is_a_b_or_c_and_a_work_order_is_tier_c_only(self):  # INV-34, PERD REQ-EXE-010
        v4 = SCHEMAS["record-event.v4.json"]["$defs"]
        self.assertEqual(v4[QUALIFIED]["properties"]["tier"]["enum"], ["A", "B", "C"])
        self.assertEqual(v4[ORDER]["properties"]["tier"]["enum"], ["C"])


class TheQualifiedPayload(unittest.TestCase):
    def test_valid_and_each_tier(self):
        for version in ("v4", "v5"):
            for tier in "ABC":
                with self.subTest(version=version, tier=tier):
                    self.assertEqual(errs(version, QUALIFIED, dict(qualified(), tier=tier)), [])

    def test_refusals(self):
        bad = {"tier": "D", "qualification_hash": "sha256:xyz", "valid_until": "tomorrow", "connector_id": "Has Space", "command": "BAD"}
        for member, value in bad.items():
            with self.subTest(member):
                self.assertNotEqual(errs("v4", QUALIFIED, dict(qualified(), **{member: value})), [])
        for extra in ("note", "amount", "signature", "missing_guarantees"):
            with self.subTest(extra):
                self.assertNotEqual(errs("v4", QUALIFIED, dict(qualified(), **{extra: "x"})), [])  # INV-05, AGENT-09: the event names the record by hash, it does not copy it

    def test_a_member_may_not_be_left_out(self):
        for member in QUALIFIED_MEMBERS:
            with self.subTest(member):
                doc = qualified()
                del doc[member]
                self.assertNotEqual(errs("v4", QUALIFIED, doc), [])


class TheWorkOrderPayload(unittest.TestCase):
    def test_valid(self):
        for version in ("v4", "v5"):
            with self.subTest(version):
                self.assertEqual(errs(version, ORDER, order()), [])

    def test_refusals(self):
        bad = {"tier": "A", "slot_epoch": 0, "slot_key": "has space", "grant_id": "x", "capability_id": "BAD"}
        for member, value in bad.items():
            with self.subTest(member):
                self.assertNotEqual(errs("v4", ORDER, dict(order(), **{member: value})), [])
        for extra in ("instructions", "amount", "currency", "assignee"):
            with self.subTest(extra):
                self.assertNotEqual(errs("v4", ORDER, dict(order(), **{extra: "x"})), [])  # no money, no free text

    def test_a_member_may_not_be_left_out(self):
        for member in ORDER_MEMBERS:
            with self.subTest(member):
                doc = order()
                del doc[member]
                self.assertNotEqual(errs("v4", ORDER, doc), [])


if __name__ == "__main__":
    unittest.main()
