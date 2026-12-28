"""EXE-16, GW1 (A1229, A1320, A1333, A2309; REQ-EXE-011, REQ-EXE-010, REQ-CAP-002; INV-03, INV-05, INV-14): the fintech pack binds exactly three capabilities to a connector, the three governed writes on the
core ledger, and no other capability carries an adapter_binding.

Each param_map is read against the capability's own input schema: the binding table refuses a parameter outside the map (UNKNOWN_PARAMETER) and the connector refuses one it does not know.
Usage: python3 -I -m unittest discover -s packs/tests -p test_fin_adapter_binding.py"""
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PACK = ROOT / "packs" / "fintech_v1.json"

# GW1 (A1320, A1333): the tier gate reads their connector and command (REQ-EXE-010). Their parameter names are the capability's own input schema.
GOVERNED = {
    "fin.cap.reverse_failed_debit": ("fin_core_ledger", "reverse_failed_debit", ["original_ref", "amount_minor", "reason_code"]),
    "fin.cap.refund_unmatched_charge": ("fin_core_ledger", "refund_unmatched_charge", ["original_ref", "amount_minor", "reason_code"]),
    "fin.cap.place_dispute_hold": ("fin_core_ledger", "place_dispute_hold", ["original_ref", "reason_code"]),
}


def capabilities() -> dict[str, dict]:
    return {c["capability_id"]: c for c in json.loads(PACK.read_text(encoding="utf-8"))["capabilities"]}


class FinAdapterBinding(unittest.TestCase):
    def test_no_other_capability_is_bound(self) -> None:
        bound = sorted(c for c, d in capabilities().items() if "adapter_binding" in d)
        self.assertEqual(bound, sorted(GOVERNED))

    def test_the_governed_capabilities_are_bound_to_the_core_ledger(self) -> None:
        caps = capabilities()
        for cap_id, (connector, command, names) in GOVERNED.items():
            with self.subTest(cap_id):
                binding = caps[cap_id]["adapter_binding"]
                self.assertEqual((binding["connector_ref"], binding["command"]), (connector, command))
                self.assertEqual(binding["param_map"], {n: n for n in names})
                self.assertEqual(sorted(binding["param_map"]), sorted(json.loads((ROOT / "packs" / "fintech" / "schemas" / (command + ".v1.json")).read_text(encoding="utf-8"))["properties"]))
                self.assertFalse(caps[cap_id]["prohibited"])

    def test_a_bound_capability_is_never_prohibited(self) -> None:
        caps = capabilities()
        for cap_id in GOVERNED:
            self.assertFalse(caps[cap_id]["prohibited"], cap_id)


if __name__ == "__main__":
    unittest.main()
