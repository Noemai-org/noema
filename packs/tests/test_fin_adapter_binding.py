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
    "fin.cap.create_escalation_case": ("fin.case_system", "create_case", "createInput"),
    "fin.cap.route_to_internal_owner": ("fin.case_system", "route_case", "routeInput"),
    "fin.cap.record_investigation_evidence": ("fin.case_system", "append_evidence", "evidenceInput"),  # A1254 B2: the escalation graph's third write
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
        self.assertEqual(bound, sorted(BOUND))

    def test_a_bound_capability_is_never_prohibited(self) -> None:
        caps = capabilities()
        for cap_id in BOUND:
            self.assertFalse(caps[cap_id]["prohibited"], cap_id)


if __name__ == "__main__":
    unittest.main()
