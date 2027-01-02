"""G3 drill records (OPS-03, REQ-OPS-002, REQ-TST-007): the DRILL_RESULT lines of the drill tests become one record with timings. Usage: python3 -I tools/ci/test_drill_records.py
Synthetic log lines only (AGENT-25)."""
import json
import re
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import drill_records as dr  # noqa: E402


def line(name: str, extra: str = "x_ms=5") -> str:
    return f"    drills_test.go:1: DRILL_RESULT drill={name} {extra} (a note in brackets with k=v) clock=wall dataset=SYNTHETIC-sandbox"


ALL = "\n".join(line(n) for n in dr.EXPECTED)
ROOT = Path(__file__).resolve().parents[2]
E2E = ROOT / "services/core/adapters/outcome_e2e"
META = ["--commit", "0123456789abcdef", "--run-id", "42", "--generated-at", "2026-12-26T00:00:00Z"]


def good_log() -> str:
    """A whole `go test -v` output of a clean run: every required test passes, every drill logs, the package says ok."""
    tests = "\n".join(f"=== RUN   {t}Case\n--- PASS: {t}Case (0.10s)" for t in dr.REQUIRED_TESTS)
    return tests + "\n" + ALL + "\nPASS\nok  \tgithub.com/Noemai-org/noema/services/core/adapters/outcome_e2e\t12.345s\n"


def real_log_lines() -> str:
    """The DRILL_RESULT lines as the drill tests really write them: the format strings are read from the Go sources and every verb is filled with a number (SR2 finding 1: the tool rejected the real soak line)."""
    out = []
    for src in sorted(E2E.glob("*_test.go")):
        for m in re.finditer(r'Logf\("(DRILL_RESULT [^"]*)"', src.read_text(encoding="utf-8")):
            out.append(re.sub(r"%[-+# 0-9.]*[a-zA-Z]", "7", m.group(1)))
    return "\n".join(out)


class DrillRecords(unittest.TestCase):
    def test_every_expected_drill_gives_one_record_with_its_numbers(self) -> None:
        rec = dr.build(ALL)
        self.assertEqual(rec["missing"], [])
        self.assertEqual(sorted(d["drill"] for d in rec["drills"]), sorted(dr.EXPECTED))
        self.assertEqual(rec["drills"][0]["fields"]["x_ms"], 5)
        self.assertEqual(rec["data_label"], "SYNTHETIC")

    def test_a_missing_drill_is_named_and_is_never_read_as_done(self) -> None:
        rec = dr.build("\n".join(line(n) for n in dr.EXPECTED if n != "restore"))
        self.assertEqual(rec["missing"], ["restore"])
        self.assertEqual(dr.main(["--log", self._file(rec_text="\n".join(line(n) for n in dr.EXPECTED if n != "restore")), "--out", self._out(), *META]), 3)

    def test_an_empty_log_is_not_run_never_clean(self) -> None:
        self.assertEqual(dr.main(["--log", self._file(""), "--out", self._out(), *META]), 3)

    def test_a_drill_not_labelled_synthetic_or_not_on_the_wall_clock_is_refused(self) -> None:
        with self.assertRaises(dr.DrillError):
            dr.build(ALL.replace("dataset=SYNTHETIC-sandbox", "dataset=prod", 1))
        with self.assertRaises(dr.DrillError):
            dr.build(ALL.replace("clock=wall", "clock=sim", 1))
        with self.assertRaises(dr.DrillError):
            dr.build(ALL.replace("dataset=SYNTHETIC-sandbox", "wall_dataset=prod-copy", 1))

    def test_a_negative_timing_is_refused_never_recorded(self) -> None:  # OPS-03, A2323: a time below zero is a broken measurement, not a drill result
        import re as _re
        negative = _re.sub(r"(\w+_ms)=(\d+)", r"\1=-\2", ALL, count=1)
        self.assertNotEqual(negative, ALL, "the fixture has a _ms field to turn negative")
        with self.assertRaises(dr.DrillError):
            dr.build(negative)

    def test_a_failed_test_in_the_log_fails_the_record(self) -> None:
        self.assertEqual(dr.main(["--log", self._file(ALL + "\n--- FAIL: TestAShortSoak (1.00s)"), "--out", self._out(), *META]), 1)

    def test_a_good_log_writes_the_record_and_exits_zero(self) -> None:
        out = self._out()
        self.assertEqual(dr.main(["--log", self._file(good_log()), "--out", out, *META]), 0)
        self.assertEqual(json.loads(Path(out).read_text())["missing"], [])

    def test_a_missing_file_is_bad_input(self) -> None:
        self.assertEqual(dr.main(["--log", "/nonexistent/x.txt", "--out", self._out(), *META]), 2)

    def test_the_real_drill_lines_are_accepted(self) -> None:  # SR2 finding 1
        rec = dr.build(real_log_lines())
        self.assertEqual(rec["missing"], [], "a drill test whose DRILL_RESULT line the tool does not read")
        self.assertEqual(sorted(d["drill"] for d in rec["drills"]), sorted(dr.EXPECTED))

    def test_the_required_test_names_exist_in_the_sources(self) -> None:  # the pattern cannot rot into matching nothing
        names = [m for src in E2E.glob("*_test.go") for m in re.findall(r"^func (Test\w+)\(", src.read_text(encoding="utf-8"), re.M)]
        for prefix in dr.REQUIRED_TESTS:
            self.assertTrue(any(n.startswith(prefix) for n in names), prefix)

    def test_a_clean_whole_run_is_a_pass_record_with_its_provenance(self) -> None:  # SR2 findings 5 and 6
        out = self._out()
        self.assertEqual(dr.main(["--log", self._file(good_log()), "--out", out, *META]), 0)
        rec = json.loads(Path(out).read_text())
        self.assertEqual((rec["verdict"], rec["failed"], rec["commit"], rec["run_id"], rec["generated_at"]), ("PASS", [], "0123456789abcdef", "42", "2026-12-26T00:00:00Z"))
        for gap in ("one-command start and reset from a clean clone", "forward-only migrations on a populated database", "Temporal worker restart", "three full-suite runs", "incident playbook"):
            self.assertIn(gap, rec["not_covered"])
        self.assertIn("simulated", rec["soak_note"])

    def test_a_failed_test_leaves_a_fail_record_not_a_complete_one(self) -> None:  # SR2 finding 2
        out = self._out()
        log = good_log().replace("--- PASS: TestARestoredBackupCase (0.10s)", "--- FAIL: TestARestoredBackupCase (0.10s)")
        self.assertEqual(dr.main(["--log", self._file(log), "--out", out, *META]), 1)
        rec = json.loads(Path(out).read_text())
        self.assertEqual(rec["verdict"], "FAIL")
        self.assertEqual(rec["failed"], ["TestARestoredBackupCase"])

    def test_a_crash_or_timeout_that_lost_the_tests_is_never_all_present(self) -> None:  # SR2 finding 3
        out = self._out()
        crashed = ALL + "\npanic: test timed out after 1s\nFAIL\tgithub.com/Noemai-org/noema/services/core/adapters/outcome_e2e\t1.003s\n"
        self.assertEqual(dr.main(["--log", self._file(crashed), "--out", out, *META]), 1)
        self.assertEqual(json.loads(Path(out).read_text())["verdict"], "FAIL")

    def test_drill_lines_without_the_passing_tests_or_the_final_ok_are_not_run(self) -> None:
        for name, log in (("no PASS line for any test", ALL + "\nok  \tpkg\t1.0s\n"),
                          ("no final ok line", good_log().split("PASS\nok")[0]),
                          ("one required test has no PASS", good_log().replace("--- PASS: TestCrashMatrixCase (0.10s)", ""))):
            out = self._out()
            self.assertEqual(dr.main(["--log", self._file(log), "--out", out, *META]), 3, name)
            self.assertEqual(json.loads(Path(out).read_text())["verdict"], "NOT_RUN", name)

    def test_a_skipped_test_is_not_run(self) -> None:
        log = good_log().replace("--- PASS: TestPointInTimeCase (0.10s)", "--- SKIP: TestPointInTimeCase (0.00s)")
        self.assertEqual(dr.main(["--log", self._file(log), "--out", self._out(), *META]), 3)

    def test_a_skipped_extra_test_of_a_required_prefix_is_not_run_though_every_required_test_passed(self) -> None:  # SR2 non-blocking condition 2 (the surviving mutant)
        out = self._out()
        log = good_log().replace("PASS\nok", "=== RUN   TestCrashMatrixExtra\n--- SKIP: TestCrashMatrixExtra (0.00s)\nPASS\nok")
        self.assertEqual(dr.main(["--log", self._file(log), "--out", out, *META]), 3)
        rec = json.loads(Path(out).read_text())
        self.assertEqual((rec["verdict"], rec["skipped"], rec["missing_tests"]), ("NOT_RUN", ["TestCrashMatrixExtra"], []))

    def test_dropping_skipped_from_the_not_run_rule_turns_that_check_red(self) -> None:  # the planted fault of the mutant
        real = dr._RESULT
        try:
            dr._RESULT = re.compile(real.pattern.replace("SKIP|", "").replace("|SKIP", ""), real.flags)
            log = good_log().replace("PASS\nok", "=== RUN   TestCrashMatrixExtra\n--- SKIP: TestCrashMatrixExtra (0.00s)\nPASS\nok")
            self.assertEqual(dr.build(log)["verdict"], "PASS", "with SKIP unread the tool wrongly says PASS: the previous test would be red")
        finally:
            dr._RESULT = real

    def test_the_run_pattern_is_the_required_tests_and_is_what_the_workflow_runs(self) -> None:
        self.assertEqual(dr.run_pattern(), "|".join(dr.REQUIRED_TESTS))
        flow = (ROOT / ".github/workflows/g3-drills.yml").read_text(encoding="utf-8")
        self.assertIn("drill_records.py --print-run-pattern", flow)

    def test_the_record_needs_its_provenance(self) -> None:
        with self.assertRaises(SystemExit):
            dr.main(["--log", self._file(ALL), "--out", self._out()])

    def _file(self, rec_text: str) -> str:
        p = Path(self._tmp.name) / f"log{len(list(Path(self._tmp.name).iterdir()))}.txt"
        p.write_text(rec_text)
        return str(p)

    def _out(self) -> str:
        return str(Path(self._tmp.name) / "out.json")

    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)


if __name__ == "__main__":
    unittest.main()
