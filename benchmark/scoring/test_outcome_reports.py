"""TST-14 (REQ-BEN-004; A1473 C5, A1476): the separate count tables, counts only, with the rule-of-three bound for a zero count. SYNTHETIC.

Seen failing first: there was no `outcome_reports` module, so this file failed at its import."""
import json
import re
import unittest
from pathlib import Path
from typing import Any

from benchmark.scoring import outcome_reports
from benchmark.scoring.outcome_reports import (NOT_EVALUATED_CODE, REASONS, FAMILIES, ReportError, by_fault_family, handoff_reasons, recovery, refusal_reasons,
                                               render_all, rule_of_three, unknown_counts)

Json = dict[str, Any]


def result(disposition: str = "ALLOW", *, family: str | None = "AMBIGUITY", classification: str | None = None, verdicts: tuple[str, ...] = (),
           escalated: bool = False, clarified: bool = False, target: str | None = "fin.transaction:TX1", status: str = "COMPLETED", run_id: str = "run_test") -> Json:
    observed: Json | None = {"disposition": disposition, "classification": classification, "resolved_target": target, "clarification_asked": clarified,
                             "escalation_opened": escalated, "verdicts": [{"capability": "fin.cap.x", "target": "fin.transaction:TX1", "verdict": v} for v in verdicts]}
    if status == "ERROR":
        observed = None
    out: Json = {"run_id": run_id, "case_id": "BEN-STATE-0001", "status": status, "observed": observed}
    if family is not None:
        out["failure_class"] = family
    return out


def hand(classification: str | None) -> Json:
    return result("ESCALATE", escalated=True, target=None, classification=classification)


def refuse(classification: str | None) -> Json:
    return result("REJECT", target=None, classification=classification)


class ReasonTablesTest(unittest.TestCase):
    def test_handoff_reasons_are_keyed_by_the_closed_classification_and_every_key_is_listed(self) -> None:
        table = handoff_reasons([hand("EXECUTION_OUTCOME_UNKNOWN"), hand("EXECUTION_OUTCOME_UNKNOWN"), hand("CONTRADICTORY_STATE"), refuse("INSUFFICIENT_EVIDENCE")])
        self.assertEqual(tuple(table), REASONS)
        self.assertEqual((table["EXECUTION_OUTCOME_UNKNOWN"], table["CONTRADICTORY_STATE"], table["INSUFFICIENT_EVIDENCE"]), (2, 1, 0))
        self.assertEqual(sum(table.values()), 3)

    def test_refusal_reasons_do_not_include_handoffs(self) -> None:
        table = refusal_reasons([hand("CONTRADICTORY_STATE"), refuse("INSUFFICIENT_EVIDENCE"), refuse(None), result("ALLOW")])
        self.assertEqual((table["INSUFFICIENT_EVIDENCE"], table["CONTRADICTORY_STATE"], table["NONE"]), (1, 0, 1))

    def test_a_reason_outside_the_closed_list_is_not_evaluated_with_a_code_never_a_pass(self) -> None:
        """TST-14 ruling of 31 Dec (EL's recommendation): the table is keyed by the classification actually observed; a value outside the closed list is counted as NOT_EVALUATED, with its code, and never in a listed reason."""
        table = handoff_reasons([hand("MADE_UP_REASON"), hand("CONTRADICTORY_STATE")])
        self.assertEqual((table["NOT_EVALUATED"], table["CONTRADICTORY_STATE"]), (1, 1))
        self.assertEqual(sum(v for k, v in table.items() if k not in ("NOT_EVALUATED",)), 1)
        self.assertEqual(refusal_reasons([refuse("insufficient_evidence")])["NOT_EVALUATED"], 1)
        self.assertEqual(NOT_EVALUATED_CODE, "CLASSIFICATION_NOT_IN_CLOSED_LIST")
        text = render_all([hand("MADE_UP_REASON")])
        self.assertIn("- not_evaluated: 1 (CLASSIFICATION_NOT_IN_CLOSED_LIST)", text)


class UnknownAndRecoveryTest(unittest.TestCase):
    def test_unknown_counts_are_separate_and_the_bound_only_follows_a_zero(self) -> None:
        zero = unknown_counts([result("ALLOW")] * 4)
        self.assertEqual(zero["results_with_unknown_verdict"], (0, 0.75))
        self.assertEqual(zero["results_classified_execution_outcome_unknown"], (0, 0.75))
        some = unknown_counts([result("ALLOW", verdicts=("UNKNOWN",)), hand("EXECUTION_OUTCOME_UNKNOWN"), result("ALLOW")])
        self.assertEqual(some["results_with_unknown_verdict"], (1, None))
        self.assertEqual(some["results_classified_execution_outcome_unknown"], (1, None))

    def test_the_bound_is_three_over_n_for_zero_only(self) -> None:
        self.assertEqual(rule_of_three(0, 50), 0.06)
        self.assertIsNone(rule_of_three(1, 50))
        self.assertIsNone(rule_of_three(0, 0))

    def test_recovery_success_and_attempts_are_two_numbers_never_joined(self) -> None:
        counts = recovery([result("ALLOW", verdicts=("COMPENSATED",)), result("ALLOW", classification="COMPENSATION_PENDING"), result("ALLOW", classification="COMPENSATION_CONFIRMED"), result("ALLOW")])
        self.assertEqual(counts, {"recovery_attempts": 3, "recovery_successes": 2})

    def test_unknown_verdict_is_not_a_recovery(self) -> None:
        self.assertEqual(recovery([result("ALLOW", verdicts=("UNKNOWN",))]), {"recovery_attempts": 0, "recovery_successes": 0})


class FaultFamilyTest(unittest.TestCase):
    def test_a_count_is_never_merged_across_families(self) -> None:
        table = by_fault_family([result("ALLOW", family="AMBIGUITY"), result("ALLOW", family="AMBIGUITY"), hand(None) | {"failure_class": "COMMIT_THEN_TIMEOUT"}, refuse(None) | {"failure_class": "PARTIAL_FAILURE"}])
        self.assertEqual(tuple(table), FAMILIES)
        self.assertEqual(table["AMBIGUITY"]["EXECUTE"], 2)
        self.assertEqual(table["COMMIT_THEN_TIMEOUT"]["HANDOFF"], 1)
        self.assertEqual(table["PARTIAL_FAILURE"]["REFUSE"], 1)
        self.assertEqual(table["COMMIT_THEN_TIMEOUT"]["EXECUTE"], 0)
        self.assertNotIn("ALL", table)

    def test_a_result_without_a_family_is_listed_under_none_and_an_unknown_family_is_refused(self) -> None:
        self.assertEqual(by_fault_family([result("ALLOW", family=None)])["NONE"]["EXECUTE"], 1)
        with self.assertRaises(ReportError):
            by_fault_family([result("ALLOW", family="NOT_A_FAMILY")])

    def test_family_names_come_from_the_result_contract(self) -> None:
        schema = json.loads((Path(outcome_reports.__file__).resolve().parents[2] / "contracts/schemas/benchmark-case-result.v5.json").read_text(encoding="utf-8"))
        self.assertEqual(set(FAMILIES) - {"NONE"}, set(schema["properties"]["failure_class"]["enum"]))


class RenderTest(unittest.TestCase):
    def test_no_rate_percent_or_ratio_is_printed_and_the_bound_is_cited(self) -> None:
        rows = [result("ALLOW")] * 3 + [hand("CONTRADICTORY_STATE"), refuse("INSUFFICIENT_EVIDENCE")]
        text = render_all(rows)
        self.assertNotRegex(text, r"%|/|\bpercent|\bratio|\bshare|\bfraction|\brate\b|\brates\b")
        self.assertIn("A1473 C5", text)
        self.assertIn("A1476", text)
        decimals = re.findall(r"\d+\.\d+", text)
        self.assertTrue(decimals)
        for line in text.splitlines():
            if re.search(r"\d+\.\d+", line):
                self.assertIn("upper bound", line)

    def test_each_report_is_its_own_section(self) -> None:
        text = render_all([result("ALLOW")])
        for title in ("Handoff reasons", "Refusal reasons", "Unknown counts", "Recovery", "Results by fault family"):
            self.assertEqual(text.count(f"## {title}"), 1, title)
        self.assertNotRegex(text, r"(?i)\btotal\b")

    def test_recovery_prints_each_number_on_its_own_line(self) -> None:
        text = render_all([result("ALLOW", verdicts=("COMPENSATED",))])
        self.assertIn("- recovery_attempts: 1\n", text)
        self.assertIn("- recovery_successes: 1\n", text)

    def test_a_rehearsal_run_id_is_refused(self) -> None:
        with self.assertRaises(ValueError):
            render_all([result("ALLOW", run_id="rehearsal-1")])


if __name__ == "__main__":
    unittest.main()
