"""BEN-12 (REQ-BEN-004, REQ-BEN-007, A1554): the run's own files say which faults were states of a case's world, so nobody reads such a case as one where a fault was loaded. SYNTHETIC."""
import copy
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.runner.env import EnvironmentUnavailable
from benchmark.runner.run import run_suite
from benchmark.runner.suite import LoadedCase, Suite, load_suite
from benchmark.runner.support import reasons_for
from benchmark.runner.test_run import Rig, plain_case, suite
from benchmark.runner.test_suite import suite_dir

Json = dict[str, Any]


def held_case(effect: str = "SPLIT_STATE") -> LoadedCase:
    """The first runnable generated case whose only fault is this state of its own world."""
    return next(lc for lc in load_suite(suite_dir()).cases if [f["effect"] for f in (lc.plan or {}).get("faults", [])] == [effect] and not reasons_for(lc))


def written(cases: list[LoadedCase], *, loader: Any = None) -> Json | None:
    """What the run wrote, or None when it wrote no such file."""
    with tempfile.TemporaryDirectory() as d, Rig() as rig:
        if loader is not None:
            rig.env.fixtures = loader
        full = suite()
        run_suite(rig.env, Suite(full.root, full.manifest, cases, []), Path(d), commit_sha=None, providers=[], suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes())
        path = Path(d) / "held-states.json"
        doc: Json | None = json.loads(path.read_text(encoding="utf-8")) if path.is_file() else None
        return doc


class HeldStatesFile(unittest.TestCase):
    def test_a_case_whose_world_holds_its_fault_is_named_with_that_fault(self) -> None:
        for effect in ("SPLIT_STATE", "DEBIT_WITHOUT_CREDIT"):
            lc = held_case(effect)
            f = (lc.plan or {})["faults"][0]
            self.assertEqual({lc.case["case_id"]: [f"{f['target']}.{f['operation']} {effect}"]}, written([lc]))

    def test_a_case_with_no_such_fault_is_not_named_and_the_file_is_still_there(self) -> None:
        self.assertEqual({}, written([plain_case()]))

    def test_only_the_case_that_holds_one_is_named(self) -> None:
        lc = held_case()
        self.assertEqual([lc.case["case_id"]], list(written([plain_case(), lc]) or {}))

    def test_a_case_whose_world_does_not_hold_the_fault_is_refused_and_never_named(self) -> None:
        lc = held_case()
        fixture = copy.deepcopy(lc.fixture)
        fixture["transactions"] = []
        self.assertEqual({}, written([LoadedCase(lc.case, fixture, lc.plan, lc.entry)]))

    def test_a_world_that_was_never_loaded_holds_nothing(self) -> None:
        class Broken:
            def load(self, fixture: Json) -> None:
                raise EnvironmentUnavailable("fixture loader", "the stand-in did not answer")

        self.assertEqual({}, written([held_case()], loader=Broken()))


if __name__ == "__main__":
    unittest.main()
