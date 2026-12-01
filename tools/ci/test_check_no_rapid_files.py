"""The rapid-file check (A798; AGENTS.md section 15). Usage: python3 -I tools/ci/test_check_no_rapid_files.py"""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import check_no_rapid_files as check  # noqa: E402


class NoRapidFiles(unittest.TestCase):
    def test_a_new_counterexample_file_is_refused_wherever_it_sits(self) -> None:
        for path in ("services/core/trust/testdata/rapid/TestX/TestX-20261129000000-1.fail", "testdata/rapid/TestY/a.fail", "services/model/testdata/rapid/b", "services/rapid/x/testdata/rapid/T/a.fail", "testdata/x/testdata/rapid/T/a.fail"):
            self.assertEqual(len(check.violations([path])), 1, path)

    def test_the_three_kept_files_and_ordinary_testdata_pass(self) -> None:
        self.assertEqual(check.violations(sorted(check.BASELINE)), [])
        self.assertEqual(check.violations(["services/core/trust/testdata/golden.json", "services/core/testdata/rapidity/x.fail", "docs/testdata-rapid/x", "services/core/testdata/other/rapid/x.fail"]), [])

    def test_this_repository_is_clean(self) -> None:
        self.assertEqual(check.main(["check", str(Path(__file__).resolve().parents[2])]), 0)

    def test_the_baseline_names_only_files_that_exist(self) -> None:  # the list does not keep a dead entry
        root = Path(__file__).resolve().parents[2]
        for path in check.BASELINE:
            self.assertTrue((root / path).is_file(), path)


if __name__ == "__main__":
    unittest.main()
