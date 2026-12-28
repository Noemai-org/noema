"""A1526: the compile fixture's pin records the pack's hash AT COMPILE TIME; replay keys on request bytes, so no recorded request carries that hash and a later change to the
pack's data cannot make a replay miss. All data is SYNTHETIC."""
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
FIXTURE = ROOT / "services/model/tests/fixtures/replay/compile-gh50109646721"


class FixturePinTest(unittest.TestCase):
    def test_no_recorded_request_carries_the_packs_hash(self) -> None:
        pin = json.loads((FIXTURE / "manifest.json").read_text())["pin"]["pack_sha256"]
        carriers = [p.name for p in sorted(FIXTURE.glob("*.json")) if p.name != "manifest.json" and pin in p.read_text()]
        self.assertEqual(carriers, [])


if __name__ == "__main__":
    unittest.main()
