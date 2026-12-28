"""TRU-06, record-event.v4 minor 4.12 (rulings A1862, A1887, A1863, A1828, Interim; PERD 23.5, 32.1, 32.2, REQ-TRU-006, REQ-AUD-001; INV-16, INV-21; AGENT-15): the payload of SLA_EVALUATED.

sla-evaluated-payload.v2 is v1 without the routing: no priority, no owner_queue, no priority_raised and no reroute. Priority routing stays in the pack and is never in the Record. The clock, its label, the phase
and the times are v1's, unchanged. record-event.v4 defines the same payload at 4.12, v5 byte for byte (A1062), and v6 with its references read from common.v3 (A1828). SYNTHETIC data only (AGENT-25)."""
import copy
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
LEGACY = json.loads((ROOT / "contracts" / "legacy-versions.json").read_text(encoding="utf-8"))["legacy"]

TYPE = "SLA_EVALUATED"
PAYLOAD = "SlaEvaluatedPayload"
VERSIONS = ("v4", "v5", "v6")
V1, V2 = "sla-evaluated-payload.v1", "sla-evaluated-payload.v2"
ROUTING = {"owner_queue": "SYNTHETIC_QUEUE", "priority": "HIGH", "priority_raised": True, "reroute": True}
TIMES = ("started_at", "deadline_at", "remaining")
RUNNING = {"clock_id": "syn.clock.test_72h", "label": "SYNTHETIC", "phase": "RUNNING", "started_at": 1000, "deadline_at": 260200, "elapsed": 100, "remaining": 259100}
NOT_STARTED = {"clock_id": "syn.clock.test_72h", "label": "SYNTHETIC", "phase": "NOT_STARTED", "elapsed": 0}


def defs(version):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


class SlaEvaluated(unittest.TestCase):
    def setUp(self):
        self.assertTrue(V2 + ".json" in SCHEMAS, "contracts/schemas/sla-evaluated-payload.v2.json does not exist (A1887)")
        for version in VERSIONS:
            self.assertTrue(PAYLOAD in defs(version), f"record-event.{version} defines no payload for {TYPE} (A1862, A1887)")

    def forms(self):
        yield V2, validator_for(V2, SCHEMAS, REGISTRY)
        for version in VERSIONS:
            yield version, validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, PAYLOAD)

    def admitted(self, doc):
        for name, v in self.forms():
            self.assertEqual([e.message for e in v.iter_errors(doc)], [], f"{name} refuses {doc}")

    def refused(self, doc):
        for name, v in self.forms():
            self.assertNotEqual(list(v.iter_errors(doc)), [], f"{name} admits {doc}")


class NoRouting(SlaEvaluated):
    def test_no_payload_holds_a_queue_a_priority_or_a_reroute(self):  # A1862: they leave before the first event is written
        for base in (RUNNING, NOT_STARTED):
            self.admitted(base)
            for member, value in ROUTING.items():
                with self.subTest(member=member, phase=base["phase"]):
                    self.refused(dict(base, **{member: value}))
            self.refused(dict(base, **ROUTING))

    def test_no_schema_names_them(self):  # and no member's name suggests one, whatever it is called
        for node in (SCHEMAS[V2 + ".json"], *(defs(v)[PAYLOAD] for v in VERSIONS)):
            for member in node["properties"]:
                self.assertNotRegex(member, r"queue|priority|route|owner|team")

    def test_v2_is_v1_without_the_routing_and_nothing_else(self):  # the clock, label, phase, times, elapsed and remaining time are kept as they were
        v1, v2 = SCHEMAS[V1 + ".json"], SCHEMAS[V2 + ".json"]
        kept = {k: v for k, v in v1["properties"].items() if k not in ROUTING}
        self.assertEqual(v2["properties"], json.loads(json.dumps(kept).replace("/common.v1.json", "/common.v3.json")))  # common.v1 is legacy (A1383); PackId is the same in both
        pack_id = [SCHEMAS[f"common.{v}.json"]["$defs"]["PackId"]["pattern"] for v in ("v1", "v3")]
        self.assertEqual(pack_id[0], pack_id[1])
        self.assertEqual(v2["required"], [r for r in v1["required"] if r not in ROUTING])
        phase_rule = v1["allOf"][0]
        self.assertEqual({k: v2[k] for k in ("if", "then", "else")}, phase_rule)
        self.assertIs(v2["additionalProperties"], False)


class TheMinor(SlaEvaluated):
    def test_the_table_names_the_minor_and_the_payload(self):  # A1136: a writer of the type puts 4.12 on it
        self.assertEqual(TABLE[TYPE], {"schema_version": "4.12", "payload": PAYLOAD})
        self.assertEqual(drift.PAYLOAD_MINOR[PAYLOAD], "4.12")

    def test_it_adds_no_event_type(self):
        self.assertIn(TYPE, SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"])
        self.assertNotIn(TYPE, drift.MINOR_EVENT_TYPES)

    def test_the_definition_is_the_file(self):  # one payload, two places: they cannot part unseen
        keys = ("type", "properties", "required", "additionalProperties", "if", "then", "else")
        self.assertEqual({k: defs("v6")[PAYLOAD][k] for k in keys}, {k: SCHEMAS[V2 + ".json"][k] for k in keys})

    def test_v5_and_v6_carry_it(self):  # A1062, A1828
        self.assertEqual(defs("v5")[PAYLOAD], defs("v4")[PAYLOAD])
        self.assertEqual(json.dumps(defs("v6")[PAYLOAD]), json.dumps(defs("v4")[PAYLOAD]).replace("/common.v1.json", "/common.v3.json"))

    def test_each_description_names_the_minor(self):
        for version in VERSIONS:
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in ("Minor 4.12", "A1862", TYPE, PAYLOAD):
                with self.subTest(version=version, needle=needle):
                    self.assertIn(needle, text)

    def test_v1_is_legacy_and_unchanged_for_its_readers(self):  # A1383, A1859: stored history is never rewritten
        self.assertEqual(LEGACY[f"contracts/schemas/{V1}.json"]["superseded_by"], f"contracts/schemas/{V2}.json")
        old = dict(RUNNING, priority="HIGH", owner_queue="SYNTHETIC_QUEUE", priority_raised=True, reroute=True)
        self.assertEqual(list(validator_for(V1, SCHEMAS, REGISTRY).iter_errors(old)), [])


class ThePayload(SlaEvaluated):
    def test_every_phase_after_the_start_names_its_three_times(self):  # INV-16: never assumed
        for phase in ("RUNNING", "AT_RISK", "BREACHED"):
            self.admitted(dict(RUNNING, phase=phase))
            for member in TIMES:
                with self.subTest(phase=phase, member=member):
                    doc = dict(RUNNING, phase=phase)
                    del doc[member]
                    self.refused(doc)

    def test_a_clock_not_started_names_no_time_and_no_elapsed_time(self):
        for member in TIMES:
            self.refused(dict(NOT_STARTED, **{member: 0}))
        self.refused(dict(NOT_STARTED, elapsed=1))

    def test_a_required_member_may_not_be_left_out(self):
        for member in ("clock_id", "label", "phase", "elapsed"):
            with self.subTest(member):
                doc = copy.deepcopy(RUNNING)
                del doc[member]
                self.refused(doc)

    def test_the_label_says_synthetic(self):  # AGENT-25, SoT 50.2: the label is required and never free text
        for label in (None, "", "synthetic", "REAL"):
            self.refused(dict(RUNNING, label=label))

    def test_times_are_whole_seconds(self):  # PERD 32.1
        for member in (*TIMES, "elapsed"):
            for value in (-1, 1.5, "1", None, True, 9007199254740992):
                with self.subTest(member=member, value=value):
                    self.refused(dict(RUNNING, **{member: value}))


if __name__ == "__main__":
    unittest.main()
