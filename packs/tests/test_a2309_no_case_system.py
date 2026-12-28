"""A2309, A2307 (SoT 0.4; REQ-CAP-001, REQ-CAP-002, REQ-TRU-010; INV-05, AGENT-03): the `fin` pack has no system of cases. It declares no action on one, no source, entity, outcome, rule, reason,
label or graph of one, and it hands a matter to a person in the console alone. What the pack forbids on such a system stays forbidden: a removed action is no reason to permit another.
Run: python -m unittest discover -s packs/tests. All data is SYNTHETIC.
"""
import json
import re
import unittest
from pathlib import Path

PACKS = Path(__file__).resolve().parents[1]
PACK = json.loads((PACKS / "fintech_v1.json").read_text(encoding="utf-8"))
REMOVED = ("fin.cap.create_escalation_case", "fin.cap.record_investigation_evidence", "fin.cap.route_to_internal_owner", "fin.cap.log_complaint_reference")
FORBIDDEN = ("fin.cap.close_or_resolve_case", "fin.cap.modify_sla_or_regulatory_clock", "fin.cap.edit_or_delete_evidence", "fin.cap.downgrade_case_priority")
WORDS = re.compile("|".join([re.escape(c.rsplit(".", 1)[1]) for c in REMOVED] + ["case_system", "case_opened", "case_routed", "evidence_recorded", "complaint_logged", "complaint_ref",
                                                                                "open_case_exists", "complaint_needs_confirmation", "case_dedupe", "permit_case_writes", "permit_routing", "permit_complaint"]))
# The frozen pack of the recorded G1 compile run and the files of its own suite: a record of what was, never edited.
FROZEN = {"fintech_g1_compile.json"}


class NoCaseSystem(unittest.TestCase):
    def test_the_pack_declares_no_action_on_a_case_system(self) -> None:
        self.assertEqual([], sorted(set(REMOVED) & {c["capability_id"] for c in PACK["capabilities"]}))
        self.assertEqual([], PACK.get("archetype_bindings", []))

    def test_every_write_the_pack_permits_is_on_the_core_ledger(self) -> None:
        writes = {c["capability_id"]: c for c in PACK["capabilities"] if not c["prohibited"] and not c["risk_class"].startswith("R0")}
        self.assertEqual(sorted(writes), ["fin.cap.place_dispute_hold", "fin.cap.refund_unmatched_charge", "fin.cap.reverse_failed_debit"])
        for name, c in writes.items():
            self.assertEqual((c["adapter_binding"]["connector_ref"], c["verification"]["source"]), ("fin_core_ledger", "fin.src.core_ledger"), name)

    def test_the_four_actions_nobody_may_take_are_still_forbidden(self) -> None:  # INV-05, REQ-CAP-002: a safety entry is never removed with the system it is about
        caps = {c["capability_id"]: c for c in PACK["capabilities"]}
        rule = next(r for r in PACK["policy"]["rules"] if r["class"] == "PROHIBITION")
        for cap in FORBIDDEN:
            self.assertTrue(caps[cap]["prohibited"], cap)
            self.assertNotIn("adapter_binding", caps[cap])
            self.assertIn(cap, rule["applies_to"])

    def test_a_matter_goes_to_a_person_in_the_console_alone(self) -> None:
        self.assertEqual(PACK["handoff"], {"steps": [], "destinations": ["CONSOLE"], "destination_has_status": False})

    def test_no_clock_is_declared_without_a_source_for_its_start(self) -> None:  # the clock started from the case system's own complaint: with no such record nobody can say when it started (INV-19)
        self.assertEqual([], PACK["clocks"])
        self.assertEqual([], [c for p in PACK["trust_profiles"] for c in p["clocks"]])
        self.assertNotIn("anchor_entities", json.loads((PACKS / "fintech/limits/trust_limits.json").read_text(encoding="utf-8")))

    def test_no_file_of_the_pack_names_the_case_system(self) -> None:
        files = [PACKS / "fintech_v1.json", *(p for d in ("fintech", "schemas/fin") for p in sorted((PACKS / d).rglob("*.json")))]
        self.assertGreater(len(files), 20)
        found = {str(p.relative_to(PACKS)): sorted(set(WORDS.findall(p.read_text(encoding="utf-8")))) for p in files if p.name not in FROZEN}
        self.assertEqual({}, {k: v for k, v in found.items() if v})


if __name__ == "__main__":
    unittest.main()
