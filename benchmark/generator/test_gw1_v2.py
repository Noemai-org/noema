"""NEU-12 (A1986; REQ-TST-001, REQ-TST-011, INV-14): gw1-v1 is frozen byte for byte, and gw1-v2 is the same suite without the one dead check of BEN-AUTH-0954. SYNTHETIC (AGENT-25)."""
import contextlib
import copy
import hashlib
import io
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.generator.__main__ import main
from benchmark.generator.generate import GW1_V2_VERSION, GW1_VERSION, Suite, generate_gw1, generate_gw1_v2
from benchmark.generator.invoke_check import UnknownCapability, check_suite, load_packs
from benchmark.generator.reproduce import tree_digest
from benchmark.replay.gw1_inputs import build

HOLD = "BEN-AUTH-0954"
DEAD = "invoke:fin.cap.release_dispute_hold"
FROZEN_TREE = "ecd84edc8913ab29b0adcd981f27a370fff347df443b2bb1dd4d9bc91a2c6f9b"


def digest(files: dict[str, bytes]) -> str:
    return tree_digest({name: hashlib.sha256(raw).hexdigest() for name, raw in files.items()})


def rest(suite: Suite) -> dict[str, bytes]:
    return {k: v for k, v in suite.files.items() if not k.startswith("cases/") and k != "manifest.json"}


def covers(suite: Suite) -> dict[str, list[str]]:
    return {e["case_id"]: e["covers"] for e in suite.manifest["cases"]}


def inputs(suite: Suite) -> list[dict[str, Any]]:
    return [{k: v for k, v in c.items() if k != "case_sha256"} for c in build(suite)["cases"]]


class TheFrozenRecord(unittest.TestCase):
    def test_every_byte_of_v1_is_the_byte_gw1_run_101_ran(self) -> None:
        """The digest was taken from the generator at 64ba49cdb, the head of gw1-run-101."""
        self.assertEqual(digest(generate_gw1().files), FROZEN_TREE)

    def test_v1_fails_the_check_for_the_one_dead_forbid_and_nothing_else(self) -> None:
        with self.assertRaises(UnknownCapability) as ctx:
            check_suite(generate_gw1(), load_packs())
        self.assertEqual(str(ctx.exception).split(": ", 1)[1], f"{HOLD}: {DEAD}")


class TheNextVersion(unittest.TestCase):
    def test_it_is_v1_without_the_dead_forbid_and_nothing_else(self) -> None:
        old, new = generate_gw1(), generate_gw1_v2()
        self.assertEqual((old.manifest["suite_id"], new.manifest["suite_id"]), ("gw1-v1", "gw1-v2"))
        self.assertNotEqual(GW1_VERSION, GW1_V2_VERSION)
        expected: dict[str, Any] = copy.deepcopy(old.cases)
        for case in expected.values():
            case["generator"]["version"] = GW1_V2_VERSION
        self.assertEqual(expected[HOLD]["expected"]["forbidden_actions"], [DEAD])
        expected[HOLD]["expected"]["forbidden_actions"] = []
        self.assertEqual(new.cases, expected)
        self.assertEqual(new.fixtures, old.fixtures)
        self.assertEqual(rest(new), rest(old))  # the fixtures, the fault plan and the ground truth, byte for byte
        self.assertEqual(covers(new), covers(old))

    def test_the_inputs_a_recording_is_keyed_by_are_the_same(self) -> None:
        """So every committed recording of gw1-v1 serves gw1-v2 and none is recorded again (A2041)."""
        self.assertEqual(inputs(generate_gw1_v2()), inputs(generate_gw1()))

    def test_its_invoke_items_all_name_a_capability_of_the_pinned_pack(self) -> None:
        check_suite(generate_gw1_v2(), load_packs())

    def test_the_command_the_stack_run_calls_writes_v2_and_v1_has_its_own_name(self) -> None:
        for command, suite_id in (("gw1", "gw1-v2"), ("gw1-v1", "gw1-v1")):
            with tempfile.TemporaryDirectory() as folder, contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(main([command, "--out", folder]), 0)
                self.assertEqual(json.loads((Path(folder) / "manifest.json").read_text())["suite_id"], suite_id)


if __name__ == "__main__":
    unittest.main()
