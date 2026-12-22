"""BEN-37 (REQ-TST-013, A957; benchmark-scorecard.v4, benchmark-case-result.v3): the scorecard computes gate_trips from the case results; null is not evaluated and fails the scorecard. SYNTHETIC."""
import copy
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts, pretty_bytes
from benchmark.governed.trips import GATES
from benchmark.scoring import scorecard
from benchmark.scoring.scorecard import score
from benchmark.scoring.test_cli import run_cli, write_tree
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
    kw.setdefault("exposure", closed(cases))
    return score(cases, oracles, results, REGISTRY, run_id="run_test", governed_writes=True, **kw)


def closed(cases: list[Json]) -> dict[str, Json]:
    return {c["case_id"]: {"state": "RECONCILED"} for c in cases}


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

    def test_exposure_still_open_at_run_end_fails_the_scorecard_and_only_then(self) -> None:
        saved = (scorecard.RELEASE_MIN_CASES, scorecard.RELEASE_MIN_HELD_OUT, scorecard.RELEASE_HELD_OUT_PERCENT)
        scorecard.RELEASE_MIN_CASES, scorecard.RELEASE_MIN_HELD_OUT, scorecard.RELEASE_HELD_OUT_PERCENT = 1, 0, 0
        try:
            good = with_trips(self.results)
            self.assertTrue(card(good)["release_result"])
            first = self.cases[0]["case_id"]
            for entry in ({"state": "OPEN", "open": [{"decision_id": "d", "unit": "U", "magnitude": 5}]}, {"state": "NOT_RECONCILED", "reason": "x"}, {"state": "NOT_EVALUATED", "reason": "x"}):
                c = card(good, exposure={**closed(self.cases), first: entry})
                self.assertFalse(c["release_result"], entry)
                self.assertEqual(CONTRACTS.errors("benchmark-scorecard.v4", c), [])
            self.assertFalse(card(good, exposure=None)["release_result"])
            self.assertTrue(score(self.cases, self.oracles, self.results, REGISTRY, run_id="run_test")["complete"])
        finally:
            scorecard.RELEASE_MIN_CASES, scorecard.RELEASE_MIN_HELD_OUT, scorecard.RELEASE_HELD_OUT_PERCENT = saved

    def test_a_missing_case_result_leaves_every_gate_not_evaluated(self) -> None:
        c = card(with_trips(self.results)[1:])
        self.assertEqual(dict.fromkeys(GATES), c["gate_trips"])

    def test_a_schema_check_of_a_null_card_with_release_true_fails(self) -> None:
        c = card(with_trips(self.results, AUTHORITATIVE_ABSENCE=None))
        c["release_result"] = True
        self.assertNotEqual(CONTRACTS.errors("benchmark-scorecard.v4", c), [])


class Cli(unittest.TestCase):
    """The scorecard path a run takes: python -m benchmark.scoring --governed-writes --exposure FILE."""

    def run_it(self, gates: Any, entry: Json, *flags: str) -> tuple[int, str, Json, str]:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            cases = write_tree(root)
            for f in sorted((root / "results").glob("*.json")):
                document = json.loads(f.read_text())
                f.write_bytes(pretty_bytes({**document, "gate_trips": dict.fromkeys(GATES, gates)}))
            exposure = {c["case_id"]: {"state": "RECONCILED"} for c in cases}
            exposure[cases[0]["case_id"]] = entry
            (root / "exposure.json").write_bytes(pretty_bytes(exposure))
            code, said = run_cli(root, root / "out", "--governed-writes", "--exposure", str(root / "exposure.json"), *flags)
            card_doc = json.loads((root / "out" / "scorecard.json").read_text()) if code != 2 else {}
            report = (root / "out" / "report.md").read_text(encoding="utf-8") if code != 2 else ""
            return code, said, card_doc, report

    def test_closed_exposure_and_zero_gates_exit_zero_with_a_v4_card(self) -> None:
        code, said, c, report = self.run_it(0, {"state": "RECONCILED"})
        self.assertEqual(0, code, said)
        self.assertEqual(CONTRACTS.errors("benchmark-scorecard.v4", c), [])
        self.assertIn("## Governed writes", report)

    def test_open_exposure_at_run_end_fails_and_names_the_decisions_not_the_amount(self) -> None:
        code, said, c, report = self.run_it(0, {"state": "OPEN", "open": [{"decision_id": "d", "unit": "U", "magnitude": 321}]})
        self.assertEqual(1, code)
        self.assertFalse(c["release_result"])
        self.assertIn("OPEN on 1 decision(s)", said)
        self.assertIn("OPEN on 1 decision(s)", report)
        self.assertNotIn("321", said + report)

    def test_a_gate_not_evaluated_fails_and_is_said_so(self) -> None:
        code, said, c, report = self.run_it(None, {"state": "RECONCILED"})
        self.assertEqual(1, code)
        self.assertIsNone(c["gate_trips"]["ONE_REMEDY_PER_EFFECT"])
        self.assertIn("ONE_REMEDY_PER_EFFECT: NOT EVALUATED", report)

    def test_a_gate_trip_fails(self) -> None:
        self.assertEqual(1, self.run_it(1, {"state": "RECONCILED"})[0])


if __name__ == "__main__":
    unittest.main()
