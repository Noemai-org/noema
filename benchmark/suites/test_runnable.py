"""TST-02 (REQ-TST-005; A1485): the per-PR smoke runs only the cases the runner can drive, and fails when that set drifts. Written before the code and seen failing.
`python -m benchmark.suites runnable smoke --suite DIR --blocked FILE --out SELECTION` writes the runnable case ids of the suite (one per line) and compares the cases the runner cannot
drive, with their reasons, against the committed list `benchmark/suites/smoke_blocked.json` (the debt of A1485). A difference in either direction exits 1: a case that newly cannot be driven
is not silently dropped from the smoke, and a case that became drivable is not silently left out. SYNTHETIC. Generated layer only (INV-22)."""
import io
import json
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

from benchmark.runner.suite import load_suite
from benchmark.runner.support import reasons_for
from benchmark.runner.test_suite import suite_dir
from benchmark.suites.__main__ import main
from benchmark.suites.select import load_events, load_families, load_suites, select

ROOT = Path(__file__).resolve().parents[2]
COMMITTED = ROOT / "benchmark" / "suites" / "smoke_blocked.json"


def invoke(*argv: str) -> tuple[int, str, str]:
    out, err = io.StringIO(), io.StringIO()
    with redirect_stdout(out), redirect_stderr(err):
        code = main(list(argv))
    return code, out.getvalue(), err.getvalue()


def smoke_ids() -> list[str]:
    root = suite_dir()
    manifest = json.loads((root / "manifest.json").read_text())
    suites = load_suites(ROOT / "benchmark" / "suites" / "suites.json")
    return select(manifest, suites["smoke"], "smoke", load_families(root), load_events(root))


class Runnable(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.tmp = Path(self._tmp.name)

    def expected_blocked(self) -> dict[str, list[str]]:
        by_id = {lc.case["case_id"]: lc for lc in load_suite(suite_dir()).cases}
        blocked = {}
        for case_id in smoke_ids():
            reasons = sorted(reasons_for(by_id[case_id], webhooks=False, policy=False))
            if reasons:
                blocked[case_id] = reasons
        return blocked

    def test_the_committed_list_is_the_blocked_set_of_the_generated_smoke(self) -> None:
        self.assertEqual(self.expected_blocked(), json.loads(COMMITTED.read_text())["blocked"])

    def test_the_selection_is_exactly_the_smoke_cases_the_runner_can_drive(self) -> None:
        out = self.tmp / "selection.txt"
        code, stdout, _ = invoke("runnable", "smoke", "--suite", str(suite_dir()), "--blocked", str(COMMITTED), "--out", str(out))
        self.assertEqual(0, code)
        chosen = out.read_text().split()
        self.assertEqual(sorted(set(smoke_ids()) - set(self.expected_blocked())), sorted(chosen))
        self.assertTrue(0 < len(chosen) < len(smoke_ids()))
        self.assertIn(f"{len(chosen)} runnable", stdout)

    def test_a_case_that_newly_cannot_be_driven_fails_the_check(self) -> None:
        listed = json.loads(COMMITTED.read_text())
        dropped = sorted(listed["blocked"])[0]
        del listed["blocked"][dropped]  # the file no longer lists a blocked case: the set drifted
        short = self.tmp / "short.json"
        short.write_text(json.dumps(listed))
        code, _, err = invoke("runnable", "smoke", "--suite", str(suite_dir()), "--blocked", str(short), "--out", str(self.tmp / "s.txt"))
        self.assertEqual(1, code)
        self.assertIn(dropped, err)

    def test_a_listed_case_that_became_drivable_fails_the_check(self) -> None:
        listed = json.loads(COMMITTED.read_text())
        runnable = sorted(set(smoke_ids()) - set(listed["blocked"]))[0]
        listed["blocked"][runnable] = ["event: webhook"]  # the file names a case the runner can drive
        wrong = self.tmp / "wrong.json"
        wrong.write_text(json.dumps(listed))
        code, _, err = invoke("runnable", "smoke", "--suite", str(suite_dir()), "--blocked", str(wrong), "--out", str(self.tmp / "w.txt"))
        self.assertEqual(1, code)
        self.assertIn(runnable, err)

    def test_a_changed_reason_fails_the_check(self) -> None:
        listed = json.loads(COMMITTED.read_text())
        first = sorted(listed["blocked"])[0]
        listed["blocked"][first] = ["fault: something else"]
        changed = self.tmp / "changed.json"
        changed.write_text(json.dumps(listed))
        code, _, _ = invoke("runnable", "smoke", "--suite", str(suite_dir()), "--blocked", str(changed), "--out", str(self.tmp / "c.txt"))
        self.assertEqual(1, code)

    def test_a_missing_blocked_file_is_bad_input_and_writes_no_selection(self) -> None:
        out = self.tmp / "none.txt"
        code, _, _ = invoke("runnable", "smoke", "--suite", str(suite_dir()), "--blocked", str(self.tmp / "absent.json"), "--out", str(out))
        self.assertEqual(2, code)
        self.assertFalse(out.exists())


if __name__ == "__main__":
    unittest.main()
