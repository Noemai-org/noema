"""A2300 (BEN-29, INV-22, REQ-AGT-004; SR2 on noema#1930): what a custodian run can print, write or be handed.
Three ways the command could still carry a case's words or a held-out folder into this repository, each shown to fail before it is closed:
an injected runner (the third-party-agent entry) used with `--cases-dir`; `--out` placed inside this checkout; and an exception from the run whose text holds a case's words.
SYNTHETIC folder (AGENT-25): no real held-out or oracle material is read or written."""
import io
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

from benchmark.generator.generate import ROOT
from benchmark.runner.__main__ import main
from benchmark.runner.test_swap import raising, swapped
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
        with swapped("benchmark.runner.__main__.run_suite", raising(RuntimeError(f"boom {MARKER}"))), redirect_stdout(out), redirect_stderr(err):
            code = main(["--cases-dir", str(self.folder), *self.base()])
        self.assertNotEqual(code, 0)
        self.assertNotIn(MARKER, out.getvalue() + err.getvalue())
        self.assertIn("RuntimeError", out.getvalue())

    def test_a_loader_error_that_holds_a_value_is_never_printed_only_its_class_and_kind(self) -> None:
        """INV-22, A2328: a loader error's text can echo a case's value; the console gets the error class and a stable kind (refused or invalid), never the message."""
        from benchmark.runner.suite import SuiteError
        for message, kind in ((f"bad synthetic-secret-value-123 {MARKER}", "invalid"), (f"refused: {MARKER} is a link", "refused")):
            with self.subTest(kind):
                out, err = io.StringIO(), io.StringIO()
                with swapped("benchmark.runner.__main__.custodian.load", raising(SuiteError(message))), redirect_stdout(out), redirect_stderr(err):
                    code = main(["--cases-dir", str(self.folder), *self.base()])
                shown = out.getvalue() + err.getvalue()
                self.assertEqual(code, 2)
                self.assertNotIn(MARKER, shown)
                self.assertNotIn("synthetic-secret-value-123", shown)
                self.assertIn(f"SuiteError ({kind})", shown)

    def test_a_generated_suite_still_prints_its_loader_error_in_full(self) -> None:
        from benchmark.runner.suite import SuiteError
        out = io.StringIO()
        with swapped("benchmark.runner.__main__.load_suite", raising(SuiteError("visible suite detail"))), redirect_stdout(out):
            from benchmark.runner.test_suite import suite_dir
            code = main(["--suite", str(suite_dir()), *self.base()])
        self.assertEqual(code, 2)
        self.assertIn("visible suite detail", out.getvalue())

    def test_the_same_exception_is_shown_in_full_for_a_generated_suite(self) -> None:
        """The redaction is for the custodian's folder only: `--suite` still shows its errors, as before."""
        from benchmark.runner.test_suite import suite_dir
        with swapped("benchmark.runner.__main__.run_suite", raising(RuntimeError("visible detail"))):
            with self.assertRaises(RuntimeError):
                main(["--suite", str(suite_dir()), *self.base()])


if __name__ == "__main__":
    unittest.main()
