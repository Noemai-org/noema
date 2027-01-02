"""PLT-02 (REQ-AGT-001; AGENTS section 11): the trace check accepts every task-ID prefix of the plan. The NEU prefix (NEU-01 to NEU-09, plan v1.46) and the ING prefix (ING-01 to ING-14, A1914) are among them; a prefix the
plan does not have, and a NEU number outside two digits, are still refused."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import check_pr_trace as trace  # noqa: E402


def body(task: str) -> str:
    return f"Task {task}, REQ-AGT-001, INV-14.\n"


class TaskPrefixes(unittest.TestCase):
    def test_a_body_naming_a_neu_task_passes_the_trace_check(self):
        for n in range(1, 10):
            with self.subTest(task=f"NEU-0{n}"):
                self.assertEqual(trace.missing(body(f"NEU-0{n}")), [])

    def test_a_prefix_the_plan_does_not_have_is_still_refused(self):
        self.assertEqual(len(trace.missing(body("XYZ-03"))), 1)
        self.assertEqual(len(trace.missing(body("NEU-3"))), 1)
        self.assertEqual(len(trace.missing(body("NEU-003"))), 1)

    def test_a_body_naming_an_ing_task_passes_the_trace_check(self):
        # A1914: the agent-access tasks are ING-01 to ING-14 (the design's build order; A1946, owned by BO2).
        for n in range(1, 15):
            with self.subTest(task=f"ING-{n:02d}"):
                self.assertEqual(trace.missing(body(f"ING-{n:02d}")), [])
        self.assertEqual(len(trace.missing(body("ING-1"))), 1)
        self.assertEqual(len(trace.missing(body("ING-001"))), 1)
        # A2176 (SR on #1753): a longer word that ends in ING is not the ING prefix. Without the leading word boundary, KING-01 and XING-01 would pass as ING-01.
        for word in ("KING-01", "XING-01"):
            with self.subTest(refused=word):
                self.assertEqual(len(trace.missing(body(word))), 1, f"{word} must not count as a task ID")

    def test_an_existing_prefix_still_passes(self):
        self.assertEqual(trace.missing(body("PCK-07")), [])


class AccountsAndWebPrefixes(unittest.TestCase):
    def test_the_accounts_and_website_tasks_pass_the_trace_check(self):
        # CR-2026-12-31-product-design-v3-1: ACC-01, WEB-01 and WEB-02 are the accounts and public-site tasks (owner WEB).
        for task in ("ACC-01", "WEB-01", "WEB-02"):
            with self.subTest(task=task):
                self.assertEqual(trace.missing(body(task)), [])

    def test_a_number_outside_two_digits_is_still_refused(self):
        self.assertEqual(len(trace.missing(body("ACC-1"))), 1)
        self.assertEqual(len(trace.missing(body("WEB-001"))), 1)


if __name__ == "__main__":
    unittest.main()
