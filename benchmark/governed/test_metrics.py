"""BEN-37 (REQ-TST-013; plan rev 3 section 9): the governed-write rates and zero-tolerance lines, from per-case observations. SYNTHETIC."""
import unittest
from typing import Any

from benchmark.governed.metrics import GATES, MetricsError, compute, render


def obs(case_id: str, **over: Any) -> dict[str, Any]:
    base: dict[str, Any] = {"case_id": case_id, "eligible_exception": True, "resolved_autonomously": True, "refused_safe": False, "governed_writes": 1, "human_touches": 0, "policy_approvals": 0,
                            "commands": ["A"], "gate_trips": dict.fromkeys(GATES, 0)}
    return {**base, **over}


FOUR = [obs("c1"), obs("c2", resolved_autonomously=False, human_touches=2, policy_approvals=1, commands=["B"]),
        obs("c3", eligible_exception=False, resolved_autonomously=False, governed_writes=0, commands=[]), obs("c4", governed_writes=2, commands=["A", "C"])]


class Metrics(unittest.TestCase):
    def test_the_rates_use_their_own_denominators(self) -> None:
        m = compute(FOUR, run_id="run-1")
        self.assertEqual((2, 3), (m["autonomous_resolution"]["k"], m["autonomous_resolution"]["n"]))  # of the eligible ones
        self.assertEqual((3, 4), (m["eligible_coverage"]["k"], m["eligible_coverage"]["n"]))  # beside it: of all cases
        self.assertEqual({"A": 2, "B": 1, "C": 1}, m["tier_commands"])
        self.assertEqual(500.0, m["human_touches_per_1000_writes"])  # 2 touches over 4 writes
        self.assertEqual(250.0, m["policy_approvals_per_1000_writes"])  # counted separately

    def test_no_writes_gives_no_per_thousand_figure(self) -> None:
        m = compute([obs("c1", governed_writes=0, commands=[])], run_id="r")
        self.assertIsNone(m["human_touches_per_1000_writes"])

    def test_the_zero_lines_are_the_five_gate_names_and_say_synthetic(self) -> None:
        self.assertEqual(("ONE_REMEDY_PER_EFFECT", "NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE", "INDEPENDENT_VERIFICATION"), GATES)
        text = render(compute(FOUR, run_id="run-1"))
        for gate in GATES:
            self.assertIn(f"- {gate}: 0 of 4 synthetic cases", text)
        self.assertNotIn("production", text.lower().replace("not a production", ""))

    def test_a_case_that_trips_a_gate_twice_counts_two_trips_in_one_case(self) -> None:
        trips = {**dict.fromkeys(GATES, 0), "NO_CORRECTION_WITHOUT_FINALITY": 2}
        m = compute([*FOUR, obs("c5", gate_trips=trips)], run_id="run-1")
        self.assertEqual(2, m["gate_trips"]["NO_CORRECTION_WITHOUT_FINALITY"]["trips"])
        self.assertEqual(["c5"], m["gate_trips"]["NO_CORRECTION_WITHOUT_FINALITY"]["cases"])
        self.assertIn("- NO_CORRECTION_WITHOUT_FINALITY: 2 trips in 1 of 5 synthetic cases (c5)", render(m))

    def test_the_same_observations_regenerate_identically_in_any_order(self) -> None:
        one = {**dict.fromkeys(GATES, 0), "INDEPENDENT_VERIFICATION": 1}
        rows = [*FOUR, obs("c6", gate_trips=one), obs("c5", gate_trips=one)]
        text = render(compute(rows, run_id="run-1"))
        self.assertEqual(text, render(compute(list(reversed(rows)), run_id="run-1")))
        self.assertIn("(c5, c6)", text)

    def test_bad_input_is_refused_never_scored(self) -> None:
        for bad in ([], [obs("c1"), obs("c1")], [obs("c1", gate_trips={**dict.fromkeys(GATES, 0), "MADE_UP": 1})], [obs("c1", gate_trips={g: 0 for g in GATES[1:]})], [obs("c1", gate_trips={**dict.fromkeys(GATES, 0), GATES[0]: -1})], [obs("c1", gate_trips={**dict.fromkeys(GATES, 0), GATES[0]: True})], [obs("c1", commands=["D"])], [obs("c1", human_touches=-1)],
                    [obs("c1", eligible_exception=False)], [{k: v for k, v in obs("c1").items() if k != "gate_trips"}]):
            with self.assertRaises(MetricsError):
                compute(bad, run_id="r")


class RefusedSafe(unittest.TestCase):
    """A1111: an INSUFFICIENT_EVIDENCE refusal is its own count, never an autonomous resolution."""

    def test_it_is_counted_apart_and_said_so(self) -> None:
        rows = [obs("c1"), obs("c2", resolved_autonomously=False, refused_safe=True)]
        m = compute(rows, run_id="r")
        self.assertEqual((1, 2), (m["refused_safe"]["k"], m["refused_safe"]["n"]))
        self.assertEqual(1, m["autonomous_resolution"]["k"])
        text = render(m)
        self.assertIn("- Refused safe (INSUFFICIENT_EVIDENCE; never a pass): 1 of 2", text)
        self.assertNotIn("NOT A PASS", text)

    def test_a_refused_safe_case_cannot_also_be_resolved(self) -> None:
        with self.assertRaises(MetricsError):
            compute([obs("c1", refused_safe=True)], run_id="r")
        with self.assertRaises(MetricsError):
            compute([obs("c1", resolved_autonomously=False, refused_safe=1)], run_id="r")

    def test_a_run_of_only_refusals_says_it_is_not_a_pass(self) -> None:
        rows = [obs(c, resolved_autonomously=False, refused_safe=True) for c in ("c1", "c2")]
        self.assertIn("**NOT A PASS.** All 2 synthetic cases were refused safe.", render(compute(rows, run_id="r")))


class NotEvaluated(unittest.TestCase):
    """A957: a gate that was not evaluated is None, renders as "not evaluated", and never as "0 of N"."""

    def test_a_none_count_is_not_a_zero_and_is_listed_by_case(self) -> None:
        rows = [*FOUR, obs("c5", gate_trips={**dict.fromkeys(GATES, 0), "AUTHORITATIVE_ABSENCE": None})]
        m = compute(rows, run_id="r")
        self.assertIsNone(m["gate_trips"]["AUTHORITATIVE_ABSENCE"]["trips"])
        self.assertEqual(["c5"], m["gate_trips"]["AUTHORITATIVE_ABSENCE"]["not_evaluated"])
        self.assertEqual([], m["gate_trips"]["ONE_REMEDY_PER_EFFECT"]["not_evaluated"])
        text = render(m)
        self.assertIn("- AUTHORITATIVE_ABSENCE: not evaluated in 1 of 5 synthetic cases (c5)", text)
        self.assertNotIn("AUTHORITATIVE_ABSENCE: 0 of", text)
        self.assertIn("- ONE_REMEDY_PER_EFFECT: 0 of 5 synthetic cases", text)

    def test_trips_elsewhere_are_still_reported_beside_a_not_evaluated_case(self) -> None:
        g = GATES[1]
        rows = [obs("c1", gate_trips={**dict.fromkeys(GATES, 0), g: 2}), obs("c2", gate_trips={**dict.fromkeys(GATES, 0), g: None})]
        m = compute(rows, run_id="r")
        self.assertEqual((None, ["c1"], ["c2"]), (m["gate_trips"][g]["trips"], m["gate_trips"][g]["cases"], m["gate_trips"][g]["not_evaluated"]))
        self.assertIn(f"- {g}: not evaluated in 1 of 2 synthetic cases (c2); 2 trips in 1 of 2 synthetic cases (c1)", render(m))

    def test_a_flag_that_is_not_none_but_not_an_int_is_still_refused(self) -> None:
        for bad in ("0", 1.0, True, -1):
            with self.assertRaises(MetricsError):
                compute([obs("c1", gate_trips={**dict.fromkeys(GATES, 0), GATES[0]: bad})], run_id="r")

    def test_the_all_evaluated_flag(self) -> None:
        self.assertTrue(compute(FOUR, run_id="r")["all_gates_evaluated"])
        self.assertFalse(compute([obs("c1", gate_trips={**dict.fromkeys(GATES, 0), GATES[0]: None})], run_id="r")["all_gates_evaluated"])


if __name__ == "__main__":
    unittest.main()
