"""BEN-29 (A2300, INV-22; SR2 non-blocking conditions on noema#1930, Founder order of 28 Dec 2026): nothing a custodian run prints may come from a traceback or a message raised before the run's own `try`, and no public parameter
or command-line path can switch the held-out path guard off. Synthetic folders only. SYNTHETIC."""
import inspect
import io
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

from benchmark.runner import custodian, suite
from benchmark.runner.__main__ import main
from benchmark.runner.test_swap import raising, swapped
from benchmark.runner.test_cases_dir import MARKER, custodian_folder


class NothingBeforeTheTryPrintsATraceback(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.d = Path(self.tmp.name)
        self.folder = custodian_folder(self.d)
        self.args = ["--out", str(self.d / "o"), "--tokens-dir", str(self.d)]

    def test_a_failure_in_the_set_up_that_holds_a_value_prints_its_class_only(self) -> None:
        for point in ("AccessCounter", "JsonClient", "OracleClient"):
            with self.subTest(point):
                out, err = io.StringIO(), io.StringIO()
                with swapped(f"benchmark.runner.__main__.{point}", raising(RuntimeError(f"set-up failed {MARKER}"))), redirect_stdout(out), redirect_stderr(err):
                    code = main(["--cases-dir", str(self.folder), *self.args])
                shown = out.getvalue() + err.getvalue()
                self.assertEqual(code, 2)
                self.assertNotIn(MARKER, shown)
                self.assertNotIn("Traceback", shown)
                self.assertIn("RuntimeError", shown)

    def test_a_generated_suite_still_raises_from_the_set_up(self) -> None:  # the redaction is for the custodian's folder only
        from benchmark.runner.test_suite import suite_dir
        with swapped("benchmark.runner.__main__.AccessCounter", raising(RuntimeError("visible detail"))):
            with self.assertRaises(RuntimeError):
                main(["--suite", str(suite_dir()), *self.args])


class TheGuardCannotBeSwitchedOff(unittest.TestCase):
    def test_load_suite_has_no_guard_parameter(self) -> None:
        self.assertNotIn("guard", inspect.signature(suite.load_suite).parameters)

    def test_the_command_line_has_no_flag_for_it(self) -> None:
        err = io.StringIO()
        with redirect_stderr(err), self.assertRaises(SystemExit):
            main(["--cases-dir", "x", "--no-guard", "--out", "o"])

    def test_the_guarded_loader_refuses_a_path_that_names_the_held_out_set(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            held = Path(tmp) / "benchmark-heldout"
            held.mkdir()
            with self.assertRaises(suite.SuiteError):
                suite.load_suite(held)

    def test_the_custodian_reaches_the_unguarded_read_only_through_an_underscore_name(self) -> None:
        self.assertTrue(hasattr(suite, "_load_unguarded"))
        public = [n for n, f in vars(suite).items() if not n.startswith("_") and inspect.isfunction(f) and "guard" in inspect.signature(f).parameters]
        self.assertEqual(public, [])
        self.assertIn("_load_unguarded", inspect.getsource(custodian))


if __name__ == "__main__":
    unittest.main()
