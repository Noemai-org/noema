"""BEN-GROUPS (A2381): The four outcomes are scored separately and never blended. SYNTHETIC."""
import unittest

from benchmark.scoring.group_report import GroupMapError, render_groups, score_by_group, split
from benchmark.scoring import testdata as td


class GroupReport(unittest.TestCase):
    def setUp(self) -> None:
        self.cases = [td.make_case("BEN-STATE-0001"), td.make_case("BEN-STATE-0002")]
        self.groups = {"BEN-STATE-0001": "EXECUTE", "BEN-STATE-0002": "REFUSE"}

    def test_split_requires_exactly_one_group_per_scenario(self) -> None:
        self.assertEqual(split(self.cases, self.groups), {"EXECUTE": ["BEN-STATE-0001"], "REFUSE": ["BEN-STATE-0002"], "HOLD": [], "HANDOFF": []})
        for bad in ({"BEN-STATE-0001": "EXECUTE"}, {**self.groups, "BEN-STATE-9999": "REFUSE"}, {**self.groups, "BEN-STATE-0002": "BOTH"}):
            with self.assertRaises(GroupMapError):
                split(self.cases, bad)

    def test_each_group_has_its_own_n_and_no_blended_total(self) -> None:
        oracles = [td.make_oracle(c["case_id"]) for c in self.cases]
        cards = score_by_group(self.cases, oracles, [], td.REGISTRY, self.groups, run_id="r1")
        self.assertEqual({g: c["n_cases"] for g, c in cards.items()}, {"EXECUTE": 1, "REFUSE": 1, "HOLD": 0, "HANDOFF": 0})
        text = render_groups(cards)
        self.assertIn("### EXECUTE (n=1)", text)
        self.assertIn("### REFUSE (n=1)", text)
        self.assertNotIn("n=2", text)


if __name__ == "__main__":
    unittest.main()
