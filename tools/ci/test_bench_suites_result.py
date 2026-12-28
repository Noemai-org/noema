"""BEN-29 (A2323): the Result step of the bench-suites dispatch is tools/ci/bench_suites_result.py. It passes only when the suite RAN: the command's exit code is zero AND the suite's own record
(or, for `all`, all-run.json) says every suite PASSED. A zero exit with no record, a NOT_RUN suite or a missing file fails. Each case below plants the fault and runs the real script.
Usage: python3 -I tools/ci/test_bench_suites_result.py"""
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "tools/ci/bench_suites_result.py"
sys.path.insert(0, str(ROOT))


def result(out: Path, suite: str, code: int, run_id: str = "r1") -> subprocess.CompletedProcess[str]:
    return subprocess.run([sys.executable, "-I", str(SCRIPT), "--out", str(out), "--suite", suite, "--code", str(code), "--run-id", run_id], cwd=ROOT, capture_output=True, text=True, check=False)


def twice_result(out: Path, suite: str, code: int, run_id: str = "r1") -> subprocess.CompletedProcess[str]:
    return subprocess.run([sys.executable, "-I", str(SCRIPT), "--out", str(out), "--suite", suite, "--code", str(code), "--run-id", run_id, "--twice"], cwd=ROOT, capture_output=True, text=True, check=False)


def all_record(out: Path, statuses: list[str]) -> None:
    out.mkdir(parents=True, exist_ok=True)
    (out / "all-run.json").write_text(json.dumps({"run_id": "r1", "suites": [{"suite": f"s{i}", "run_id": f"s{i}-r1", "status": st} for i, st in enumerate(statuses)]}), encoding="utf-8")


class AllRecord(unittest.TestCase):
    def test_every_suite_passed_and_exit_zero_passes(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            all_record(Path(d), ["PASSED", "PASSED"])
            self.assertEqual(result(Path(d), "all", 0).returncode, 0)

    def test_exit_zero_with_a_not_run_suite_fails(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            all_record(Path(d), ["PASSED", "NOT_RUN"])
            got = result(Path(d), "all", 0)
        self.assertEqual(got.returncode, 1)
        self.assertIn("NOT_RUN", got.stdout + got.stderr)

    def test_exit_zero_with_no_record_fails(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(result(Path(d), "all", 0).returncode, 1)

    def test_exit_zero_with_an_empty_suite_list_fails(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            all_record(Path(d), [])
            self.assertEqual(result(Path(d), "all", 0).returncode, 1)

    def test_a_nonzero_exit_fails_even_if_the_record_says_passed(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            all_record(Path(d), ["PASSED"])
            self.assertEqual(result(Path(d), "all", 3).returncode, 1)

    def test_a_record_written_by_the_real_all_runner_with_nothing_run_fails(self) -> None:  # the planted fault against the real module: the runner ran nothing
        from benchmark.suites import all_suites
        with tempfile.TemporaryDirectory() as d:
            all_suites.run(Path(d), "r1", lambda cmd: 0)
            self.assertEqual(result(Path(d), "all", 0).returncode, 1)


class OneSuite(unittest.TestCase):
    def record(self, out: Path, suite: str, **fields: object) -> None:
        d = out / suite.replace(":", "_")
        d.mkdir(parents=True)
        (d / "suite-run.json").write_text(json.dumps({"suite": suite, "run_id": "r1", "status": "COMPLETE", "selected": 3, **fields}), encoding="utf-8")

    def test_a_complete_record_of_this_run_passes(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            self.record(Path(d), "us")
            self.assertEqual(result(Path(d), "us", 0).returncode, 0)

    def test_not_run_stale_empty_or_missing_records_fail(self) -> None:
        for fields in ({"status": "NOT_RUN"}, {"run_id": "other"}, {"selected": 0}, {"status": "INCOMPLETE_OR_GATE_NOT_ZERO"}):
            with tempfile.TemporaryDirectory() as d:
                self.record(Path(d), "us", **fields)
                self.assertEqual(result(Path(d), "us", 0).returncode, 1, fields)
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(result(Path(d), "us", 0).returncode, 1)

    def test_a_mode_suite_is_read_from_its_own_directory(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            self.record(Path(d), "evil-decide_confident_wrong:intent")
            self.assertEqual(result(Path(d), "evil-decide_confident_wrong:intent", 0).returncode, 0)


class TwiceRecord(unittest.TestCase):
    """SR2 on noema#1918, new finding 1: with --twice the Result step reads the pair's own record, benchmark/out/replay-twice/replay-twice.json, never <suite>/suite-run.json."""

    def pair(self, out: Path, **fields: object) -> None:
        d = out / "replay-twice"
        d.mkdir(parents=True)
        (d / "replay-twice.json").write_text(json.dumps({"suite": "us", "is_evidence": True, "exit_code": 0, "selected": 12, "run_ids": ["r1-a", "r1-b"], **fields}), encoding="utf-8")

    def test_a_good_pair_passes_without_any_suite_run_record(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            self.pair(Path(d))
            r = twice_result(Path(d), "us", 0)
            self.assertEqual(r.returncode, 0, r.stdout)

    def test_a_pair_that_is_not_evidence_fails_even_with_exit_zero(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            self.pair(Path(d), is_evidence=False)
            self.assertEqual(twice_result(Path(d), "us", 0).returncode, 1)

    def test_another_pairs_run_ids_an_empty_selection_or_no_record_fail(self) -> None:
        for fields in ({"run_ids": ["other-a", "other-b"]}, {"selected": 0}, {"selected": None}, {"run_ids": ["r1-a"]}):
            with tempfile.TemporaryDirectory() as d:
                self.pair(Path(d), **fields)
                self.assertEqual(twice_result(Path(d), "us", 0).returncode, 1, fields)
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(twice_result(Path(d), "us", 0).returncode, 1)

    def test_a_nonzero_exit_fails_even_when_the_record_says_evidence(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            self.pair(Path(d))
            self.assertEqual(twice_result(Path(d), "us", 1).returncode, 1)


if __name__ == "__main__":
    unittest.main()
