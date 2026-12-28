"""A2300 (BEN-29, INV-22, REQ-AGT-004; SR2 on noema#1930): what a custodian run can print, write or be handed.
Three ways the command could still carry a case's words or a held-out folder into this repository, each shown to fail before it is closed:
an injected runner (the third-party-agent entry) used with `--cases-dir`; `--out` placed inside this checkout; and an exception from the run whose text holds a case's words.
SYNTHETIC folder (AGENT-25): no real held-out or oracle material is read or written."""
import io
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from unittest import mock

from benchmark.generator.generate import ROOT
from benchmark.runner.__main__ import main
from benchmark.runner.test_cases_dir import MARKER, custodian_folder, run


class CustodianConsole(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.d = Path(self.tmp.name)
        self.out = self.d / "o"
        self.folder = custodian_folder(self.d)

    def base(self) -> list[str]:
        return ["--out", str(self.out), "--tokens-dir", str(self.d)]

    def test_an_injected_runner_is_refused_with_cases_dir_and_never_called(self) -> None:
        """INV-22: a runner handed in by another entry point (BEN-39) would write its own report of the custodian's cases."""
        calls: list[object] = []
        out = io.StringIO()
        with redirect_stdout(out):
            code = main(["--cases-dir", str(self.folder), *self.base()], runner=lambda *a, **k: calls.append(a))
        self.assertEqual(code, 2, out.getvalue())
        self.assertEqual(calls, [])
        self.assertIn("runner", out.getvalue())

    def test_an_output_folder_inside_this_checkout_is_refused_with_cases_dir(self) -> None:
        """A run's results are written to --out; inside the checkout they could be committed."""
        inside = ROOT / "zz-custodian-out-probe"
        self.addCleanup(lambda: __import__("shutil").rmtree(inside, True))
        code, out = run("--cases-dir", str(self.folder), "--out", str(inside), "--tokens-dir", str(self.d))
        self.assertEqual(code, 2, out)
        self.assertFalse(inside.exists())
        self.assertIn("outside", out)

    def test_an_output_folder_outside_the_checkout_is_still_accepted(self) -> None:
        code, out = run("--cases-dir", str(self.folder), *self.base())
        self.assertEqual(code, 3, out)

    def test_an_exception_whose_text_holds_a_case_is_never_printed(self) -> None:
        """A case's words in an exception message must not reach the console or the error stream; the class name is all that is shown."""
        out, err = io.StringIO(), io.StringIO()
        with mock.patch("benchmark.runner.__main__.run_suite", side_effect=RuntimeError(f"boom {MARKER}")), redirect_stdout(out), redirect_stderr(err):
            code = main(["--cases-dir", str(self.folder), *self.base()])
        self.assertNotEqual(code, 0)
        self.assertNotIn(MARKER, out.getvalue() + err.getvalue())
        self.assertIn("RuntimeError", out.getvalue())

    def test_a_suite_error_that_quotes_nothing_but_holds_a_case_is_never_printed(self) -> None:
        out = io.StringIO()
        from benchmark.runner.suite import SuiteError
        with mock.patch("benchmark.runner.__main__.custodian.load", side_effect=SuiteError(f"bad {MARKER}")), redirect_stdout(out):
            code = main(["--cases-dir", str(self.folder), *self.base()])
        self.assertEqual(code, 2)
        self.assertNotIn(MARKER, out.getvalue())

    def test_the_same_exception_is_shown_in_full_for_a_generated_suite(self) -> None:
        """The redaction is for the custodian's folder only: `--suite` still shows its errors, as before."""
        from benchmark.runner.test_suite import suite_dir
        with mock.patch("benchmark.runner.__main__.run_suite", side_effect=RuntimeError("visible detail")):
            with self.assertRaises(RuntimeError):
                main(["--suite", str(suite_dir()), *self.base()])


if __name__ == "__main__":
    unittest.main()
