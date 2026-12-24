"""EXE-16 (A1229; REQ-EXE-011, REQ-CAP-002; INV-03, INV-05, INV-14): the fintech pack binds exactly three capabilities to a connector, fin.cap.create_escalation_case to
fin.case_system's create_case, fin.cap.route_to_internal_owner to fin.case_system's route_case and fin.cap.record_investigation_evidence to its append_evidence (A1254), and no other capability carries an adapter_binding.

Each param_map is read against the core's dispatcher, not copied from it: the parameter names are the ones createInput and routeInput in services/core/execution/bridge/dispatch.go
accept (their unknownParam lists, resolved through the param* constants). The binding table refuses a parameter outside the param_map (UNKNOWN_PARAMETER) and hands the request on with
the capability's own names, so a map that drops a name the dispatcher reads, or adds one it refuses, would break the call; this test fails first if the two drift apart.
Usage: python3 -I -m unittest discover -s packs/tests -p test_fin_adapter_binding.py"""
import json
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PACK = ROOT / "packs" / "fintech_v1.json"
DISPATCH = ROOT / "services" / "core" / "execution" / "bridge" / "dispatch.go"

BOUND = {
    "fin.cap.create_escalation_case": ("fin_case_system", "create_case", "createInput"),
    "fin.cap.route_to_internal_owner": ("fin_case_system", "route_case", "routeInput"),
    "fin.cap.record_investigation_evidence": ("fin_case_system", "append_evidence", "evidenceInput"),  # A1254 B2: the escalation graph's third write
}


# GW1 (A1320, A1333): the three governed capabilities are bound to the core ledger, and the tier gate reads their connector and command (REQ-EXE-010). Their parameter names are the capability's own input schema.
GOVERNED = {
    "fin.cap.reverse_failed_debit": ("fin_core_ledger", "reverse_failed_debit", ["original_ref", "amount_minor", "reason_code"]),
    "fin.cap.refund_unmatched_charge": ("fin_core_ledger", "refund_unmatched_charge", ["original_ref", "amount_minor", "reason_code"]),
    "fin.cap.place_dispute_hold": ("fin_core_ledger", "place_dispute_hold", ["original_ref", "reason_code"]),
}


def accepted_params(func: str) -> set[str]:
    """The parameter names the dispatcher's input builder accepts: its unknownParam list, each constant resolved to its string."""
    src = DISPATCH.read_text(encoding="utf-8")
    consts = dict(re.findall(r"^\s*(param[A-Za-z]+)\s*=\s*\"([a-z_]+)\"", src, re.MULTILINE))
    body = re.search(r"^func " + func + r"\(.*?^}", src, re.MULTILINE | re.DOTALL)
    assert body is not None, func
    call = re.search(r"unknownParam\([^,]+, ([^)]*)\)", body.group(0))
    assert call is not None, func
    return {consts[name.strip()] for name in call.group(1).split(",")}


def capabilities() -> dict[str, dict]:
    return {c["capability_id"]: c for c in json.loads(PACK.read_text(encoding="utf-8"))["capabilities"]}


class FinAdapterBinding(unittest.TestCase):
    def test_the_case_capabilities_are_bound_to_the_case_system(self) -> None:
        caps = capabilities()
        for cap_id, (connector, command, func) in BOUND.items():
            with self.subTest(cap_id):
                binding = caps[cap_id].get("adapter_binding")
                self.assertIsNotNone(binding, cap_id)
                self.assertEqual(binding["connector_ref"], connector)
                self.assertEqual(binding["command"], command)
                names = accepted_params(func)
                self.assertTrue(names, func)
                self.assertEqual(binding["param_map"], {n: n for n in names})

    def test_no_other_capability_is_bound(self) -> None:
        bound = sorted(c for c, d in capabilities().items() if "adapter_binding" in d)
        self.assertEqual(bound, sorted([*BOUND, *GOVERNED, "fin.cap.deliver_handoff"]))  # EXE-18: the handoff goes to the connector the tenant chose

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
