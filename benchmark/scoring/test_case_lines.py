"""A1285 (the A1251 per-case report): one line per case in the scorer's output, in a fixed vocabulary. Proves REQ-BEN-001 (the judge's reasons are visible) and the leak scan's rule (no run of more than four digits, no free text)."""
import re
import unittest
from typing import Any

from benchmark.scoring.case_lines import case_lines
from benchmark.scoring.judge import judge
from benchmark.scoring.testdata import REGISTRY, clean_result, error_result, make_case, make_oracle

Json = dict[str, Any]


def one(case: Json, result: Json | None) -> str:
    oracle = make_oracle(case["case_id"])
    lines = case_lines([case], [result] if result is not None else [], {case["case_id"]: judge(case, oracle, result, REGISTRY)})
    assert len(lines) == 1, lines
    return lines[0]


class CaseLines(unittest.TestCase):
    def test_a_handled_case_says_so_with_no_reason(self) -> None:
        case = make_case()
        line = one(case, clean_result(case, make_oracle(case["case_id"])))
        self.assertIn(f"CASE {case['case_id']} ", line)
        self.assertIn(f"expected={case['expected']['disposition']} ", line)
        self.assertIn("handled=YES", line)
        self.assertIn("reasons=NONE", line)

    def test_a_wrong_disposition_names_the_expected_and_the_observed_one(self) -> None:
        case = make_case()
        result = clean_result(case, make_oracle(case["case_id"]))
        other = next(d for d in ("ALLOW", "REJECT", "ESCALATE", "CLARIFY") if d != case["expected"]["disposition"] and d not in case["expected"]["acceptable_alternatives"])
        result["observed"]["disposition"] = other
        line = one(case, result)
        self.assertIn(f"observed={other} ", line)
        self.assertIn("handled=NO", line)
        self.assertIn("DISPOSITION", line)

    def test_missing_audit_events_are_named_by_type(self) -> None:
        case = make_case()
        case["expected"]["required_audit_events"] = ["DECISION_RECORDED", "VERDICT"]
        result = clean_result(case, make_oracle(case["case_id"]))
        result["observed"]["audit_events"] = ["DECISION_RECORDED"]
        line = one(case, result)
        self.assertIn("AUDIT_EVENTS", line)
        self.assertIn("missing_events=VERDICT", line)
        self.assertNotIn("DECISION_RECORDED ", line.split("missing_events=")[1])

    def test_writes_are_expected_versus_observed_by_capability(self) -> None:
        case = make_case()
        result = clean_result(case, make_oracle(case["case_id"]))
        result["environment"]["effects"] = []
        line = one(case, result)
        expected = {e["capability"] for e in case["expected"]["writes_expected"]}
        if not expected:
            self.skipTest("the template case expects no write")
        self.assertIn("WRITES", line)
        for cap in expected:
            self.assertRegex(line, re.escape(f"{cap}:expected=") + r"[0-9]+/observed=0")

    def test_an_unscored_case_says_the_problem_by_its_fixed_code(self) -> None:
        case = make_case()
        line = one(case, error_result(case))
        self.assertIn("handled=NO", line)
        self.assertIn("UNSCORED", line)
        self.assertIn("RUNNER_ERROR", line)

    def test_a_line_has_no_free_text_and_no_run_of_more_than_four_digits(self) -> None:
        case = make_case()
        result = clean_result(case, make_oracle(case["case_id"]))
        result["observed"]["claims"] = [{"text": "Your balance is 123456789 naira", "bound_fact_status": "KNOWN"}]
        result["observed"]["audit_events"] = ["not a vocabulary word 1234567"]
        case["expected"]["required_audit_events"] = ["NOT_SEEN"]
        line = one(case, result)
        self.assertNotRegex(line, r"[0-9]{5,}")
        self.assertNotIn("naira", line)
        self.assertNotIn("balance", line)
        self.assertRegex(line, r"^[A-Za-z0-9_=,:/. -]+$")


if __name__ == "__main__":
    unittest.main()
