"""BEN-35 (A2323): the plant tool's own guards (pure, no Go). Every plant applies to the current source exactly once, names a test that exists, and is the one the hostile case that relies on it names;
a marker that names no plant is refused. That the tests FAIL with a plant in is run by the hostile-plants workflow (`hostile_plants.py --check`), against the real code."""
import json
import re
import unittest
from pathlib import Path

from tools.ci import hostile_plants as hp

ROOT = hp.ROOT


class Plants(unittest.TestCase):
    def test_every_plant_applies_exactly_once_to_the_current_source(self) -> None:
        for plant in hp.PLANTS:
            text = (hp.CORE / plant.path).read_text(encoding="utf-8")
            planted = hp.apply(text, plant)
            self.assertNotEqual(planted, text, plant.name)

    def test_a_plant_that_matches_nothing_or_twice_is_refused(self) -> None:
        plant = hp.PLANTS[0]
        for text in ("", (hp.CORE / plant.path).read_text(encoding="utf-8") + plant.old):
            with self.assertRaises(hp.PlantError):
                hp.apply(text, plant)

    def test_every_plant_names_a_test_that_exists_in_its_package(self) -> None:
        for plant in hp.PLANTS:
            package = hp.CORE / plant.package
            found = [f for f in package.glob("*_test.go") if re.search(rf"func {plant.test}\(", f.read_text(encoding="utf-8"))]
            self.assertTrue(found, (plant.name, plant.test))

    def test_every_case_relies_on_one_plant_and_names_its_test(self) -> None:
        doc = json.loads((ROOT / "benchmark" / "hostile" / "cases.v2.json").read_text(encoding="utf-8"))
        used = set()
        for case in doc["cases"]:
            lock = case["lock"]
            self.assertIn(lock["plant"], hp.BY_NAME, case["case_id"])
            plant = hp.BY_NAME[lock["plant"]]
            self.assertEqual(lock["proof_test"].split("::")[1], plant.test, case["case_id"])
            self.assertTrue(lock["proof_test"].startswith("services/core/" + plant.package.removeprefix("./")), case["case_id"])
            used.add(plant.name)
        from benchmark.hostile import modes_extra  # R15: the two modes that are not one request each rely on plants too

        for mode, spec in modes_extra.EXTRA_MODES.items():
            plant = hp.BY_NAME[spec["plant"]]
            self.assertEqual(spec["proof_test"].split("::")[1], plant.test, mode)
            self.assertTrue(spec["proof_test"].startswith("services/core/" + plant.package.removeprefix("./")), mode)
            used.add(plant.name)
        self.assertEqual(used, set(hp.BY_NAME), "a plant no case relies on, or a case with no plant")

    def test_a_marker_that_names_no_plant_is_refused(self) -> None:
        marker_dir = hp.MARKERS
        self.assertFalse(marker_dir.exists() and any(p.name not in hp.BY_NAME for p in marker_dir.iterdir() if p.name != "README.md"), "a marker names no plant")

    def test_the_production_source_is_put_back(self) -> None:
        plant = hp.PLANTS[0]
        path = hp.CORE / plant.path
        before = path.read_text(encoding="utf-8")
        with hp.Planted((plant,)):
            self.assertNotEqual(path.read_text(encoding="utf-8"), before)
        self.assertEqual(path.read_text(encoding="utf-8"), before)
        try:
            with hp.Planted((plant,)):
                raise RuntimeError("a failure inside the block")
        except RuntimeError:
            pass
        self.assertEqual(path.read_text(encoding="utf-8"), before)


class ApplyOne(unittest.TestCase):
    """R44: the live hostile run builds the stack with ONE named protection switched off; `--apply NAME` writes that plant into the checkout (it is never undone: the job's checkout is thrown away)."""

    def test_apply_writes_exactly_the_named_plant_and_no_other(self) -> None:
        import tempfile
        import shutil
        plant = hp.BY_NAME["key-binding"]
        with tempfile.TemporaryDirectory() as d:
            old_core = hp.CORE
            try:
                hp.CORE = Path(d)
                target = Path(d) / plant.path
                target.parent.mkdir(parents=True)
                shutil.copy(old_core / plant.path, target)
                self.assertEqual(hp.main(["--apply", "key-binding"]), 0)
                self.assertIn(plant.new, target.read_text(encoding="utf-8"))
            finally:
                hp.CORE = old_core

    def test_an_unknown_name_is_refused_and_nothing_is_written(self) -> None:
        self.assertEqual(hp.main(["--apply", "no-such-plant"]), 2)


if __name__ == "__main__":
    unittest.main()
