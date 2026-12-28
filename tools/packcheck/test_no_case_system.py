"""EXE-16 (A2307 to A2309; INV-05, INV-14): the shipped fintech pack holds none of the four capabilities of a case system (escalate, add evidence, route, log a reference), under any name, in any field. SYNTHETIC.
A handoff lives in the console and the Record, not in a capability. A pack that wants one of these writes to a system of work items and is a fixture (packs/fixtures/workitems), not the shipped pack.
Usage: python3 -I tools/packcheck/test_no_case_system.py"""
import json
import unittest
from pathlib import Path

PACK = Path(__file__).resolve().parents[2] / "packs" / "fintech_v1.json"
CASE_SYSTEM = ("fin.cap.create_escalation_case", "fin.cap.record_investigation_evidence", "fin.cap.route_to_internal_owner", "fin.cap.log_complaint_reference")


class TheShippedPackHasNoCaseSystem(unittest.TestCase):
    def test_none_of_the_four_capabilities_is_in_the_pack_anywhere(self) -> None:
        text = PACK.read_text(encoding="utf-8")
        self.assertEqual([c for c in CASE_SYSTEM if c in text], [])

    def test_none_of_them_is_a_listed_capability(self) -> None:
        listed = {c["capability_id"] for c in json.loads(PACK.read_text(encoding="utf-8"))["capabilities"]}
        self.assertEqual(sorted(listed & set(CASE_SYSTEM)), [])


if __name__ == "__main__":
    unittest.main()
