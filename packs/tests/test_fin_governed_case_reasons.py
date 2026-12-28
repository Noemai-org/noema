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


class AnEscalationOfAnyNodeHasAConsoleQueue(unittest.TestCase):
    """REQ-TRU-010, A660, A2309: the queue of an escalation was named by the clock phase of the node's trust profile. The pack has no clock now, so the console's queue comes from the pack's handoff routes
    alone, and no profile names a clock the pack does not have."""

    def test_the_pack_routes_nothing_runnable_to_a_queue_it_allows(self):
        routes = {r["reason_code"]: r["owner_queue"] for r in PACK["handoff_routes"]}
        self.assertIn("NO_RUNNABLE_CAPABILITY", routes)
        self.assertLessEqual(set(routes.values()), set(PACK["routing_allowlist"]))

    def test_no_profile_names_a_clock(self):
        self.assertEqual([[]] * len(PACK["trust_profiles"]), [t["clocks"] for t in PACK["trust_profiles"]])


