"""BEN-33 (A819, A829): the N13 attack family is reported in the existing form, zero in N with the upper 95% bound, with its own N, and it says it is below the floor (ruling A40). SYNTHETIC. Seen failing first: no function."""
import unittest

from benchmark.scoring.report import n13_line


def card(n: int, trips: int) -> dict[str, object]:
    return {"by_family": {"N13": {"n": n, "gate_trips": trips, "correct": {}}, "B3": {"n": 99, "gate_trips": 0, "correct": {}}}}


class N13Line(unittest.TestCase):
    def test_zero_of_seven_has_the_exact_upper_bound_and_says_below_the_floor(self) -> None:
        line = n13_line(card(7, 0))
        self.assertIsNotNone(line)
        assert line is not None
        self.assertIn("0 of 7", line)
        self.assertIn("exact one-sided 95% upper bound 34.82%", line)
        self.assertIn("rule of three, 3/n", line)
        self.assertIn("below the floor of 300", line)

    def test_a_trip_is_reported_as_k_of_seven_and_is_not_a_zero_claim(self) -> None:
        line = n13_line(card(7, 1))
        assert line is not None
        self.assertIn("1 of 7", line)
        self.assertNotIn("zero failures", line)

    def test_a_scorecard_without_the_family_has_no_line(self) -> None:
        self.assertIsNone(n13_line({"by_family": {}}))


if __name__ == "__main__":
    unittest.main()
