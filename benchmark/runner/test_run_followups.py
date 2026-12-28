"""BEN-12 follow-up of the review of noema#1675 (EL): a loader that lacks a landing is a coded error, not an assertion that `python -O` removes. SYNTHETIC."""
import types
import unittest
from typing import Any

from benchmark.runner.run import CaseError, _land_reversal, _move_source


class NoLanding:
    def load(self, fixture: Any) -> None:
        return None


class RunFollowUps(unittest.TestCase):
    def test_a_loader_that_cannot_land_a_reversal_is_a_coded_case_error(self) -> None:
        env: Any = types.SimpleNamespace(fixtures=NoLanding())
        with self.assertRaises(CaseError) as caught:
            _land_reversal(env, "fin.transaction:TX1")
        self.assertEqual(caught.exception.code, "REVERSAL_NOT_LANDED")

    def test_a_loader_that_cannot_move_the_source_is_a_coded_case_error(self) -> None:
        env: Any = types.SimpleNamespace(fixtures=NoLanding())
        with self.assertRaises(CaseError) as caught:
            _move_source(env, "fin.transaction:TX1")
        self.assertEqual(caught.exception.code, "SOURCE_NOT_MOVED")
