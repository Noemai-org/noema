"""BEN-12 (REQ-BEN-004, AGENT-21, AGENT-20, A2387): a separate file says which scenarios' worlds never loaded, so nobody reads "not in held-states.json" as "loaded and holds nothing". SYNTHETIC."""
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.runner.env import EnvironmentUnavailable
from benchmark.runner.run import run_suite
from benchmark.runner.suite import LoadedCase, Suite
from benchmark.runner.test_held_states_file import held_case
from benchmark.runner.test_run import Rig, plain_case, suite
from benchmark.runner.test_suite import suite_dir

Json = dict[str, Any]
SECRET = "the stand-in at 10.0.0.9 refused token abc123"


def both(cases: list[LoadedCase], *, loader: Any = None) -> tuple[Json, Json | None]:
    """(held-states.json, unloaded-worlds.json or None when not written) of a run of these scenarios."""
    with tempfile.TemporaryDirectory() as d, Rig() as rig:
        if loader is not None:
            rig.env.fixtures = loader
        full = suite()
        run_suite(rig.env, Suite(full.root, full.manifest, cases, []), Path(d), commit_sha=None, providers=[], suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes())
        other = Path(d) / "unloaded-worlds.json"
        return json.loads((Path(d) / "held-states.json").read_text(encoding="utf-8")), (json.loads(other.read_text(encoding="utf-8")) if other.is_file() else None)


class Broken:
    def load(self, fixture: Json) -> None:
        raise EnvironmentUnavailable("fixture loader", SECRET)


class UnloadedWorldsFile(unittest.TestCase):
    def test_a_scenario_whose_load_raises_is_listed_with_the_code_only_and_not_held(self) -> None:
        lc = held_case()
        held, unloaded = both([lc], loader=Broken())
        self.assertEqual({}, held)
        self.assertEqual({lc.case["case_id"]: "FIXTURE_UNAVAILABLE"}, unloaded)

    def test_no_exception_text_is_written(self) -> None:
        _, unloaded = both([held_case()], loader=Broken())
        self.assertNotIn("10.0.0.9", json.dumps(unloaded))
        self.assertNotIn("abc123", json.dumps(unloaded))

    def test_a_scenario_that_loads_and_holds_nothing_is_in_neither(self) -> None:
        self.assertEqual(({}, {}), both([plain_case()]))

    def test_a_scenario_that_loads_and_holds_a_state_is_held_only(self) -> None:
        lc = held_case()
        held, unloaded = both([lc])
        self.assertEqual([lc.case["case_id"]], list(held))
        self.assertEqual({}, unloaded)

    def test_the_file_is_there_when_nothing_failed(self) -> None:
        self.assertIsNotNone(both([plain_case()])[1])


if __name__ == "__main__":
    unittest.main()
