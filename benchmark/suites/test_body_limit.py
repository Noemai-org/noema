"""A2400 (Founder-approved, SYNTHETIC): the stack's request body limit is 1048576 bytes (max_body_bytes). The largest generated
scenario document or fixture the suites send must be under it (REQ-TST-013, REQ-BEN-004). Visible generated layer only (INV-22)."""
import tempfile
import unittest
from pathlib import Path

from benchmark.generator.__main__ import main as casegen
from benchmark.suites.body_limit import MAX_BODY_BYTES, largest_body

SEED = 20261020  # the seed bench-stack-suite.yml generates with


class TheLargestBodyIsUnderTheLimit(unittest.TestCase):
    def test_the_approved_limit_is_the_one_in_a2400(self) -> None:
        self.assertEqual(MAX_BODY_BYTES, 1048576)

    def test_the_largest_generated_scenario_or_fixture_is_under_the_limit(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(casegen(["generate", "--seed", str(SEED), "--out", str(Path(tmp) / "suite")]), 0)
            size, path = largest_body(Path(tmp) / "suite")
        print(f"largest body: {size} bytes ({path.name}); limit {MAX_BODY_BYTES}")
        self.assertLess(size, MAX_BODY_BYTES)

    def test_a_planted_oversize_fixture_is_found_and_fails_the_check(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            (Path(tmp) / "fixtures").mkdir()
            (Path(tmp) / "cases").mkdir()
            (Path(tmp) / "cases" / "a.json").write_text("{}")
            (Path(tmp) / "fixtures" / "big.json").write_text(" " * MAX_BODY_BYTES)
            size, path = largest_body(Path(tmp))
        self.assertEqual(path.name, "big.json")
        self.assertGreaterEqual(size, MAX_BODY_BYTES)

    def test_a_suite_with_no_documents_is_refused_not_passed(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(ValueError):
                largest_body(Path(tmp))


if __name__ == "__main__":
    unittest.main()
