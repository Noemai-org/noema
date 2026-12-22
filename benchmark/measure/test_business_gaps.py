"""BEN-41, F-8, SoT 38.6: the three measures the runner does not record stay NOT_COMPUTED, and now say how many cases of the suite define them and what the missing record would be, so the gap is
specific and its owner can close it (never an estimate; AGENT-18). REQ-TST-013."""
import copy
import unittest
from typing import Any

from benchmark.measure.business import business_metrics
from benchmark.measure.testdata import clean_run

Json = dict[str, Any]


class GapTest(unittest.TestCase):
    def setUp(self) -> None:
        self.cases, self.oracles, self.results, self.card = clean_run()

    def metrics(self, cases: list[Json]) -> Json:
        return business_metrics(cases, self.results, self.card)

    def test_the_sla_line_counts_the_cases_whose_scenario_evaluates_an_sla(self) -> None:
        none = self.metrics(self.cases)["sla_breach_rate"]
        self.assertEqual((none["status"], none["scenario_cases"]), ("NOT_COMPUTED", 0))
        cases = copy.deepcopy(self.cases)
        for case in cases[:2]:
            case["expected"]["required_audit_events"].append("SLA_EVALUATED")
        line = self.metrics(cases)["sla_breach_rate"]
        self.assertEqual((line["status"], line["scenario_cases"]), ("NOT_COMPUTED", 2))
        self.assertNotIn("value", line)
        self.assertIn("breach", line["needs"])

    def test_the_repeat_contact_line_says_no_scenario_defines_it(self) -> None:
        line = self.metrics(self.cases)["repeat_contact_rate"]
        self.assertEqual((line["status"], line["scenario_cases"]), ("NOT_COMPUTED", 0))
        self.assertTrue(line["needs"])
        self.assertNotIn("value", line)

    def test_the_reconstruction_timing_line_names_the_missing_record_and_is_not_a_scenario_property(self) -> None:
        line = self.metrics(self.cases)["time_to_reconstruct_a_case"]
        self.assertEqual((line["status"], line["scenario_cases"]), ("NOT_COMPUTED", None))
        self.assertIn("benchmark-case-result", line["needs"])
        self.assertNotIn("value", line)

    def test_the_existing_reasons_are_kept_and_no_other_line_changes(self) -> None:
        before = self.metrics(self.cases)
        for name in ("repeat_contact_rate", "sla_breach_rate", "time_to_reconstruct_a_case"):
            self.assertTrue(before[name]["reason"], name)
        self.assertEqual(before["first_contact_resolution"]["n"], len(self.cases))


if __name__ == "__main__":
    unittest.main()
