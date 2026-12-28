"""TST-02 (REQ-TST-005; A1485): the per-PR smoke runs only the cases the runner can drive, and fails when that set drifts. Written before the code and seen failing.
`python -m benchmark.suites runnable smoke --suite DIR --blocked FILE --out SELECTION` writes the runnable case ids of the suite (one per line) and compares the cases the runner cannot
drive, with their reasons, against the committed list `benchmark/suites/smoke_blocked.json` (the debt of A1485). A difference in either direction exits 1: a case that newly cannot be driven
is not silently dropped from the smoke, and a case that became drivable is not silently left out. SYNTHETIC. Generated layer only (INV-22)."""
import io
import json
import subprocess
import tempfile
import unittest
from collections.abc import Callable
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from typing import Any

from benchmark.runner.suite import load_suite
from benchmark.runner.support import reasons_for
from benchmark.runner.test_suite import suite_dir
from benchmark.suites.__main__ import main
from benchmark.suites.select import load_events, load_families, load_suites, select

ROOT = Path(__file__).resolve().parents[2]
COMMITTED = ROOT / "benchmark" / "suites" / "smoke_blocked.json"
UNRECORDED = ROOT / "benchmark" / "suites" / "smoke_unrecorded.json"
RECORDED = ROOT / "benchmark" / "replay" / "g1_inputs.json"
ON_RECORDINGS = ("--recorded", str(RECORDED), "--unrecorded", str(UNRECORDED))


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


class OnRecordings(unittest.TestCase):
    """The stack's model service answers from recordings (deploy/compose/bench-model.yml). A case with none cannot complete, and five in a row stop the model side for the cases after them, the recorded ones too."""

    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.out = Path(self._tmp.name) / "selection.txt"

    def select(self, *extra: str) -> tuple[int, str, str]:
        return invoke("runnable", "smoke", "--suite", str(suite_dir()), "--blocked", str(COMMITTED), "--out", str(self.out), *extra)

    def changed(self, source: "Path | str", change: Callable[[Any], None]) -> str:
        data = json.loads(Path(source).read_text(encoding="utf-8"))
        change(data)
        path = Path(self._tmp.name) / f"changed{len(list(Path(self._tmp.name).glob('changed*.json')))}.json"
        path.write_text(json.dumps(data), encoding="utf-8")
        return str(path)

    def digest(self, case_id: str) -> str:
        """The digest of the case as generated now, which a recording must have been made from."""
        manifest = json.loads((suite_dir() / "manifest.json").read_text(encoding="utf-8"))
        return str(next(e["sha256"] for e in manifest["cases"] if e["case_id"] == case_id))

    def recorded_now(self, case_id: str) -> str:
        """The recordings' inputs, as if the case had been recorded at the version generated now (a test file; a recording is a paid call and the Founders' decision)."""
        return self.changed(RECORDED, lambda d: d["cases"].__setitem__(slice(None), [{**d["cases"][0], "case_id": case_id, "case_sha256": self.digest(case_id)}]))

    def test_no_case_is_selected_while_no_recording_is_of_the_version_generated_now_and_every_case_is_named(self) -> None:
        """A2309: the generated cases moved every write to the ledger target, so the five G1 recordings are of other versions of their cases: nothing is selected, and the run says so."""
        code, _, err = self.select(*ON_RECORDINGS)
        self.assertEqual((1, False, True), (code, self.out.exists(), "no case is selected" in err))
        listed = json.loads(UNRECORDED.read_text(encoding="utf-8"))["unrecorded"]
        blocked = json.loads(COMMITTED.read_text(encoding="utf-8"))["blocked"]
        self.assertEqual(sorted(smoke_ids()), sorted([*listed, *blocked]), "every smoke case is on one list with its reason")

    def test_a_case_with_a_recording_of_its_version_is_the_one_selected(self) -> None:
        case_id = "BEN-CLEAN-0001"
        listed = self.changed(UNRECORDED, lambda d: d["unrecorded"].remove(case_id))
        code, stdout, _ = self.select("--recorded", self.recorded_now(case_id), "--unrecorded", listed)
        self.assertEqual((0, [case_id]), (code, self.out.read_text().split()))
        self.assertIn(f"1 of {len(smoke_ids())} smoke cases run", stdout)

    def test_a_case_that_is_missing_from_the_list_or_has_a_recording_fails_the_check(self) -> None:
        short = self.changed(UNRECORDED, lambda d: d["unrecorded"].pop(0))
        code, _, err = self.select("--recorded", str(RECORDED), "--unrecorded", short)
        self.assertEqual((1, True, False), (code, "has no recording and is not listed" in err, self.out.exists()))
        code, _, err = self.select("--recorded", self.recorded_now("BEN-CLEAN-0001"), "--unrecorded", str(UNRECORDED))
        self.assertEqual((1, True), (code, "listed as unrecorded but" in err))

    def test_a_recording_of_another_version_of_the_case_is_not_one_of_this_case(self) -> None:
        def reword(data: Any) -> None:
            data["cases"][0]["case_sha256"] = "sha256:" + "0" * 64
        listed = self.changed(UNRECORDED, lambda d: d["unrecorded"].remove("BEN-CLEAN-0001"))  # the list that holds for a recording of this version
        code, _, err = self.select("--recorded", self.changed(self.recorded_now("BEN-CLEAN-0001"), reword), "--unrecorded", listed)
        self.assertEqual((1, True), (code, "BEN-CLEAN-0001" in err))

    def test_an_empty_selection_fails(self) -> None:
        def none(data: Any) -> None:
            data["cases"] = []
        code, _, err = self.select("--recorded", self.changed(RECORDED, none), "--unrecorded", str(UNRECORDED))
        self.assertEqual((1, True, False), (code, "no case is selected" in err, self.out.exists()))

    def test_one_list_without_the_other_is_bad_input(self) -> None:
        self.assertEqual(2, self.select("--recorded", str(RECORDED))[0])

    def test_the_job_selects_on_recordings_and_prints_what_it_leaves_out(self) -> None:
        job = (ROOT / ".github" / "workflows" / "bench-smoke-pr.yml").read_text(encoding="utf-8")
        self.assertIn("--recorded benchmark/replay/g1_inputs.json --unrecorded benchmark/suites/smoke_unrecorded.json", job)
        self.assertIn("grep -E '^(not run here|[0-9]+ of)' benchmark/out/joblog/select.log", job)

    def test_the_job_fails_on_the_worse_of_the_runners_and_the_scorers_exit_codes(self) -> None:
        """REQ-TST-005: an incomplete run (the runner's 1) does not pass because the scorer found the results that exist in order. The job's own lines run here, with a stand-in for Compose."""
        job = (ROOT / ".github" / "workflows" / "bench-smoke-pr.yml").read_text(encoding="utf-8")
        start = job.index('          if [ "$code" -le 1 ]; then\n')
        end = '\n          fi\n'
        step = job[start:job.index(end, start) + len(end)]
        self.assertIn("python -m benchmark.scoring", step)
        stub = Path(self._tmp.name) / "compose"
        stub.write_text('case "$*" in *benchmark.scoring*) exit "$SCORER";; esac\n', encoding="utf-8")
        for runner, scorer, want in ((0, 0, 0), (1, 0, 1), (0, 1, 1), (1, 2, 2), (3, 0, 3), (2, 0, 2)):
            with self.subTest(runner=runner, scorer=scorer):
                script = f'set +e; mkdir -p benchmark/out/joblog; compose="sh {stub}"; code={runner}\n{step}exit "$code"\n'
                self.assertEqual(want, subprocess.run(["bash", "-c", script], cwd=self._tmp.name, env={"PATH": "/usr/bin:/bin", "SCORER": str(scorer)}, timeout=30, check=False).returncode)


if __name__ == "__main__":
    unittest.main()
