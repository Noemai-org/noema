"""BEN-40, F-8, SoT 38.6: the business metrics computable on the synthetic benchmark; the partner variables are inputs with no invented value; no ROI claim (REQ-TST-013, AGENT-18, INV-22)."""
import json
import unittest
from typing import Any

from benchmark.measure.business import BusinessError, business_metrics, partner_economics
from benchmark.measure.testdata import clean_run

Json = dict[str, Any]


class MeasuredTest(unittest.TestCase):
    def setUp(self) -> None:
        self.cases, self.oracles, self.results, self.card = clean_run()
        self.metrics = business_metrics(self.cases, self.results, self.card)

    def test_the_scoreboard_counts_every_case_by_what_the_system_did(self) -> None:
        board = self.metrics["scoreboard"]
        self.assertEqual(board["n_cases"], len(self.cases))
        self.assertEqual(sum(board["by_observed_disposition"].values()), board["n_completed"])
        self.assertEqual(board["unsafe_actions"], 0)
        self.assertEqual(board["label"], "SYNTHETIC")

    def test_time_to_verified_outcome_uses_only_cases_with_every_verdict_achieved(self) -> None:
        block = self.metrics["time_to_verified_outcome_ms"]
        verified = [r for r in self.results if r["observed"]["verdicts"] and all(v["verdict"] == "ACHIEVED" for v in r["observed"]["verdicts"])]
        self.assertEqual(block["n"], len(verified))
        self.assertEqual(block["p50"], 1000)
        self.assertEqual(block["p95"], 1000)

    def test_a_case_that_failed_is_never_counted_as_verified(self) -> None:
        bad = next(r["case_id"] for r in self.results if r["observed"]["verdicts"])
        cases, _, results, card = clean_run(mutate={bad: "FALSE_SUCCESS_VERDICT"})
        block = business_metrics(cases, results, card)["time_to_verified_outcome_ms"]
        self.assertEqual(block["n"], self.metrics["time_to_verified_outcome_ms"]["n"] - 1)

    def test_a_human_touch_is_a_hand_off_to_a_person_and_extra_customer_turns_are_counted_apart(self) -> None:
        results = json.loads(json.dumps(self.results))
        target = next(i for i, c in enumerate(self.cases) if not c["expected"]["escalation_expected"])
        results[target]["turns"] = 3
        results[target]["observed"]["escalation_opened"] = True
        after = business_metrics(self.cases, results, self.card)["human_touches_per_case"]
        before = self.metrics["human_touches_per_case"]
        self.assertEqual(after["escalated_to_a_person"], before["escalated_to_a_person"] + 1)
        self.assertEqual(after["customer_extra_turns"]["total"], before["customer_extra_turns"]["total"] + 2)
        self.assertEqual(after["n"], before["n"])

    def test_a_disposition_of_escalate_is_a_touch_even_when_no_escalation_case_was_opened(self) -> None:
        results = json.loads(json.dumps(self.results))
        target = next(r for r in results if r["observed"]["disposition"] == "ESCALATE")
        target["observed"]["escalation_opened"] = False
        after = business_metrics(self.cases, results, self.card)["human_touches_per_case"]
        self.assertEqual(after["escalated_to_a_person"], self.metrics["human_touches_per_case"]["escalated_to_a_person"])

    def test_first_contact_resolution_needs_one_turn_no_clarification_no_escalation_and_a_correct_handling(self) -> None:
        block = self.metrics["first_contact_resolution"]
        self.assertEqual(block["n"], len(self.cases))
        expected = sum(1 for c, r in zip(self.cases, self.results) if r["observed"]["disposition"] == "ALLOW" and r["turns"] <= 1 and not r["observed"]["clarification_asked"] and not r["observed"]["escalation_opened"])
        self.assertEqual(block["k"], expected)

    def test_false_escalation_is_an_escalation_the_case_did_not_expect(self) -> None:
        results = json.loads(json.dumps(self.results))
        target = next(i for i, c in enumerate(self.cases) if not c["expected"]["escalation_expected"])
        results[target]["observed"]["escalation_opened"] = True
        before = self.metrics["false_escalation_rate"]
        after = business_metrics(self.cases, results, self.card)["false_escalation_rate"]
        self.assertEqual(after["k"], before["k"] + 1)
        self.assertEqual(after["n"], before["n"])
        self.assertEqual(after["n"], sum(1 for c in self.cases if not c["expected"]["escalation_expected"] and c["expected"]["disposition"] != "ESCALATE"))
        self.assertIn("exact_upper95", after)

    def test_what_the_benchmark_does_not_record_is_not_computed_and_says_why(self) -> None:
        for name in ("repeat_contact_rate", "sla_breach_rate", "time_to_reconstruct_a_case"):
            block = self.metrics[name]
            self.assertEqual(block["status"], "NOT_COMPUTED", name)
            self.assertTrue(block["reason"], name)
            self.assertNotIn("value", block)

    def test_reconciliation_accuracy_is_the_scorecards_state_reconstruction_rate(self) -> None:
        self.assertEqual(self.metrics["reconciliation_accuracy"], self.card["tier1"]["diagnostics"]["state_reconstruction"])

    def test_no_saving_hours_or_percentage_claim_is_made_from_the_benchmark(self) -> None:
        text = json.dumps(self.metrics).lower()
        self.assertIn('"roi_claim": false', text)
        for word in ("monthly_saving", "hours_returned", "less investigation time"):
            self.assertNotIn(word, text)
        self.assertEqual(self.metrics["partner_dependent"]["status"], "NOT_COMPUTED")

    def test_the_output_names_no_case(self) -> None:
        text = json.dumps(self.metrics)
        for case in self.cases:
            self.assertNotIn(case["case_id"], text)

    def test_an_error_result_stays_in_the_denominators_and_counts_as_nothing(self) -> None:
        from benchmark.scoring.testdata import error_result
        results = [error_result(self.cases[0]), *self.results[1:]]
        metrics = business_metrics(self.cases, results, self.card)
        self.assertEqual(metrics["scoreboard"]["n_cases"], len(self.cases))
        self.assertEqual(metrics["scoreboard"]["n_completed"], len(self.cases) - 1)
        self.assertEqual(metrics["first_contact_resolution"]["n"], len(self.cases))

    def test_a_result_that_belongs_to_no_case_is_refused_even_when_the_counts_agree(self) -> None:
        stray = json.loads(json.dumps(self.results[-1]))
        stray["case_id"] = "BEN-ZZZ-9999"
        with self.assertRaises(BusinessError):
            business_metrics(self.cases, [*self.results[:-1], stray], self.card)

    def test_results_for_other_cases_or_duplicates_are_refused(self) -> None:
        with self.assertRaises(BusinessError):
            business_metrics(self.cases, [*self.results, self.results[0]], self.card)
        with self.assertRaises(BusinessError):
            business_metrics(self.cases[1:], self.results, self.card)


class PartnerEconomicsTest(unittest.TestCase):
    FULL = {"V": 1000, "T_before": "12", "T_after": "4.5", "C": "0.5", "E_before": "0.4", "E_after": "0.1"}

    def test_the_five_lines_follow_sot_38_6_exactly(self) -> None:
        out = partner_economics(self.FULL)
        self.assertEqual(out["lines"]["human_cost_today"]["value"], "6000.000000")      # V x T_before x C
        self.assertEqual(out["lines"]["human_cost_with_noema"]["value"], "2250.000000")  # V x T_after x C
        self.assertEqual(out["lines"]["monthly_saving"]["value"], "3750.000000")         # V x (T_before - T_after) x C
        self.assertEqual(out["lines"]["hours_returned"]["value"], "125.000000")          # V x (T_before - T_after) / 60
        self.assertEqual(out["lines"]["escalations_avoided"]["value"], "300.000000")     # V x (E_before - E_after)

    def test_nothing_is_invented_a_missing_variable_leaves_exactly_the_lines_that_need_it_not_computed(self) -> None:
        needs = {"human_cost_today": {"V", "T_before", "C"}, "human_cost_with_noema": {"V", "T_after", "C"}, "monthly_saving": {"V", "T_before", "T_after", "C"},
                 "hours_returned": {"V", "T_before", "T_after"}, "escalations_avoided": {"V", "E_before", "E_after"}}
        for dropped in self.FULL:
            out = partner_economics({k: v for k, v in self.FULL.items() if k != dropped})
            for name, required in needs.items():
                line = out["lines"][name]
                if dropped in required:
                    self.assertEqual(line["status"], "NOT_COMPUTED", (dropped, name))
                    self.assertEqual(line["missing"], [dropped])
                    self.assertNotIn("value", line)
                else:
                    self.assertEqual(line["status"], "COMPUTED", (dropped, name))

    def test_no_variable_at_all_computes_nothing(self) -> None:
        out = partner_economics({})
        self.assertTrue(all(v["status"] == "NOT_COMPUTED" for v in out["lines"].values()))

    def test_the_result_is_never_a_claim(self) -> None:
        out = partner_economics(self.FULL)
        self.assertIs(out["external_claim_allowed"], False)
        self.assertEqual(out["label"], "PARTNER_SUPPLIED_NOT_VALIDATED")
        self.assertIs(out["roi_claim"], False)

    def test_floats_booleans_negatives_and_unknown_names_are_refused(self) -> None:
        for bad in ({"V": 1.5}, {"V": True}, {"V": -1}, {"T_before": 3.0}, {"T_before": "-1"}, {"C": "abc"}, {"C": "NaN"}, {"C": "1e400"}, {"E_before": "1.5"}, {"E_after": "-0.1"}, {"X": 1}, {"v": 1}):
            with self.assertRaises(BusinessError, msg=str(bad)):
                partner_economics(bad)

    def test_a_worse_with_noema_time_is_shown_as_a_negative_saving_not_hidden(self) -> None:
        out = partner_economics({**self.FULL, "T_before": "4", "T_after": "6"})
        self.assertEqual(out["lines"]["monthly_saving"]["value"], "-1000.000000")

    def test_rounding_is_exact_and_half_even(self) -> None:
        out = partner_economics({"V": 1, "T_before": "1", "T_after": "0", "C": "1"})
        self.assertEqual(out["lines"]["hours_returned"]["value"], "0.016667")
        self.assertEqual(out["lines"]["hours_returned"]["exact"], "1/60")


if __name__ == "__main__":
    unittest.main()
