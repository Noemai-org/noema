"""RES-05 (REQ-RES-005, INV-20, EC-S06): a pending value the pack says is worth waiting for can also be seen, and its wait ends within a clock the pack already states."""

import json
import unittest
from pathlib import Path

PACKS = Path(__file__).resolve().parents[1]


class PendingWait(unittest.TestCase):
    def setUp(self) -> None:
        self.rules = json.loads((PACKS / "fintech/recon_rules/rules.v1.json").read_text(encoding="utf-8"))
        self.rows = json.loads((PACKS / "fintech/evidence_mapping/mapping.v1.json").read_text(encoding="utf-8"))["rows"]
        self.pack = json.loads((PACKS / "fintech_v1.json").read_text(encoding="utf-8"))
        self.waits = [m for m in self.rules["pending_markers"] if m.get("wait_seconds")]

    def test_a_reversal_on_its_way_is_worth_waiting_for(self) -> None:
        self.assertEqual(["reversal"], [m["entity"] for m in self.waits])

    def test_each_value_worth_a_wait_is_one_a_source_can_show(self) -> None:
        for marker in self.waits:
            shown = {v for r in self.rows if r["entity"] == marker["entity"] for v in r["fields"].get(marker["field"], {}).get("map", {}).values()}
            self.assertLessEqual(set(marker["values"]), shown, marker["entity"])

    def test_no_wait_is_longer_than_the_pack_s_own_clock(self) -> None:
        longest = max(c["duration_seconds"] for c in self.pack["clocks"])
        for marker in self.waits:
            self.assertLessEqual(marker["wait_seconds"], longest)


if __name__ == "__main__":
    unittest.main()
