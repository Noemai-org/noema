"""EXE-16 (A1229; REQ-EXE-011, REQ-CAP-002; INV-03, INV-05, INV-14): the fintech pack binds exactly three capabilities to a connector, fin.cap.create_escalation_case to
fin.case_system's create_case, fin.cap.route_to_internal_owner to fin.case_system's route_case and fin.cap.record_investigation_evidence to its append_evidence (A1254), and no other capability carries an adapter_binding.

Each param_map is read against its two true sources, not copied from them: its keys are the properties of the capability's own input schema (the plan's names, checked before a write), and its
values are the names the case connector accepts for the command (the lists of apply.go in services/core/adapters/caseconnector, resolved through the param* constants of connector.go). The binding
table refuses a parameter outside the param_map (UNKNOWN_PARAMETER) and the connector refuses one it does not know, so a map that drops a name or adds one would break the call; this test fails
first if they drift apart. The complaint capability has no adapter_binding and gets none (test_no_other_capability_is_bound).
Usage: python3 -I -m unittest discover -s packs/tests -p test_fin_adapter_binding.py"""
import json
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PACK = ROOT / "packs" / "fintech_v1.json"
CONNECTOR = ROOT / "services" / "core" / "adapters" / "caseconnector"

BOUND = {
    "fin.cap.create_escalation_case": ("fin_case_system", "create_case", "CommandCreate"),
    "fin.cap.route_to_internal_owner": ("fin_case_system", "route_case", "CommandRoute"),
    "fin.cap.record_investigation_evidence": ("fin_case_system", "append_evidence", "CommandEvidence"),  # A1254 B2: the escalation graph's third write
}


# GW1 (A1320, A1333): the three governed capabilities are bound to the core ledger, and the tier gate reads their connector and command (REQ-EXE-010). Their parameter names are the capability's own input schema.
GOVERNED = {
    "fin.cap.reverse_failed_debit": ("fin_core_ledger", "reverse_failed_debit", ["original_ref", "amount_minor", "reason_code"]),
    "fin.cap.refund_unmatched_charge": ("fin_core_ledger", "refund_unmatched_charge", ["original_ref", "amount_minor", "reason_code"]),
    "fin.cap.place_dispute_hold": ("fin_core_ledger", "place_dispute_hold", ["original_ref", "reason_code"]),
}


def accepted_params(command: str) -> set[str]:
    """The parameter names the case connector accepts for a command: its list in apply.go, each constant resolved to its string."""
    consts = dict(re.findall(r"^\s*(param[A-Za-z]+)\s*=\s*\"([a-z_]+)\"", (CONNECTOR / "connector.go").read_text(encoding="utf-8"), re.MULTILINE))
    listed = re.findall(r"^\s*" + command + r":\s*\{([^}]*)\}", (CONNECTOR / "apply.go").read_text(encoding="utf-8"), re.MULTILINE)
    assert len(listed) == 1, command
    return {consts[name.strip()] for name in listed[0].split(",")}


def schema_params(capability: dict) -> set[str]:
    """The parameter names of the capability's own input schema, which allows no other."""
    schema = json.loads((ROOT / "packs" / capability["input_schema"]).read_text(encoding="utf-8"))
    assert schema["additionalProperties"] is False, capability["capability_id"]
    return set(schema["properties"])


def capabilities() -> dict[str, dict]:
    return {c["capability_id"]: c for c in json.loads(PACK.read_text(encoding="utf-8"))["capabilities"]}


class FinAdapterBinding(unittest.TestCase):
    def test_the_case_capabilities_are_bound_to_the_case_system(self) -> None:
        caps = capabilities()
        for cap_id, (connector, command, constant) in BOUND.items():
            with self.subTest(cap_id):
                binding = caps[cap_id].get("adapter_binding")
                self.assertIsNotNone(binding, cap_id)
                self.assertEqual(binding["connector_ref"], connector)
                self.assertEqual(binding["command"], command)
                names = accepted_params(constant)
                self.assertTrue(names, constant)
                self.assertEqual(binding["param_map"], {n: n for n in names})
                self.assertEqual(set(binding["param_map"]), schema_params(caps[cap_id]))

    def test_no_other_capability_is_bound(self) -> None:
        bound = sorted(c for c, d in capabilities().items() if "adapter_binding" in d)
        self.assertEqual(bound, sorted([*BOUND, *GOVERNED]))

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
        for cap_id in BOUND:
            self.assertFalse(caps[cap_id]["prohibited"], cap_id)


if __name__ == "__main__":
    unittest.main()
