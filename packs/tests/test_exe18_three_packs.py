"""EXE-18, NEU-11 (A1987, A2043, A2046; REQ-TRU-010, REQ-CAP-002, REQ-TST-011; INV-05, INV-14): one program over three packs, with no branch for any of them. The finance pack as shipped, a pack of another
industry that hands over in the console and has no case at all, and a hostile pack that labels a refund as a handoff. The first two pass every check; the third is refused. SYNTHETIC: the second and the
third are made in memory. The core's own refusal at load is the same program in services/core/cmd/core/threepacks_test.go. Run: python -m unittest discover -s packs/tests
"""
import copy
import json
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools" / "packcheck"))
import checks  # noqa: E402

CONSOLE = {"steps": [], "destinations": ["CONSOLE"], "destination_has_status": False}
FINANCE = ROOT / "packs" / "fintech_v1.json"
OTHER = ROOT / "packs" / "conformance" / "conformance_healthcare.json"


def read(path: Path) -> dict:
    return json.loads(path.read_text(encoding="utf-8"))


def without_a_case() -> dict:
    return read(OTHER) | {"schema_version": "3.1", "handoff": copy.deepcopy(CONSOLE)}


def labels(cap: str) -> list[dict]:
    """The hostile packs: every way to call that capability of the finance pack a handoff."""
    out = []
    for kind in (None, "DELIVER_HANDOFF", "APPEND_EVIDENCE", "LOG_REFERENCE"):
        p = read(FINANCE)
        p["handoff"] = {"steps": [{"capability_id": cap}], "destinations": ["CONSOLE", "CONNECTOR"] if kind == "DELIVER_HANDOFF" else ["CONSOLE"], "destination_has_status": False}
        if kind:
            p["archetype_bindings"] = [b for b in p["archetype_bindings"] if b["archetype"] != kind and b["capability_id"] != cap] + [{"capability_id": cap, "archetype": kind}]
        out.append(p)
    return out


def refusals(path: Path, pack: dict) -> list[str]:
    """The whole program: what packcheck finds in the pack, and what its handoff would do that a console handoff may not."""
    found = [f"{area}: {m}" for area, m in checks.run(path, pack=pack, conformance=path == OTHER)]
    kinds = {b["capability_id"]: b["archetype"] for b in pack.get("archetype_bindings", [])}
    found += [f"sends: {s['capability_id']}" for s in pack["handoff"]["steps"]]
    found += [f"delivers: {c}" for c, k in kinds.items() if k == "DELIVER_HANDOFF"]
    found += [f"prohibited and executable: {c['capability_id']}" for c in pack["capabilities"] if c["prohibited"] and "adapter_binding" in c]
    return found


class ThreePacks(unittest.TestCase):
    def test_a_sound_pack_hands_over_in_the_console_whether_or_not_it_has_a_case(self) -> None:
        for name, path, pack in (("finance, as shipped", FINANCE, read(FINANCE)), ("another industry, no case", OTHER, without_a_case())):
            with self.subTest(name):
                self.assertEqual(sorted(pack["handoff"].items()), sorted(CONSOLE.items()))
                self.assertEqual(refusals(path, pack), [])

    def test_the_second_pack_really_has_no_case(self) -> None:
        self.assertNotIn("CREATE_WORK_ITEM", json.dumps(without_a_case()))
        self.assertIn("CREATE_WORK_ITEM", json.dumps(read(FINANCE)["archetype_bindings"]))

    def test_a_pack_that_labels_a_governed_write_as_a_handoff_is_refused(self) -> None:  # the refund, the hold and every other governed write of the pack
        governed = [c["capability_id"] for c in read(FINANCE)["capabilities"] if "governed_write" in c]
        self.assertIn("fin.cap.refund_unmatched_charge", governed)
        for cap in governed:
            for i, hostile in enumerate(labels(cap)):
                with self.subTest(cap=cap, label=i):
                    self.assertTrue([m for m in refusals(FINANCE, hostile) if m.startswith("handoff: ") and cap in m])


if __name__ == "__main__":
    unittest.main()
