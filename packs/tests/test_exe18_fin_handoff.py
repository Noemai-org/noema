"""EXE-18 (A1853, A2043, A2046, A2047, A2048; Interim): the `fin` pack hands a matter to a person in the Noema console and nowhere else. Run: python -m unittest discover -s packs/tests

Proves REQ-TRU-010, INV-05 and AGENT-03 for this pack: it declares a handoff with no step and gains no capability, no rule and no write. SYNTHETIC. Red first: these fail until packs/fintech_v1.json
declares `handoff`. What packcheck and the core refuse in ANY pack's handoff is proved in tools/packcheck/test_exe18_handoff.py and services/core/platform/packdoc/handoff_test.go.
"""
import copy
import hashlib
import json
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools" / "packcheck"))
import checks  # noqa: E402

PACK = ROOT / "packs" / "fintech_v1.json"
MANIFEST = ROOT / "packs" / "fintech" / "manifest.v3.json"
REVERSE = "fin.cap.reverse_failed_debit"
HANDOFF = {"steps": [], "destinations": ["CONSOLE"], "destination_has_status": False}
# The SHA-256 of the pack's canonical JSON (sorted keys, no spaces) without `handoff` and without `channels` and with `schema_version` 3.0: every other member as it was before the handoff was declared (A2047, A2048).
# A later reviewed change of the pack moves it together with the DEBT-77 pins (tools/packcheck/test_pack_pin.py).
BEFORE_SHA256 = "b4753d58ce97069ac3928958685e338097c56e0cc82651997d21fbe335a0e27f"


def pack() -> dict:
    return json.loads(PACK.read_text(encoding="utf-8"))


def problems(found: list, area: str) -> list[str]:
    return [m for a, m in found if a == area]


class FinHandoff(unittest.TestCase):
    def test_the_pack_hands_over_in_the_console_and_sends_nothing(self) -> None:  # A2043, A2046
        self.assertEqual(pack()["handoff"], HANDOFF)
        self.assertEqual(pack()["schema_version"], "4.1", "a handoff belongs to minor 3.1 of pack.v3, which is 4.1 of pack.v4 (contracts/README.md)")

    def test_nothing_else_of_the_pack_changed(self) -> None:  # A2047, A2048: no capability, rule, outcome, source, role or label is added
        p = pack()
        self.assertIn("handoff", sorted(p))
        del p["handoff"]
        del p["channels"]  # pack.v4 adds the channels (R43); nothing else moved
        p["schema_version"] = "3.0"
        self.assertEqual(BEFORE_SHA256, hashlib.sha256(json.dumps(p, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()).hexdigest())

    def test_the_label_and_the_policy_version_stay(self) -> None:  # A2047
        p = pack()
        self.assertEqual((p["pack_id"], p["pack_version"], p["policy"]["version"]), ("fin", "1.0.0", "3.1"))
        self.assertIn("handoff", sorted(p))

    def test_no_capability_of_the_pack_delivers_a_handoff(self) -> None:  # A2043: a console handoff is read from the Record, never sent
        p = pack()
        self.assertEqual(p["handoff"]["steps"], [])
        self.assertNotIn("archetype_bindings", p)  # A2309: nothing opens, routes or annotates a work item elsewhere either

    def test_the_pack_is_sound_and_its_manifest_pins_it(self) -> None:
        self.assertIn("handoff", sorted(pack()))
        self.assertEqual([], checks.run(PACK))
        listed = [f["sha256"] for f in json.loads(MANIFEST.read_text(encoding="utf-8"))["files"] if f["path"] == PACK.name]
        self.assertEqual(listed, [hashlib.sha256(PACK.read_bytes()).hexdigest()])

    def test_the_same_pack_cannot_label_a_reversal_a_refund_or_a_hold_as_the_handoff(self) -> None:  # A1884, A1890, INV-05
        for cap in (REVERSE, "fin.cap.refund_unmatched_charge", "fin.cap.place_dispute_hold"):
            p = copy.deepcopy(pack())
            p["handoff"]["steps"] = [{"capability_id": cap}]
            self.assertTrue(any("is not bound to DELIVER_HANDOFF" in m for m in problems(checks.run(PACK, pack=p), "handoff")), cap)


if __name__ == "__main__":
    unittest.main()
