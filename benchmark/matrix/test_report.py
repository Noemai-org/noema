"""BEN-35 (REQ-TST-012): the report keeps both gaps explicit and never reports a pass."""
import unittest

from benchmark.matrix import matrix, report, stories


class Report(unittest.TestCase):
    def test_both_maps_and_their_gaps_are_in_the_report_and_no_pass_is_claimed(self) -> None:
        out = report.build(matrix.load(), stories.load())
        self.assertEqual(out["rows"]["named"] + len(out["rows"]["uncovered"]), out["rows"]["total"])
        self.assertEqual(out["stories"]["named"] + len(out["stories"]["uncovered"]), 44)
        self.assertEqual(out["run_ids"], [])
        self.assertIn("not passed", out["meaning"])


if __name__ == "__main__":
    unittest.main()
