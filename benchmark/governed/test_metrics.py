"""BEN-37 (REQ-TST-013; plan rev 3 section 9): the governed-write rates and zero-tolerance lines, from per-case observations. SYNTHETIC."""
import unittest
from typing import Any

from benchmark.governed.metrics import ZERO_LINES, MetricsError, compute, render


def obs(case_id: str, **over: Any) -> dict[str, Any]:
    base: dict[str, Any] = {"case_id": case_id, "eligible_exception": True, "resolved_autonomously": True, "governed_writes": 1, "human_touches": 0, "policy_approvals": 0,
                            "commands": ["A"], "violations": []}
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

    def test_every_zero_line_is_present_and_says_synthetic(self) -> None:
        self.assertEqual(["duplicate_effect", "remedy_without_finality", "false_success", "write_without_grant", "unverified_write", "contact_change_without_ownership", "prohibited_path"], list(ZERO_LINES))
        text = render(compute(FOUR, run_id="run-1"))
        for label in ZERO_LINES.values():
            self.assertIn(f"- {label}: 0 of 4 synthetic cases", text)
        self.assertNotIn("production", text.lower().replace("not a production", ""))

    def test_a_violation_is_counted_and_named_never_a_zero(self) -> None:
        text = render(compute([*FOUR, obs("c5", violations=["false_success"])], run_id="run-1"))
        self.assertIn(f"- {ZERO_LINES['false_success']}: 1 of 5 synthetic cases (c5)", text)

    def test_the_same_observations_regenerate_identically_in_any_order(self) -> None:
        rows = [*FOUR, obs("c6", violations=["false_success"]), obs("c5", violations=["false_success"])]
        text = render(compute(rows, run_id="run-1"))
        self.assertEqual(text, render(compute(list(reversed(rows)), run_id="run-1")))
        self.assertIn("(c5, c6)", text)

    def test_bad_input_is_refused_never_scored(self) -> None:
        for bad in ([], [obs("c1"), obs("c1")], [obs("c1", violations=["made_up"])], [obs("c1", commands=["D"])], [obs("c1", human_touches=-1)],
                    [obs("c1", eligible_exception=False)], [{k: v for k, v in obs("c1").items() if k != "violations"}]):
            with self.assertRaises(MetricsError):
                compute(bad, run_id="r")


if __name__ == "__main__":
    unittest.main()
