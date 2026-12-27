"""The support report: which cases this build can run, and exactly what stops the rest (no case is ever dropped from the count)."""
import copy
import unittest
from dataclasses import replace

from benchmark.runner.support import report
from benchmark.runner.suite import load_suite
from benchmark.runner.test_suite import suite_dir


class Support(unittest.TestCase):
    def test_every_case_is_counted_once(self) -> None:
        suite = load_suite(suite_dir())
        r = report(suite)
        self.assertEqual(r["total"], 327)
        self.assertEqual(r["runnable"] + r["blocked"], 327)
        self.assertEqual(sum(1 for lc in suite.cases if lc.plan is None and all(e["event"] == "session_start:synthetic" for e in lc.case["events_timeline"])),
                         r["without_faults_or_events"])

    def test_a_fault_no_producer_has_is_its_own_reason(self) -> None:
        suite = load_suite(suite_dir())
        case = copy.deepcopy(suite.cases[0].case)
        case["events_timeline"].append({"at": "+00:00:01", "event": "needs_fault:MALFORMED_RESPONSE.apply"})
        r = report(replace(suite, cases=[replace(suite.cases[0], case=case)]))
        self.assertIn("event: needs_fault:MALFORMED_RESPONSE.apply", r["blocked_by"])

    def test_a_run_that_drives_the_ledger_target_can_play_the_faults_of_its_writes(self) -> None:
        suite = load_suite(suite_dir())
        without, with_ledger = report(suite), report(suite, governed=True)
        self.assertGreater(with_ledger["runnable"], without["runnable"])
        for effect in ("TIMEOUT_AFTER_COMMIT", "HTTP_5XX", "IDEMPOTENCY_COLLISION", "CONCURRENT_MODIFICATION", "HTTP_200_SEMANTIC_PENDING"):
            self.assertIn(f"fault: mock-ledger {effect}", without["blocked_by"])
            self.assertNotIn(f"fault: mock-ledger {effect}", with_ledger["blocked_by"])

    def test_reasons_name_their_cause(self) -> None:
        r = report(load_suite(suite_dir()))
        self.assertTrue(any(k.startswith("fault: ") for k in r["blocked_by"]))
        self.assertTrue(any(k.startswith("event: ") for k in r["blocked_by"]))


if __name__ == "__main__":
    unittest.main()
