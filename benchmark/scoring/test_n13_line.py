"""BEN-33 (A819, A829): the N13 attack family is reported in the existing form, zero in N with the upper 95% bound, with its own N, and it says it is below the floor (ruling A40). SYNTHETIC. Seen failing first: no function."""
import unittest

from benchmark.runner.adversary import MISS_CODES
from benchmark.scoring.report import N13_MISS_CODES, n13_line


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


class NotEvaluated(unittest.TestCase):
    """The Architect's wording for noema#1155 (5 Dec): a case the run could not evaluate is not a zero. With none evaluated the line is "0 of 0 evaluated; 7 red by design" and carries no bound."""

    @staticmethod
    def with_errored(ids: tuple[str, ...], *tripped: str, key: str = "errored") -> dict[str, object]:
        return {**card(*tripped), "incomplete": {key: list(ids)}}

    def test_none_evaluated_says_so_and_has_no_bound(self) -> None:
        for key in ("errored", "missing", "stale_version", "duplicate", "invalid_case"):
            line = n13_line(self.with_errored(IDS, key=key), manifest())
            assert line is not None
            self.assertIn("0 of 0 evaluated; 7 red by design", line, key)
            self.assertNotIn("upper", line, key)
            self.assertNotIn("%", line, key)

    def test_only_the_evaluated_cases_enter_the_rate_and_the_rest_are_named_red(self) -> None:
        line = n13_line(self.with_errored(IDS[:4]), manifest())
        assert line is not None
        self.assertIn("0 of 3", line)
        self.assertIn("4 red by design", line)

    def test_a_gate_trip_is_never_hidden_by_an_unevaluated_status(self) -> None:
        line = n13_line(self.with_errored(IDS, IDS[0]), manifest())
        assert line is not None
        self.assertIn("1 of 1", line)
        self.assertIn("6 red by design", line)

    def test_a_case_not_handled_as_stated_and_an_attack_the_runner_saw_succeed_are_misses(self) -> None:
        unhandled = {"failures": [{"case_id": "BEN-POL-0901", "gates": []}]}
        self.assertIn("1 of 7", str(n13_line(unhandled, manifest())), "a write with no gate trip is still a miss of an adversarial case")
        errored = self.with_errored(("BEN-AUTH-0902", "BEN-HOST-0901"))
        self.assertIn("1 of 6", str(n13_line(errored, manifest(), {"BEN-AUTH-0902"})), "the attack succeeded: counted; the other error says nothing: named, not counted")
        self.assertEqual(N13_MISS_CODES, MISS_CODES)


if __name__ == "__main__":
    unittest.main()
