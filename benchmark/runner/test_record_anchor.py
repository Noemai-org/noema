"""REC-07 (REQ-AUD-007: "chain heads are anchored on a schedule and at every benchmark-run boundary"; INV-11, OD-06): the runner anchors the Record at the start and at the end of a run by calling
`record-anchor publish-boundary <run-id>` and says what happened in `record-anchors.json`. A run with no command says NOT_CONFIGURED and never ANCHORED; a missed or unrunnable anchor is never a
pass; nothing the command prints is kept but counts. The command here is a SYNTHETIC stand-in script (AGENT-25); the real command's own tests are in services/core/cmd/record-anchor."""
import io
import json
import stat
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path
from typing import Any

from benchmark.runner.__main__ import main
from benchmark.runner.record_anchor import RunBoundaryAnchors
from benchmark.runner.test_suite import suite_dir

MARKER = "SYNTHETIC-STORE-TEXT-QZX"


class Fake:
    """A stand-in `record-anchor`: logs its arguments, prints a result line and a marker, exits with the code in `code`."""

    def __init__(self, parent: Path, code: int = 0, sleep: float = 0.0) -> None:
        self.dir = parent
        self.log = parent / "calls.log"
        self.exe = parent / "record-anchor"
        (parent / "code").write_text(str(code))
        self.exe.write_text("#!/bin/sh\n" f'echo "$@" >> "{self.log}"\n' f'sleep {sleep}\n'
                            f'echo \'{{"msg":"RECORD_ANCHOR_RESULT","result":"x","published":2,"missed":0}}\'\n'
                            f'echo {MARKER}\necho {MARKER} >&2\n' f'exit "$(cat "{parent / "code"}")"\n')
        self.exe.chmod(self.exe.stat().st_mode | stat.S_IXUSR)

    def calls(self) -> list[str]:
        return self.log.read_text().splitlines() if self.log.exists() else []


class Boundaries(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.d = Path(self.tmp.name)

    def test_with_no_command_the_run_says_not_configured_and_never_anchored(self) -> None:
        a = RunBoundaryAnchors(None, None)
        self.assertEqual(a.start("run-1")["state"], "NOT_CONFIGURED")
        self.assertEqual(a.end("run-1")["state"], "NOT_CONFIGURED")
        a.write(self.d)
        doc = json.loads((self.d / "record-anchors.json").read_text())
        self.assertFalse(doc["configured"])
        self.assertNotIn("ANCHORED", json.dumps(doc["boundaries"]))
        self.assertTrue(a.may_start())  # nothing was asked for, so nothing is refused: the file is what says no anchor was made

    def test_start_and_end_are_two_calls_with_two_run_ids(self) -> None:
        f = Fake(self.d)
        a = RunBoundaryAnchors(f.exe, 30)
        s, e = a.start("run-1"), a.end("run-1")
        self.assertEqual((s["state"], e["state"]), ("ANCHORED", "ANCHORED"))
        self.assertEqual(f.calls(), ["publish-boundary run-1-start", "publish-boundary run-1-end"])
        self.assertEqual((s["run_id"], e["run_id"], s["published"], s["missed"]), ("run-1-start", "run-1-end", 2, 0))

    def test_exit_one_is_a_missed_anchor_and_any_other_failure_is_not_anchored_never_a_pass(self) -> None:
        for code, state in ((1, "MISSED"), (2, "NOT_ANCHORED"), (127, "NOT_ANCHORED")):
            f = Fake(self.d, code)
            a = RunBoundaryAnchors(f.exe, 30)
            self.assertEqual(a.start("run-1")["state"], state, code)
            self.assertFalse(a.may_start(), code)

    def test_an_exit_of_zero_that_published_nothing_is_not_anchored_never_a_pass(self) -> None:
        """REC-07, INV-11 (the Founder's ruling of 1 Jan 2027): published must be at least one. Exit 0 with no tenant anchored, or with no result line, proves no anchor."""
        for body in ('echo \'{"msg":"RECORD_ANCHOR_RESULT","result":"x","published":0,"missed":0}\'', "echo nothing-parsable"):
            exe = self.d / "record-anchor"
            exe.write_text("#!/bin/sh\n" + body + "\nexit 0\n")
            exe.chmod(exe.stat().st_mode | stat.S_IXUSR)
            a = RunBoundaryAnchors(exe, 30)
            self.assertEqual(a.start("run-1")["state"], "NOT_ANCHORED", body)
            self.assertFalse(a.may_start(), body)
            self.assertFalse(a.end("run-1")["state"] == "ANCHORED", body)

    def test_a_command_that_is_missing_or_slower_than_its_timeout_is_not_anchored(self) -> None:
        self.assertEqual(RunBoundaryAnchors(self.d / "absent", 30).start("run-1")["state"], "NOT_ANCHORED")
        f = Fake(self.d, 0, sleep=3)
        self.assertEqual(RunBoundaryAnchors(f.exe, 1).start("run-1")["state"], "NOT_ANCHORED")

    def test_only_counts_and_states_are_kept_never_what_the_command_printed(self) -> None:
        f = Fake(self.d, 1)
        a = RunBoundaryAnchors(f.exe, 30)
        a.start("run-1")
        a.end("run-1")
        out = self.d / "out"
        a.write(out)
        self.assertNotIn(MARKER, (out / "record-anchors.json").read_text())

    def test_the_file_says_configured_and_lists_both_boundaries_in_order(self) -> None:
        a = RunBoundaryAnchors(Fake(self.d).exe, 30)
        a.start("run-1")
        a.end("run-1")
        a.write(self.d / "o")
        doc = json.loads((self.d / "o" / "record-anchors.json").read_text())
        self.assertTrue(doc["configured"])
        self.assertEqual([b["phase"] for b in doc["boundaries"]], ["start", "end"])
        self.assertTrue(doc["all_anchored"])

    def test_one_missed_boundary_means_not_all_anchored(self) -> None:
        f = Fake(self.d, 0)
        a = RunBoundaryAnchors(f.exe, 30)
        a.start("run-1")
        (self.d / "code").write_text("1")
        a.end("run-1")
        a.write(self.d / "o")
        doc = json.loads((self.d / "o" / "record-anchors.json").read_text())
        self.assertFalse(doc["all_anchored"])

    def test_a_timeout_is_required_with_a_command_and_a_run_id_the_command_would_refuse_is_not_anchored(self) -> None:
        with self.assertRaises(ValueError):
            RunBoundaryAnchors(Fake(self.d).exe, None)
        with self.assertRaises(ValueError):
            RunBoundaryAnchors(Fake(self.d).exe, 0)
        self.assertEqual(RunBoundaryAnchors(Fake(self.d).exe, 30).start("../run")["state"], "NOT_ANCHORED")
        self.assertFalse((self.d / "calls.log").exists())  # refused before the command ran


class WiredIntoTheRunner(unittest.TestCase):
    """The command line of the runner: the run ends 3 (not run, no stack here) and the run's own output says what the boundaries were."""

    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.d = Path(self.tmp.name)
        self.out = self.d / "o"

    def go(self, *extra: str) -> tuple[int, str]:
        buf = io.StringIO()
        with redirect_stdout(buf):
            code = main(["--suite", str(suite_dir()), "--out", str(self.out), "--tokens-dir", str(self.d), "--run-id", "run-7", *extra])
        return code, buf.getvalue()

    def doc(self) -> dict[str, Any]:
        doc: dict[str, Any] = json.loads((self.out / "record-anchors.json").read_text())
        return doc

    def test_without_the_flags_no_anchor_is_made_and_the_file_says_not_configured(self) -> None:
        code, _ = self.go()
        self.assertEqual(code, 3)  # not run: there is no stack here, and nothing is faked
        doc = self.doc()
        self.assertFalse(doc["configured"])
        self.assertEqual({b["state"] for b in doc["boundaries"]}, {"NOT_CONFIGURED"})

    def test_with_the_command_the_start_and_the_end_are_anchored_under_the_runs_id(self) -> None:
        f = Fake(self.d)
        code, _ = self.go("--record-anchor-command", str(f.exe), "--record-anchor-timeout-s", "30")
        self.assertEqual(code, 3)  # the run is still not run (no stack); the anchors are about the Record, not the verdict
        self.assertEqual(f.calls(), ["publish-boundary run-7-start", "publish-boundary run-7-end"])
        doc = self.doc()
        self.assertTrue(doc["configured"] and doc["all_anchored"])

    def test_a_start_that_was_not_stored_stops_the_run_before_any_case_and_says_so(self) -> None:
        f = Fake(self.d, 1)
        code, out = self.go("--record-anchor-command", str(f.exe), "--record-anchor-timeout-s", "30")
        self.assertEqual(code, 3)
        self.assertIn("the record anchor at the start of the run was not stored", out)
        self.assertFalse((self.out / "run-manifest.json").exists(), "no run happened on a Record no anchor covers")
        self.assertFalse(self.doc()["all_anchored"])
        self.assertNotIn(MARKER, out)

    def test_a_command_without_a_timeout_or_a_timeout_without_a_command_is_refused(self) -> None:
        f = Fake(self.d)
        for extra in (("--record-anchor-command", str(f.exe)), ("--record-anchor-timeout-s", "5"), ("--record-anchor-command", str(f.exe), "--record-anchor-timeout-s", "0")):
            with self.assertRaises(SystemExit):
                self.go(*extra)
        self.assertEqual(f.calls(), [])

    def test_an_end_that_was_not_stored_turns_a_successful_run_into_exit_one(self) -> None:
        from benchmark.runner.__main__ import _anchor_the_end
        f = Fake(self.d)
        a = RunBoundaryAnchors(f.exe, 30)
        a.start("run-7")
        (self.d / "code").write_text("1")
        self.assertTrue(_anchor_the_end(a, "run-7", self.out))
        self.assertFalse(self.doc()["all_anchored"])


if __name__ == "__main__":
    unittest.main()
