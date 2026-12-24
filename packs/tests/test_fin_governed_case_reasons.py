"""A1400 (GW1): every governed fin step carries a case reason as pack data, and the connector never receives it. Run: python -m unittest discover -s packs/tests

Proves REQ-IDM-001 (the key's reason code, PERD 27.2, A916) and INV-14 for the three governed steps. SYNTHETIC. Red first: formKeyFields refuses a step that names no case reason of the pack.
"""
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
PACK = json.loads((ROOT / "packs" / "fintech_v1.json").read_text(encoding="utf-8"))
GRAPHS = ("g4_reverse", "g5_refund", "g6_hold")
BINDING = json.loads((ROOT / "services" / "core" / "adapters" / "vellum" / "binding.json").read_text(encoding="utf-8"))
CODES = {r["code"] for r in PACK["case_reasons"]}


def write_steps():
    for g in GRAPHS:
        graph = json.loads((ROOT / "packs" / "fintech" / "graph" / f"{g}.json").read_text(encoding="utf-8"))
        for n in graph["nodes"]:
            if n["kind"] == "WRITE":
                yield g, n


class GovernedStepsCarryACaseReason(unittest.TestCase):
    def test_there_are_three_governed_steps(self):
        self.assertEqual(len(list(write_steps())), 3)

    def test_each_step_names_a_case_reason_of_the_pack_as_a_const(self):
        for g, n in write_steps():
            reasons = [p for p in n["params"] if p["name"] == "reason_code"]
            self.assertEqual(len(reasons), 1, g)
            self.assertIn(reasons[0].get("const"), CODES, g)

    def test_the_three_reasons_are_distinct(self):
        values = [next(p["const"] for p in n["params"] if p["name"] == "reason_code") for _, n in write_steps()]
        self.assertEqual(len(set(values)), 3)

    def test_the_capability_input_schema_allows_the_field_and_the_connector_drops_it(self):
        caps = {c["capability_id"]: c for c in PACK["capabilities"]}
        for g, n in write_steps():
            schema = json.loads((ROOT / "packs" / "fintech" / caps[n["capability_id"]]["input_schema"].removeprefix("fintech/")).read_text(encoding="utf-8"))
            self.assertIn("reason_code", schema["properties"], g)
            self.assertNotIn("reason_code", schema.get("required", []), g)
            command = BINDING["commands"][n["capability_id"].rsplit(".", 1)[1]]
            self.assertIn("reason_code", command.get("drop", []), g)


class WriteNodesCanNameAnEscalationQueue(unittest.TestCase):
    """A1400 follow-up (GW1; REQ-TRU-010, A660): an escalation of a write node names its queue from the clock phase of the node's trust profile, so a profile with no clock leaves an ESCALATE of that node with no queue
    and the investigation unavailable. Red first: the three write nodes' profiles list none."""

    def test_the_trust_profile_of_each_write_node_lists_the_pack_clock_the_investigate_node_lists(self):
        profiles = {t["profile_id"]: t for t in PACK["trust_profiles"]}
        nodes = {n["node_id"]: n for n in PACK["intent_nodes"]}
        want = profiles[nodes["fin.payments.exception.investigate"]["trust_profile"]]["clocks"]
        self.assertTrue(want)
        for name in ("fin.payments.failed_debit.reverse", "fin.payments.unmatched_charge.refund", "fin.payments.disputed_transaction.hold"):
            self.assertEqual(profiles[nodes[name]["trust_profile"]]["clocks"], want, name)
