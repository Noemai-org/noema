"""EXE-18 (A1857, A1858, A1868, A1884, A1890; PERD REQ-TRU-010, REQ-EXE-010; INV-05, INV-14): what packcheck refuses in a pack's handoff. A pack cannot label a refund, a hold or any other write
as a handoff. SYNTHETIC: each case is the fintech pack with a handoff added in memory; the shipped pack is not changed.
Usage: python3 -I tools/packcheck/test_exe18_handoff.py"""
import json
import sys
import unittest
from collections.abc import Callable
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402

PACK = Path(__file__).resolve().parent.parent.parent / "packs" / "fintech_v1.json"
DELIVER, EVIDENCE, REFERENCE = "fin.cap.create_escalation_case", "fin.cap.record_investigation_evidence", "fin.cap.log_complaint_reference"
REFUND, HOLD = "fin.cap.refund_unmatched_charge", "fin.cap.place_dispute_hold"


def handoff_pack() -> dict:
    p = json.loads(PACK.read_text(encoding="utf-8"))
    p["schema_version"] = "3.1"
    p["archetype_bindings"] = [{"capability_id": DELIVER, "archetype": "DELIVER_HANDOFF"}, {"capability_id": EVIDENCE, "archetype": "APPEND_EVIDENCE"},
                               {"capability_id": REFERENCE, "archetype": "LOG_REFERENCE"}]
    p["handoff"] = {"steps": steps(DELIVER, EVIDENCE, REFERENCE), "destinations": ["CONSOLE", "CONNECTOR"], "destination_has_status": True, "terminal_statuses": ["CLOSED"]}
    return p


def steps(*ids: str) -> list[dict]:
    return [{"capability_id": c} for c in ids]


def cap(p: dict, cap_id: str) -> dict:
    return next(c for c in p["capabilities"] if c["capability_id"] == cap_id)


def bind(p: dict, cap_id: str, kind: str, *step_ids: str) -> None:
    """Gives the archetype to another capability and, when steps are named, makes them the handoff's."""
    p["archetype_bindings"] = [b for b in p["archetype_bindings"] if b["archetype"] != kind] + [{"capability_id": cap_id, "archetype": kind}]
    if step_ids:
        p["handoff"]["steps"] = steps(*step_ids)


class HandoffRules(unittest.TestCase):
    def refused(self, want: str, edit: Callable[[dict], object]) -> None:
        doc = handoff_pack()
        edit(doc)
        found = checks.run(PACK, pack=doc)
        self.assertTrue(any(area == "handoff" and want in m for area, m in found), f"want {want!r} in {found}")

    def test_a_pack_with_a_sound_handoff_passes(self) -> None:
        self.assertEqual(checks.run(PACK, pack=handoff_pack()), [])

    def test_a_refund_labelled_as_a_handoff_step_is_refused(self) -> None:  # A1884
        self.refused("not bound to DELIVER_HANDOFF, APPEND_EVIDENCE or LOG_REFERENCE", lambda p: p["handoff"].update({"steps": steps(DELIVER, REFUND)}))

    def test_a_refund_bound_to_deliver_handoff_is_refused_though_it_declares_no_financial_consequence(self) -> None:  # A1890
        self.assertEqual(cap(handoff_pack(), REFUND)["consequence_profile"]["financial"], "NONE")
        self.refused("side_effect_class", lambda p: bind(p, REFUND, "DELIVER_HANDOFF", REFUND))
        self.refused("governed write", lambda p: bind(p, REFUND, "DELIVER_HANDOFF", REFUND))

    def test_a_hold_bound_to_deliver_handoff_is_refused(self) -> None:
        self.refused("governed write", lambda p: bind(p, HOLD, "DELIVER_HANDOFF", HOLD))
        self.refused("access consequence", lambda p: bind(p, HOLD, "DELIVER_HANDOFF", HOLD))

    def test_a_deliver_handoff_binding_is_held_to_its_rules_with_no_handoff_declared(self) -> None:
        self.refused("governed write", lambda p: (bind(p, REFUND, "DELIVER_HANDOFF"), p.pop("handoff")))

    def test_each_rule_of_a_deliver_handoff_capability_stands_alone(self) -> None:
        self.refused("side_effect_class", lambda p: cap(p, DELIVER).update({"side_effect_class": "UPDATES_RECORD"}))
        for level in ("financial", "access"):
            self.refused(f"{level} consequence", lambda p, level=level: cap(p, DELIVER)["consequence_profile"].update({level: "LOW"}))
        doc = handoff_pack()
        cap(doc, DELIVER)["prohibited"] = True  # the schema refuses this one first (a prohibited capability has no adapter); the rule stands by itself too
        self.assertTrue(any("is prohibited" in m for _, m in checks.check_handoff(doc)))

    def test_a_deliver_handoff_capability_that_declares_nothing_is_refused(self) -> None:
        doc = handoff_pack()
        for member in ("side_effect_class", "consequence_profile"):
            del cap(doc, DELIVER)[member]
        found = [m for _, m in checks.check_handoff(doc)]
        for want in ("side_effect_class", "financial consequence", "access consequence"):
            self.assertTrue(any(want in m for m in found), found)

    def test_a_step_of_another_archetype_is_refused(self) -> None:
        for kind in ("CREATE_WORK_ITEM", "ROUTE_WORK_ITEM"):
            self.refused("not bound to", lambda p, kind=kind: p["archetype_bindings"][1].update({"archetype": kind}))

    def test_a_write_that_is_not_plain_is_no_handoff_step_under_any_allowed_archetype(self) -> None:
        for kind in ("APPEND_EVIDENCE", "LOG_REFERENCE"):
            self.refused("governed write", lambda p, kind=kind: bind(p, REFUND, kind, DELIVER, REFUND))
        self.refused("financial consequence", lambda p: cap(p, REFERENCE)["consequence_profile"].update({"financial": "LOW"}))

    def test_a_step_the_pack_does_not_declare_is_refused(self) -> None:
        self.refused("not declared", lambda p: p["handoff"].update({"steps": steps(DELIVER, "fin.cap.not_declared")}))

    def test_a_connector_destination_has_exactly_one_deliver_handoff_step(self) -> None:
        self.refused("exactly one DELIVER_HANDOFF step", lambda p: p["handoff"].update({"steps": steps(EVIDENCE)}))
        self.refused("exactly one DELIVER_HANDOFF step", lambda p: p["handoff"].update({"steps": []}))

    def test_a_console_only_handoff_sends_nothing(self) -> None:  # A1868: the console item is built from the Record
        self.refused("CONNECTOR is not a destination", lambda p: p["handoff"].update({"destinations": ["CONSOLE"]}))
        doc = handoff_pack()
        doc["handoff"].update({"destinations": ["CONSOLE"], "steps": []})
        self.assertEqual(checks.run(PACK, pack=doc), [])


class HandoffTemplates(unittest.TestCase):
    def test_only_the_arrival_of_a_handoff_needs_no_text_for_the_person_who_asked(self) -> None:  # REQ-EXP-002
        packs, p = PACK.parent, handoff_pack()
        before = checks.required_template_keys(p, packs)
        arrived = dict(p["outcome_definitions"][0], outcome_id="fin.outcome.handoff.arrived", intent_nodes=[])
        p["outcome_definitions"].append(arrived)
        self.assertNotEqual(before, checks.required_template_keys(p, packs), "an outcome no delivery expects needs its texts, though no intent names it")
        cap(p, DELIVER)["expected_outcome"] = arrived["outcome_id"]
        self.assertEqual(before, checks.required_template_keys(p, packs))
        arrived["intent_nodes"] = [p["intent_nodes"][0]["node_id"]]
        self.assertNotEqual(before, checks.required_template_keys(p, packs), "an outcome of a request needs its texts")


if __name__ == "__main__":
    unittest.main()
