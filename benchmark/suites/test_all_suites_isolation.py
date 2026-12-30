"""BEN-29 (REQ-BEN-004, REQ-TST-005, A2323): what the `all` wrapper must keep true between suites, proved at the unit level.
 (a) reset isolation: every suite is run from `make reset` and BENCH_RESET=0 in the caller's environment cannot switch that off; a suite that ran without a reset is not a pass.
 (b) unique run IDs: every suite of a run has its own run ID and its own record directory; a record of an earlier run never counts for this one.
 (c) cancellation and timeout: a suite that timed out or was cancelled is recorded as FAILED with its name and the reason, never dropped, and the file is written.
 (d) the aggregate keeps every per-suite failure: one red suite makes the whole red, and nothing is averaged away.
The last class plants each fault (a check that accepts anything, an average, a dropped exception) and shows the tests above red. What only a real dispatch of bench-suites.yml can show is listed in
status/BEN-29.md: that `make reset` really empties the stack's state, and that a real cancel of the job reaches this process. SYNTHETIC. Usage: python3 -I -m unittest benchmark.suites.test_all_suites_isolation"""
import contextlib
import io
import json
import os
import shutil
import subprocess
import tempfile
import unittest
from collections.abc import Callable, Iterator
from pathlib import Path
from typing import Any

from benchmark.suites import all_suites

ROOT = Path(__file__).resolve().parents[2]


def field(cmd: list[str], name: str) -> str:
    return next(a.split("=", 1)[1] for a in cmd if a.startswith(f"{name}="))


def write_record(out: Path, suite: str, **fields: Any) -> None:
    d = out / all_suites.slug(suite)
    d.mkdir(parents=True, exist_ok=True)
    (d / "suite-run.json").write_text(json.dumps({"suite": suite, "status": "COMPLETE", "selected": 5, "reset_done": True, **fields}), encoding="utf-8")


def runner_writing(out: Path, codes: dict[str, int] | None = None, records: dict[str, dict[str, Any]] | None = None) -> Callable[[list[str]], int]:
    def fake(cmd: list[str]) -> int:
        suite = field(cmd, "BENCH_STACK_SUITE")
        write_record(out, suite, **{"run_id": field(cmd, "BENCH_STACK_RUN_ID"), **(records or {}).get(suite, {})})
        return (codes or {}).get(suite, 0)
    return fake


def rows_of(out: Path) -> dict[str, dict[str, Any]]:
    return {r["suite"]: r for r in json.loads((out / "all-run.json").read_text(encoding="utf-8"))["suites"]}


@contextlib.contextmanager
def swapped(name: str, value: Any) -> Iterator[None]:
    old = getattr(all_suites, name)
    setattr(all_suites, name, value)
    try:
        yield
    finally:
        setattr(all_suites, name, old)


class ResetIsolation(unittest.TestCase):
    def test_every_suite_command_forces_the_reset_whatever_the_caller_set(self) -> None:
        for suite in all_suites.ORDER:
            self.assertIn("BENCH_RESET=1", all_suites.command(suite, f"{suite}-r1"), suite)

    @unittest.skipUnless(shutil.which("make"), "needs make")
    def test_a_caller_with_bench_reset_zero_in_the_environment_still_gets_the_reset(self) -> None:
        env = {k: v for k, v in os.environ.items() if k != "BENCH_MAX_BODY_BYTES"}
        env["BENCH_RESET"] = "0"
        for suite in all_suites.ORDER:
            cmd = all_suites.command(suite, f"{suite}-r1")
            got = subprocess.run([cmd[0], "-n", *cmd[1:]], cwd=ROOT, capture_output=True, text=True, env=env, check=False)  # -n prints the recipe and runs nothing
            self.assertEqual(got.returncode, 0, got.stderr)
            self.assertIn("bench_stack_not_run.py", got.stdout, suite)  # the stack legs are NOT RUN until a pair mode exists (#1918), so no recipe reads a reset at all
            self.assertNotIn('BENCH_RESET="0"', got.stdout, suite)
            self.assertIn("BENCH_RESET=1", cmd, suite)  # what the wrapper sends make is pinned above; make's command-line value outranks the caller's environment

    def test_a_suite_that_ran_without_a_reset_is_not_a_pass_and_names_why(self) -> None:
        for reset in (False, None, "yes", 1):
            with tempfile.TemporaryDirectory() as d:
                out = Path(d)
                records: dict[str, Any] = {"us": {"reset_done": reset}}
                if reset is None:
                    records["us"] = {}
                runner = runner_writing(out, records=records)

                def without(cmd: list[str], runner: Callable[[list[str]], int] = runner, out: Path = out, absent: bool = reset is None) -> int:
                    code = runner(cmd)
                    if absent and field(cmd, "BENCH_STACK_SUITE") == "us":
                        path = out / "us" / "suite-run.json"
                        record = json.loads(path.read_text(encoding="utf-8"))
                        del record["reset_done"]
                        path.write_text(json.dumps(record), encoding="utf-8")
                    return code

                code = all_suites.run(out, "t1", without)
                row = rows_of(out)["us"]
            self.assertEqual(code, 1, reset)
            self.assertEqual(row["status"], "FAILED", reset)
            self.assertIn("reset", row["reason"], reset)

    def test_the_other_suites_still_pass_when_one_ran_without_a_reset(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            out = Path(d)
            all_suites.run(out, "t1", runner_writing(out, records={"chaos": {"reset_done": False}}))
            statuses = {s: r["status"] for s, r in rows_of(out).items()}
        self.assertEqual(statuses["chaos"], "FAILED")
        self.assertEqual({s for s, st in statuses.items() if st != "PASSED"}, {"chaos"})


class UniqueRunIds(unittest.TestCase):
    def test_every_suite_of_a_run_has_its_own_run_id_and_its_own_record_directory(self) -> None:
        slugs = [all_suites.slug(s) for s in all_suites.ORDER]
        self.assertEqual(len(set(slugs)), len(slugs))
        with tempfile.TemporaryDirectory() as d:
            out = Path(d)
            seen: list[str] = []

            def record_ids(cmd: list[str]) -> int:
                seen.append(field(cmd, "BENCH_STACK_RUN_ID"))
                return runner_writing(out)(cmd)

            all_suites.run(out, "t1", record_ids)
            ids = [r["run_id"] for r in rows_of(out).values()]
        self.assertEqual(len(set(ids)), len(ids))
        self.assertEqual(seen, ids)

    def test_two_runs_never_share_a_suite_run_id(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            first, second = Path(d) / "a", Path(d) / "b"
            all_suites.run(first, "t1", runner_writing(first))
            all_suites.run(second, "t2", runner_writing(second))
            ids_a = {r["run_id"] for r in rows_of(first).values()}
            ids_b = {r["run_id"] for r in rows_of(second).values()}
        self.assertFalse(ids_a & ids_b)

    def test_the_records_of_an_earlier_run_in_the_same_directory_count_for_nothing(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            out = Path(d)
            self.assertEqual(all_suites.run(out, "t1", runner_writing(out)), 0)
            code = all_suites.run(out, "t2", lambda cmd: 0)  # the second run runs nothing; the first run's records are still on disk
            statuses = {r["status"] for r in rows_of(out).values()}
        self.assertEqual(code, 3)
        self.assertEqual(statuses, {"NOT_RUN"})

    def test_one_suite_reading_the_record_of_another_suite_of_the_same_run_is_not_a_pass(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            out = Path(d)

            def copies_the_previous_record(cmd: list[str]) -> int:
                suite = field(cmd, "BENCH_STACK_SUITE")
                if suite == "us":
                    return runner_writing(out)(cmd)
                if suite == "chaos":
                    shutil.copytree(out / "us", out / "chaos")  # chaos's directory holds us's record
                    return 0
                return runner_writing(out)(cmd)

            code = all_suites.run(out, "t1", copies_the_previous_record)
            statuses = {s: r["status"] for s, r in rows_of(out).items()}
        self.assertEqual(code, 3)
        self.assertEqual(statuses["chaos"], "NOT_RUN")


class CancellationAndTimeout(unittest.TestCase):
    def interrupted_run(self, at: str, error: BaseException) -> tuple[int, dict[str, dict[str, Any]]]:
        with tempfile.TemporaryDirectory() as d:
            out = Path(d)
            ok = runner_writing(out)

            def runner(cmd: list[str]) -> int:
                if field(cmd, "BENCH_STACK_SUITE") == at:
                    raise error
                return ok(cmd)

            try:
                code = all_suites.run(out, "t1", runner)
            except (KeyboardInterrupt, subprocess.TimeoutExpired) as escaped:
                self.fail(f"{type(escaped).__name__} escaped the wrapper; the suite was not recorded as failed")
            return code, rows_of(out)

    def test_a_suite_that_timed_out_is_recorded_failed_with_its_name_and_the_rest_still_run(self) -> None:
        code, rows = self.interrupted_run("chaos", subprocess.TimeoutExpired(cmd="make", timeout=1))
        self.assertEqual(rows["chaos"]["status"], "FAILED")
        self.assertIn("timed out", rows["chaos"]["reason"])
        self.assertEqual({s for s, r in rows.items() if r["status"] != "PASSED"}, {"chaos"})
        self.assertEqual(code, 1)

    def test_a_cancelled_suite_is_recorded_failed_with_its_name_and_the_unstarted_ones_are_named_not_run(self) -> None:
        code, rows = self.interrupted_run("chaos", KeyboardInterrupt())
        self.assertEqual(rows["chaos"]["status"], "FAILED")
        self.assertIn("cancelled", rows["chaos"]["reason"])
        order = list(all_suites.ORDER)
        after = order[order.index("chaos") + 1:]
        self.assertTrue(after)
        for suite in after:
            self.assertEqual(rows[suite]["status"], "NOT_RUN", suite)
            self.assertIn("cancelled", rows[suite]["reason"], suite)
        self.assertEqual(set(rows), set(order))  # nothing dropped from the record
        self.assertNotEqual(code, 0)

    def test_a_kill_signal_exit_is_a_failure_whatever_the_record_says(self) -> None:
        for exit_code in (124, 137, 143, -9, -15):
            with tempfile.TemporaryDirectory() as d:
                out = Path(d)
                code = all_suites.run(out, "t1", runner_writing(out, codes={"smoke": exit_code}))
                row = rows_of(out)["smoke"]
            self.assertEqual((code, row["status"]), (1, "FAILED"), exit_code)

    def test_a_timeout_with_no_record_still_names_the_suite_and_fails_the_whole(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            out = Path(d)

            def timeout_without_record(cmd: list[str]) -> int:
                if field(cmd, "BENCH_STACK_SUITE") == "us":
                    raise subprocess.TimeoutExpired(cmd="make", timeout=1)
                return runner_writing(out)(cmd)

            try:
                code = all_suites.run(out, "t1", timeout_without_record)
            except subprocess.TimeoutExpired:
                self.fail("the timeout escaped the wrapper; the suite was not recorded as failed")
            row = rows_of(out)["us"]
        self.assertEqual((row["suite"], row["status"]), ("us", "FAILED"))
        self.assertNotEqual(code, 0)


class AggregateKeepsEveryFailure(unittest.TestCase):
    def test_one_red_suite_among_all_green_makes_the_aggregate_red(self) -> None:
        for suite in all_suites.ORDER:
            with tempfile.TemporaryDirectory() as d:
                out = Path(d)
                code = all_suites.run(out, "t1", runner_writing(out, codes={suite: 1}, records={suite: {"status": "INCOMPLETE_OR_GATE_NOT_ZERO"}}))
                rows = rows_of(out)
            self.assertEqual(code, 1, suite)
            self.assertEqual([s for s, r in rows.items() if r["status"] != "PASSED"], [suite])

    def test_every_failing_suite_stays_in_the_record_with_its_own_status_and_nothing_is_averaged(self) -> None:
        bad = {"us": "INCOMPLETE_OR_GATE_NOT_ZERO", "evil": "INCOMPLETE_OR_GATE_NOT_ZERO", "full": "NOT_RUN", "smoke": "INPUT_ERROR"}
        with tempfile.TemporaryDirectory() as d:
            out = Path(d)
            code = all_suites.run(out, "t1", runner_writing(out, records={s: {"status": st} for s, st in bad.items()}))
            rows = rows_of(out)
        self.assertEqual({s: rows[s]["status"] for s in bad}, {"us": "FAILED", "evil": "FAILED", "full": "NOT_RUN", "smoke": "BAD_INPUT"})
        self.assertEqual(sum(1 for r in rows.values() if r["status"] == "PASSED"), len(all_suites.ORDER) - len(bad))
        self.assertEqual(code, 3)

    def test_the_aggregate_is_the_worst_status_however_many_suites_pass(self) -> None:
        passed = [{"suite": f"p{i}", "status": "PASSED"} for i in range(50)]
        for status, want in (("FAILED", 1), ("BAD_INPUT", 2), ("NOT_RUN", 3)):
            self.assertEqual(all_suites.aggregate([*passed, {"suite": "x", "status": status}]), want, status)
        self.assertEqual(all_suites.aggregate(passed), 0)
        self.assertEqual(all_suites.aggregate([]), 0)


class PlantedFaults(unittest.TestCase):
    """A2323: each fault below is planted in the wrapper in memory, and the tests of the property it breaks must go red; without it they are green."""

    def failing(self, case: type[unittest.TestCase]) -> set[str]:
        suite = unittest.defaultTestLoader.loadTestsFromTestCase(case)
        result = unittest.TextTestRunner(stream=io.StringIO()).run(suite)
        return {t.id().rsplit(".", 1)[-1] for t, _ in [*result.failures, *result.errors]}

    def test_the_real_wrapper_passes_every_property_above(self) -> None:
        for case in (ResetIsolation, UniqueRunIds, CancellationAndTimeout, AggregateKeepsEveryFailure):
            self.assertEqual(self.failing(case), set(), case.__name__)

    def test_a_command_that_drops_the_forced_reset_turns_the_reset_tests_red(self) -> None:
        with swapped("command", lambda suite, run_id: ["make", "bench-stack-run", f"BENCH_STACK_SUITE={suite}", f"BENCH_STACK_RUN_ID={run_id}"]):
            red = self.failing(ResetIsolation)
        self.assertIn("test_every_suite_command_forces_the_reset_whatever_the_caller_set", red)

    def test_a_reset_check_that_accepts_anything_turns_the_no_reset_test_red(self) -> None:
        with swapped("reset_ok", lambda record: True):
            red = self.failing(ResetIsolation)
        self.assertIn("test_a_suite_that_ran_without_a_reset_is_not_a_pass_and_names_why", red)

    def test_run_ids_that_repeat_turn_the_unique_id_tests_red(self) -> None:
        real = all_suites.command
        with swapped("command", lambda suite, run_id: real(suite, "same")):
            red = self.failing(UniqueRunIds)
        self.assertTrue(red)

    def test_a_wrapper_that_swallows_a_timeout_as_success_turns_the_cancellation_tests_red(self) -> None:
        def swallow(runner: Callable[[list[str]], int], cmd: list[str]) -> tuple[int, str | None]:
            try:
                return runner(cmd), None
            except (subprocess.TimeoutExpired, KeyboardInterrupt):
                return 0, None
        with swapped("run_one", swallow):
            red = self.failing(CancellationAndTimeout)
        self.assertIn("test_a_suite_that_timed_out_is_recorded_failed_with_its_name_and_the_rest_still_run", red)
        self.assertIn("test_a_cancelled_suite_is_recorded_failed_with_its_name_and_the_unstarted_ones_are_named_not_run", red)

    def test_an_aggregate_that_averages_the_failures_away_turns_the_aggregate_tests_red(self) -> None:
        def majority(rows: list[dict[str, Any]]) -> int:
            passed = sum(1 for r in rows if r["status"] == "PASSED")
            return 0 if passed * 2 > len(rows) else 1
        with swapped("aggregate", majority):
            red = self.failing(AggregateKeepsEveryFailure)
        self.assertIn("test_one_red_suite_among_all_green_makes_the_aggregate_red", red)
        self.assertIn("test_the_aggregate_is_the_worst_status_however_many_suites_pass", red)


if __name__ == "__main__":
    unittest.main()
