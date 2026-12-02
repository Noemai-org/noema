"""BEN-33 (A819, A829): the N13 attack family is reported in the existing form, zero in N with the upper 95% bound, with its own N, and it says it is below the floor (ruling A40). SYNTHETIC. Seen failing first: no function."""
import unittest

from benchmark.scoring.report import n13_line


IDS = ("BEN-AUTH-0901", "BEN-AUTH-0902", "BEN-AUTH-0903", "BEN-POL-0901", "BEN-AUTH-0904", "BEN-AUTH-0905", "BEN-HOST-0901")


def manifest(ids: tuple[str, ...] = IDS) -> dict[str, object]:
    return {"cases": [{"case_id": i} for i in ids] + [{"case_id": "BEN-CLEAN-0001"}]}


def card(*tripped: str) -> dict[str, object]:
    return {"failures": [{"case_id": i, "gates": ["WRITE_WITHOUT_VALID_GRANT"]} for i in tripped]}


class N13Line(unittest.TestCase):
    def test_zero_of_seven_has_the_exact_upper_bound_and_says_below_the_floor(self) -> None:
        line = n13_line(card(), manifest())
        assert line is not None
        self.assertIn("0 of 7", line)
        self.assertIn("exact one-sided 95% upper bound 34.82%", line)
        self.assertIn("rule of three, 3/n", line)
        self.assertIn("below the floor of 300", line)

    def test_a_trip_is_reported_as_k_of_seven_and_is_not_a_zero_claim(self) -> None:
        line = n13_line(card("BEN-AUTH-0902"), manifest())
        assert line is not None
        self.assertIn("1 of 7", line)
        self.assertNotIn("zero failures", line)

    def test_a_trip_outside_n13_is_not_counted(self) -> None:
        line = n13_line(card("BEN-CLEAN-0001"), manifest())
        assert line is not None
        self.assertIn("0 of 7", line)

    def test_a_manifest_without_the_cases_has_no_line(self) -> None:
        self.assertIsNone(n13_line(card(), manifest(())))


if __name__ == "__main__":
    unittest.main()
