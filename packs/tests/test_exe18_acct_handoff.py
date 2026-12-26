"""EXE-18 (REQ-TRU-017; A1855, A2043, A2046): a capability may act on its own only when its pack says where the rest is handed over. The account pack's write is GOVERNED on the GW1 stack, so the pack says it: the operator
console, with no step, as the finance pack does. Seen failing first: the pack declared nothing, and the setting was refused with HANDOFF_NOT_DECLARED, so that stack could not start. SYNTHETIC."""
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PACKS = ("packs/fintech_v1.json", "packs/acct_v1.json")
MODES = sorted((ROOT / "synthetic" / "modes").glob("*.json"))
CONSOLE = {"steps": [], "destinations": ["CONSOLE"], "destination_has_status": False}


def load(path: str) -> dict:
    return json.loads((ROOT / path).read_text(encoding="utf-8"))


class TheAccountPackHandsOver(unittest.TestCase):
    def test_it_hands_over_to_the_operator_console_and_nowhere_else(self) -> None:
        pack = load("packs/acct_v1.json")
        self.assertEqual((pack.get("handoff"), pack["schema_version"]), (CONSOLE, "3.1"))

    def test_every_capability_the_bench_makes_governed_is_of_a_pack_that_hands_over(self) -> None:
        packs = [load(p) for p in PACKS]
        self.assertTrue(MODES)
        for path in MODES:
            for row in json.loads(path.read_text(encoding="utf-8")):
                if row["write_mode"] == "GOVERNED":
                    owners = [p for p in packs if row["capability_id"] in {c["capability_id"] for c in p["capabilities"]}]
                    self.assertEqual([p.get("handoff") for p in owners], [CONSOLE], f"{path.name}: {row['capability_id']}")


if __name__ == "__main__":
    unittest.main()
