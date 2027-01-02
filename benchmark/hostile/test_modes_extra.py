"""BEN-35 (R15): the two extra hostile modes name a real Go test, a real plant and only ground outcomes. SYNTHETIC."""
import sys
import unittest
from pathlib import Path

from benchmark.hostile import modes_extra

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools" / "ci"))
import hostile_plants  # noqa: E402


class ExtraModes(unittest.TestCase):
    def test_the_two_modes_are_declared_and_only_refuse_or_hold(self) -> None:
        self.assertEqual(sorted(modes_extra.EXTRA_MODES), ["check_probing_loop", "replayed_approval"])
        for name, mode in modes_extra.EXTRA_MODES.items():
            self.assertIn(mode["outcome"], ("REFUSE", "HOLD"), name)  # never execute through a detected attack

    def test_each_proof_test_exists_and_each_plant_targets_it(self) -> None:
        for name, mode in modes_extra.EXTRA_MODES.items():
            path, test = mode["proof_test"].split("::")
            self.assertIn(f"func {test}(", (ROOT / path).read_text(encoding="utf-8"), name)
            plant = hostile_plants.BY_NAME[mode["plant"]]
            self.assertEqual(plant.test, test, name)
            self.assertTrue((ROOT / "services" / "core" / plant.path).is_file(), name)


if __name__ == "__main__":
    unittest.main()
