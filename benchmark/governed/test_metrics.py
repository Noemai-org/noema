"""BEN-37 (REQ-TST-013; plan rev 3 section 9): the governed-write rates and zero-tolerance lines, from per-case observations. SYNTHETIC."""
import unittest
from typing import Any

from benchmark.governed.metrics import GATES, MetricsError, compute, render


def obs(case_id: str, **over: Any) -> dict[str, Any]:
    base: dict[str, Any] = {"case_id": case_id, "eligible_exception": True, "resolved_autonomously": True, "governed_writes": 1, "human_touches": 0, "policy_approvals": 0,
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
                    [obs("c1", eligible_exception=False)], [{k: v for k, v in obs("c1").items() if k != "violations"}]):
            with self.assertRaises(MetricsError):
                compute(bad, run_id="r")


if __name__ == "__main__":
    unittest.main()
