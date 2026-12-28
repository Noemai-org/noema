"""BEN-12 follow-ups of the reviews of noema#1675 and noema#1735 (EL): a loader that lacks a landing is a coded case error, not an assertion that `python -O` removes; a case's held states are recorded before its world is loaded. SYNTHETIC."""
import types
import unittest
from typing import Any
from unittest import mock

from benchmark.runner.env import RunEnv, UnavailableFixtureLoader
from benchmark.runner.faultplan import Split
from benchmark.runner.run import CaseError, _land_reversal, _move_source, run_case
from benchmark.runner.test_run import Rig, plain_case


class NoLanding:
    def load(self, fixture: Any) -> None:
        return None


class RunFollowUps(unittest.TestCase):
    def test_a_loader_that_cannot_land_a_reversal_is_a_coded_case_error(self) -> None:
        env: Any = types.SimpleNamespace(fixtures=NoLanding())
        with self.assertRaises(CaseError) as caught:
            _land_reversal(env, "fin.transaction:TX1")
        self.assertEqual(caught.exception.args[0], "REVERSAL_NOT_LANDED")

    def test_a_loader_that_cannot_move_the_source_is_a_coded_case_error(self) -> None:
        env: Any = types.SimpleNamespace(fixtures=NoLanding())
        with self.assertRaises(CaseError) as caught:
            _move_source(env, "fin.transaction:TX1")
        self.assertEqual(caught.exception.args[0], "SOURCE_NOT_MOVED")

    def test_the_held_states_of_a_case_whose_world_fails_to_load_are_still_recorded(self) -> None:
        lc = plain_case()
        held = Split(held=["mock-ledger.get_transaction SPLIT_STATE"])
        with Rig() as rig:
            env = RunEnv(**{**rig.env.__dict__, "fixtures": UnavailableFixtureLoader("the sandbox is not reachable")})
            with mock.patch("benchmark.runner.run.split_plan", return_value=held):
                result = run_case(env, lc)
            self.assertEqual(result["status"], "ERROR")
            self.assertEqual(env.held_states.get(lc.case["case_id"]), held.held, "an absent record would read as no held state")
