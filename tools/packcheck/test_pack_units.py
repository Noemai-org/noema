"""A946 (amends A905, A922; INV-14, AGENT-04; REQ-INT-001): packcheck refuses a pack.v2 that has a Quantity slot and no `units[]`. There is no fallback for v2; the transitional check of the gate
stays for a pack.v1 only. SYNTHETIC data. The base is the real pack, so a case can only fail for its stated reason."""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent.parent
FIN = ROOT / "packs" / "fintech_v1.json"


def fin() -> dict:
    return json.loads(FIN.read_text())


def as_v2(pack: dict, units=None) -> dict:
    pack = copy.deepcopy(pack)
    pack["schema_version"] = "2.0"
    if units is not None:
        pack["units"] = units
    return pack


UNITS = [{"code": "XYZ", "minor_exponent": 0, "display_patterns": ["{major} XYZ"]}]


class PackUnits(unittest.TestCase):
    def test_a_v2_pack_with_a_quantity_slot_and_no_units_is_refused(self):
        problems = checks.run(FIN, pack=as_v2(fin()))
        self.assertTrue(any(cat == "units" and "units" in msg for cat, msg in problems), problems)

    def test_the_refusal_names_the_slot_not_the_content(self):
        problems = checks.check_units(as_v2(fin()))
        self.assertEqual(len(problems), 1, problems)
        cat, msg = problems[0]
        self.assertEqual(cat, "units")
        self.assertIn("Quantity", msg)
        self.assertIn("amount", msg)

    def test_a_v2_pack_with_units_has_no_units_problem(self):
        self.assertEqual(checks.check_units(as_v2(fin(), UNITS)), [])

    def test_a_v2_pack_with_no_quantity_slot_needs_no_units(self):
        pack = as_v2(fin())
        for node in pack["intent_nodes"]:
            node["slots"] = [s for s in node["slots"] if s["type"] != "Quantity"]
        self.assertEqual(checks.check_units(pack), [])

    def test_a_v1_pack_keeps_the_fallback_and_is_not_refused(self):
        self.assertEqual(checks.check_units(fin()), [])
        self.assertEqual(checks.run(FIN), [])

    def test_a_v2_pack_is_checked_against_pack_v2_not_pack_v1(self):
        problems = checks.check_schema(as_v2(fin(), UNITS))
        self.assertFalse(any("schema_version" in msg for _, msg in problems), problems)


if __name__ == "__main__":
    unittest.main()
