"""A1440 (amends A1090 in part; REQ-AUD-003, REQ-EXE-009, REQ-EXE-010; INV-31, INV-34, INV-37): the body of a governed run validates against reconstruction.v4 and, for everything
v3 can name, against reconstruction.v3. The golden file is written by the Go view (services/core/record/reconstruct/testdata/governed_body.v4.json): it holds the effect slot's
reserved, dispatched, unknown, applied and released events and the work order, in AUTHORITY, beside the dispatch and the receipt in ACTION. SYNTHETIC fixtures only (AGENT-25)."""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, StrictValidator  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
GOLDEN = ROOT / "services" / "core" / "record" / "reconstruct" / "testdata" / "governed_body.v4.json"
V7_ONLY = {"DECISION_MADE", "SIGNING_OUTAGE_RECOVERED"}
SLOT_TYPES = {"EFFECT_SLOT_RESERVED", "EFFECT_SLOT_DISPATCHED", "EFFECT_SLOT_APPLIED", "EFFECT_SLOT_UNKNOWN", "EFFECT_SLOT_RELEASED", "WORK_ORDER_ISSUED"}


def errors(name, body, widen=False):
    schema = copy.deepcopy(SCHEMAS[name])
    if widen:  # the governed event types exist only in record-event.v4: widen the two members that name them, keep every other rule of v3 (sections included)
        schema["properties"]["events"]["items"] = {}
        schema["properties"]["timeline"]["items"] = {}
    return list(StrictValidator(schema, registry=REGISTRY).iter_errors(body))


class GovernedBody(unittest.TestCase):
    def setUp(self):
        self.body = json.loads(GOLDEN.read_text())

    def test_the_body_validates_against_reconstruction_v4(self):
        # v4's bytes are pinned (test_ben39_p11, AGENT-15): the payloads of the events that record-event minors 4.16 and 4.18 added are bound by reconstruction.v7 only (TRU-RELEASE-2b, A2382), so v4 reads the body without them and v7 reads it whole.
        body = {**self.body, "payloads": [p for p in self.body["payloads"] if p["event_type"] not in V7_ONLY]}
        self.assertEqual([e.message for e in errors("reconstruction.v4.json", body)], [])
        # v5 and later refuse a POLICY_EVALUATED timeline entry (A2382, ruling 4 of 28 Dec 2026): the golden of the reader holds one, so v7 reads the timeline and the payloads without it
        v7 = {**self.body, "schema_version": "7.0", "timeline": [t for t in self.body["timeline"] if t["event_type"] != "POLICY_EVALUATED"],
              "payloads": [p for p in self.body["payloads"] if p["event_type"] != "POLICY_EVALUATED"]}
        self.assertEqual([e.message for e in errors("reconstruction.v7.json", v7)], [])

    def test_the_sections_validate_against_reconstruction_v3(self):
        body = {k: v for k, v in self.body.items() if k != "payloads"}  # payloads are v4 only
        self.assertEqual([e.message for e in errors("reconstruction.v3.json", body, widen=True)], [])

    def test_the_slot_events_and_the_work_order_are_in_authority_and_never_in_action(self):
        type_of = {e["event_id"]: e["event_type"] for e in self.body["events"]}
        sections = {s["kind"]: s["items"] for s in self.body["sections"]}
        self.assertEqual({type_of[i["record_event_id"]] for i in sections["AUTHORITY"]} & SLOT_TYPES, SLOT_TYPES)
        self.assertEqual({type_of[i["record_event_id"]] for i in sections["ACTION"]} & SLOT_TYPES, set())


if __name__ == "__main__":
    unittest.main()
