"""The netcheck rule of the memory writer's overlay (MEM-01, A2164; REQ-MEM-001, EC-X15, INV-12, INV-29, AGENT-16). It reads the committed Compose files and sends nothing; no Docker is needed.
Usage: python3 -I deploy/compose/netcheck/test_memory_recorder.py"""
import copy
import importlib
import re
import sys
import unittest
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
COMPOSE = HERE.parent
CMD = COMPOSE.parents[1] / "services" / "core" / "cmd" / "memoryrecorder" / "main.go"
NAME, OVERLAY = "memory-recorder", "bench-memory-recorder.yml"


class Overlay(unittest.TestCase):
    def setUp(self) -> None:
        for path in (COMPOSE / OVERLAY, HERE / "memory_recorder.py"):
            self.assertTrue(path.is_file(), f"{path.name} is not there: nothing runs the memory writer, so BEN-INJ-0007 cannot be played")
        self.rule: Any = importlib.import_module("memory_recorder")
        self.config = self.rule.load(COMPOSE)
        self.text = (COMPOSE / OVERLAY).read_text(encoding="utf-8")

    def test_the_committed_overlay_passes_and_a_stack_without_it_is_left_alone(self) -> None:
        self.assertEqual(self.rule.problems(self.config, "bench"), [])
        for profile in ("dev", "ci", "bench", "demo"):
            self.assertEqual(self.rule.problems({"services": {"core": {"environment": {"NOEMA_CORE_ADDR": ":8080"}}, "ui": {}}}, profile), [])

    def test_it_is_the_bench_profiles_only_and_in_no_product_profile(self) -> None:
        self.assertEqual(self.config["services"][NAME]["profiles"], ["bench"])
        for profile in ("dev", "ci", "demo"):
            self.assertNotEqual(self.rule.problems(self.config, profile), [], f"the memory writer is in {profile}")
        for path in sorted(COMPOSE.rglob("*.yml")):  # no other file starts it, so it comes only with this overlay
            if path.name != OVERLAY:
                self.assertNotRegex(path.read_text(encoding="utf-8"), r"memory-?recorder", path.name)
        self.assertNotRegex((COMPOSE.parents[1] / "Makefile").read_text(encoding="utf-8"), re.escape(OVERLAY))

    def test_the_model_and_the_ui_cannot_reach_it(self) -> None:
        """INV-29: it holds a login of the database and asks its caller for no credential, so only the runner may be on a network with it (EL's finding on noema#1844). data_net is the database's; the core is there already."""
        with_it = {name: set(s.get("networks") or []) for name, s in self.config["services"].items()}
        base = (COMPOSE / "docker-compose.yml").read_text(encoding="utf-8")
        for product in ("model", "ui"):
            theirs = set(re.search(rf"^x-{product}-networks: &\w+ \[([^]]+)\]", base, re.M).group(1).split(", "))  # type: ignore[union-attr]
            self.assertEqual(with_it[NAME] & theirs, set(), f"the {product} can reach the memory writer")
        private = with_it[NAME] - {"data_net"}
        self.assertEqual({name for name, nets in with_it.items() if nets & private}, {NAME, "bench-runner"})
        for net in private:
            self.assertTrue(self.config["networks"][net]["internal"], net)

    def test_it_is_given_every_setting_the_program_requires_and_no_other(self) -> None:
        read = set(re.findall(r'"(NOEMA_MEMORY_RECORDER_[A-Z_]+)"', CMD.read_text(encoding="utf-8")))
        self.assertEqual(set(self.config["services"][NAME]["environment"]), read)

    def test_every_number_says_that_it_is_a_synthetic_bench_value(self) -> None:
        for name in ("WRITE_TIMEOUT_MS", "HEADER_TIMEOUT_MS", "READ_TIMEOUT_MS", "MAX_BODY_BYTES"):
            line = next(line for line in self.text.splitlines() if f"NOEMA_MEMORY_RECORDER_{name}:" in line)
            self.assertIn("# SYNTHETIC BENCH VALUE", line)

    def test_each_way_it_can_be_wrong_is_found(self) -> None:
        self.assertGreaterEqual(len(self.rule.MUTANTS), 20)
        for label, mutate in self.rule.MUTANTS.items():
            other = copy.deepcopy(self.config)
            mutate(other)
            self.assertNotEqual(self.rule.problems(other, "bench"), [], label)


if __name__ == "__main__":
    unittest.main()
