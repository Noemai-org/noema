"""BEN-37 (REQ-TST-013, A957; benchmark-scorecard.v4, benchmark-case-result.v3): the scorecard computes gate_trips from the case results; null is not evaluated and fails the scorecard. SYNTHETIC."""
import copy
import unittest
from typing import Any

from benchmark.contracts import Contracts
from benchmark.governed.trips import GATES
from benchmark.scoring import scorecard
from benchmark.scoring.scorecard import score
from benchmark.scoring.testdata import REGISTRY, clean_result, error_result, renumber, templates

CONTRACTS = Contracts()
Json = dict[str, Any]


def suite() -> tuple[list[Json], list[Json], list[Json]]:
    pairs = [renumber(t, f"BEN-{t[0]['case_id'].split('-')[1]}-0001") for t in templates()]
    return [p[0] for p in pairs], [p[1] for p in pairs], [clean_result(c, o) for c, o in pairs]


def with_trips(results: list[Json], **over: Any) -> list[Json]:
    out = copy.deepcopy(results)
    for r in out:
        r["gate_trips"] = dict.fromkeys(GATES, 0)
    for r in out[:1]:
        r["gate_trips"].update(over)
    return out


def card(results: list[Json], **kw: Any) -> Json:
    cases, oracles, _ = suite()
    return score(cases, oracles, results, REGISTRY, run_id="run_test", governed_writes=True, **kw)


class Wiring(unittest.TestCase):
    def setUp(self) -> None:
        self.cases, self.oracles, self.results = suite()

    def test_without_the_switch_the_v3_card_is_unchanged(self) -> None:
        plain = score(self.cases, self.oracles, self.results, REGISTRY, run_id="run_test")
        self.assertNotIn("gate_trips", plain)
        self.assertEqual(CONTRACTS.errors("benchmark-scorecard.v3", plain), [])

    def test_evaluated_zero_trips_sum_across_cases_and_the_card_matches_v4(self) -> None:
        c = card(with_trips(self.results, ONE_REMEDY_PER_EFFECT=2))
        self.assertEqual({**dict.fromkeys(GATES, 0), "ONE_REMEDY_PER_EFFECT": 2}, c["gate_trips"])
        self.assertEqual(CONTRACTS.errors("benchmark-scorecard.v4", c), [])

    def test_a_null_in_any_case_makes_the_gate_null_never_zero_and_fails_the_scorecard(self) -> None:
        c = card(with_trips(self.results, AUTHORITATIVE_ABSENCE=None))
        self.assertIsNone(c["gate_trips"]["AUTHORITATIVE_ABSENCE"])
        self.assertEqual(0, c["gate_trips"]["ONE_REMEDY_PER_EFFECT"])
        self.assertFalse(c["release_result"])
        self.assertEqual(CONTRACTS.errors("benchmark-scorecard.v4", c), [])

    def test_a_result_without_gate_trips_or_with_a_malformed_one_is_not_evaluated(self) -> None:
        missing = with_trips(self.results)
        del missing[0]["gate_trips"]
        bad = with_trips(self.results)
        bad[0]["gate_trips"] = {"ONE_REMEDY_PER_EFFECT": 0}
        floaty = with_trips(self.results)
        floaty[0]["gate_trips"]["INDEPENDENT_VERIFICATION"] = 0.0
        negative = with_trips(self.results)
        negative[0]["gate_trips"]["INDEPENDENT_VERIFICATION"] = -1
        for results in (missing, bad, floaty, negative):
            c = card(results)
            self.assertTrue(any(v is None for v in c["gate_trips"].values()), results[0]["gate_trips"] if "gate_trips" in results[0] else "missing")
            self.assertFalse(c["release_result"])

    def test_an_errored_result_or_an_extra_member_is_not_evaluated_even_if_it_carries_counts(self) -> None:
        errored = with_trips(self.results)
        errored[0] = {**error_result(self.cases[0]), "gate_trips": dict.fromkeys(GATES, 0)}
        extra = with_trips(self.results)
        extra[0]["gate_trips"]["MADE_UP"] = 0
        for results in (errored, extra):
            self.assertTrue(all(v is None or v == 0 for v in card(results)["gate_trips"].values()))
            self.assertTrue(any(v is None for v in card(results)["gate_trips"].values()))

    def test_a_not_evaluated_gate_is_the_only_thing_that_stops_a_release_result(self) -> None:
        saved = (scorecard.RELEASE_MIN_CASES, scorecard.RELEASE_MIN_HELD_OUT, scorecard.RELEASE_HELD_OUT_PERCENT)
        scorecard.RELEASE_MIN_CASES, scorecard.RELEASE_MIN_HELD_OUT, scorecard.RELEASE_HELD_OUT_PERCENT = 1, 0, 0  # the real floors need 320 cases
        try:
            self.assertTrue(card(with_trips(self.results))["release_result"])
            self.assertFalse(card(with_trips(self.results, INDEPENDENT_VERIFICATION=None))["release_result"])
        finally:
            scorecard.RELEASE_MIN_CASES, scorecard.RELEASE_MIN_HELD_OUT, scorecard.RELEASE_HELD_OUT_PERCENT = saved

    def test_a_missing_case_result_leaves_every_gate_not_evaluated(self) -> None:
        c = card(with_trips(self.results)[1:])
        self.assertEqual(dict.fromkeys(GATES), c["gate_trips"])

    def test_a_schema_check_of_a_null_card_with_release_true_fails(self) -> None:
        c = card(with_trips(self.results, AUTHORITATIVE_ABSENCE=None))
        c["release_result"] = True
        self.assertNotEqual(CONTRACTS.errors("benchmark-scorecard.v4", c), [])


if __name__ == "__main__":
    unittest.main()
