"""EXE-16 (A1071, A1890, OD-P-341; PERD REQ-EXE-010, REQ-EXE-011; INV-34): what packcheck refuses in a capability's minimum connector tier. SYNTHETIC: each case is the fintech pack with a
minimum added in memory; the shipped pack is not changed, and the value used here is no proposal (AGENT-16).
Usage: python3 -I tools/packcheck/test_exe16_min_tier.py"""
import json
import sys
import unittest
from collections.abc import Callable
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402

PACK = Path(__file__).resolve().parent.parent.parent / "packs" / "fintech_v1.json"
EVIDENCE, CREATE, REFUND = "fin.cap.record_investigation_evidence", "fin.cap.create_escalation_case", "fin.cap.refund_unmatched_charge"


def cap(p: dict, cap_id: str) -> dict:
    return next(c for c in p["capabilities"] if c["capability_id"] == cap_id)


def tiered(cap_id: str = EVIDENCE) -> dict:
    p = json.loads(PACK.read_text(encoding="utf-8"))
    p["schema_version"] = "3.2"
    cap(p, cap_id)["adapter_binding"]["min_connector_tier"] = "B"
    return p


class MinimumTierRules(unittest.TestCase):
    def found(self, p: dict) -> list[str]:
        return [m for area, m in checks.run(PACK, pack=p) if area == "min_connector_tier"]

    def refused(self, want: str, p: dict, edit: Callable[[dict], object]) -> None:
        edit(p)
        self.assertTrue(any(want in m for m in self.found(p)), f"want {want!r} in {self.found(p)}")

    def test_a_sound_minimum_passes(self) -> None:
        self.assertEqual(checks.run(PACK, pack=tiered()), [])

    def test_a_governed_write_declares_its_minimum_in_one_place(self) -> None:
        p = tiered(REFUND)
        self.assertTrue(any("is a governed write" in m for _, m in checks.check_minimum_tiers(p)))
        self.assertNotEqual(checks.run(PACK, pack=p), [])  # the schema refuses the pair first

    def test_a_delivery_is_not_governed_by_tiers(self) -> None:  # A1890
        self.refused("DELIVER_HANDOFF", tiered(CREATE), lambda p: p.update(archetype_bindings=[{"capability_id": CREATE, "archetype": "DELIVER_HANDOFF"}]))

    def test_a_financial_or_access_consequence_needs_a_governed_write(self) -> None:  # INV-34
        for kind in ("financial", "access"):
            self.refused(f"a {kind} consequence", tiered(), lambda p, k=kind: cap(p, EVIDENCE)["consequence_profile"].update({k: "LOW"}))
            p = tiered()
            cap(p, EVIDENCE)["consequence_profile"].pop(kind)
            self.assertTrue(any(f"a {kind} consequence" in m for _, m in checks.check_minimum_tiers(p)), kind)
            self.assertNotEqual(checks.run(PACK, pack=p), [])  # the schema refuses it first


if __name__ == "__main__":
    unittest.main()
