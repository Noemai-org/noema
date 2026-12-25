"""The netcheck rule of the notices overlay (BEN-12; REQ-API-008, REQ-ENV-009, INV-12, INV-29, AGENT-16). It reads the committed Compose files and sends nothing; no Docker is needed.
Usage: python3 -I deploy/compose/netcheck/test_notices.py"""
import copy
import importlib
import json
import sys
import unittest
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
COMPOSE = HERE.parent
INIT = "notice-token-init"


class Overlay(unittest.TestCase):
    def setUp(self) -> None:
        for path in (COMPOSE / "bench-notices.yml", COMPOSE / "bench-notice-sources.json", HERE / "notices.py"):
            self.assertTrue(path.is_file(), f"{path.name} is not there: the core of the G2 run is given no relay to read")
        self.rule: Any = importlib.import_module("notices")
        self.config = self.rule.load(COMPOSE)

    def test_the_committed_overlay_passes_and_a_stack_without_it_is_left_alone(self) -> None:
        self.assertEqual(self.rule.problems(self.config, "bench"), [])
        for profile in ("dev", "ci", "bench", "demo"):
            self.assertEqual(self.rule.problems({"services": {"core": {"environment": {"NOEMA_CORE_ADDR": ":8080"}}, "ui": {}}}, profile), [])

    def test_the_core_gets_all_seven_settings_and_no_credential_as_a_variable(self) -> None:
        env = self.config["services"]["core"]["environment"]
        self.assertEqual(sorted(env), sorted("NOEMA_NOTICE_" + n for n in ("RELAY_URL", "RELAY_TOKEN_FILE", "SOURCES_FILE", "TIMEOUT_MS", "POLL_MS", "PAGE", "MAX_BYTES")))
        self.assertGreaterEqual(int(env["NOEMA_NOTICE_MAX_BYTES"]), 4 * ((1 << 20) + 2) // 3 + 1024, "one answer must hold the largest delivery the relay keeps, base64 and its envelope")
        self.assertLessEqual(int(env["NOEMA_NOTICE_PAGE"]), 500, "the relay's own largest page")

    def test_every_number_says_that_it_is_a_synthetic_bench_value(self) -> None:
        text = (COMPOSE / "bench-notices.yml").read_text(encoding="utf-8").splitlines()
        for name in ("TIMEOUT_MS", "POLL_MS", "PAGE", "MAX_BYTES"):
            line = next(line for line in text if f"NOEMA_NOTICE_{name}:" in line)
            self.assertIn("# SYNTHETIC BENCH VALUE", line)

    def test_a_missing_file_stops_the_start(self) -> None:
        """Compose would make an empty folder of a missing bind source."""
        self.assertIn("create_host_path: false", (COMPOSE / "bench-notices.yml").read_text(encoding="utf-8"))

    def test_the_sources_name_one_tenant_each(self) -> None:
        sources = json.loads((COMPOSE / "bench-notice-sources.json").read_text(encoding="utf-8"))["sources"]
        self.assertEqual(len({s["source"] for s in sources}), len(sources))

    def test_each_way_it_can_be_wrong_is_found(self) -> None:
        self.assertGreaterEqual(len(self.rule.MUTANTS), 20)
        for label, mutate in self.rule.MUTANTS.items():
            other = copy.deepcopy(self.config)
            mutate(other)
            self.assertNotEqual(self.rule.problems(other, "bench"), [], label)
        for profile in ("dev", "ci", "demo"):
            self.assertNotEqual(self.rule.problems(self.config, profile), [], f"the notices are the bench's only, and are in {profile}")


if __name__ == "__main__":
    unittest.main()
