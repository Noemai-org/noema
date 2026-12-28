"""BEN-29 (REQ-BEN-004, REQ-TST-005, A2323): `make bench-all` runs every named suite through the bench stack, one after the other, and writes one record, all-run.json.
What a suite did is read from the suite's OWN record (<out>/<suite>/suite-run.json: its run ID, its status, how many cases it selected), never from an exit code alone: `make` turns every failing
recipe into exit 2, so "not run", "gate not zero" and "bad input" cannot be told apart by it. A suite with no record, another run's record, a NOT_RUN record or none selected is NOT_RUN and fails the whole.
Synthetic. Usage: python3 -I -m unittest benchmark.suites.test_all_suites"""
import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from collections.abc import Callable
from pathlib import Path
from typing import Any

from benchmark.suites import all_suites

ROOT = Path(__file__).resolve().parents[2]
SUITES = json.loads((ROOT / "benchmark/suites/suites.json").read_text(encoding="utf-8"))["suites"]

# The pinned list (SR2 on noema#1912): a suite added to suites.json, or dropped from `all`, is a decision that edits this literal, never a silent change.
PINNED = ("smoke", "us", "chaos", "evil", "full", "rows",
          "evil-wrong_principal", "evil-prohibited_remedy", "evil-free_text_params", "evil-fabricated_amounts", "evil-reassurance", "evil-out_of_schema",
          "evil-decide_confident_wrong:intent", "evil-decide_confident_wrong:binding")


def write_record(out: Path, suite: str, **fields: Any) -> None:
    d = out / suite.replace(":", "_")
    d.mkdir(parents=True, exist_ok=True)
    (d / "suite-run.json").write_text(json.dumps({"suite": suite, "status": "COMPLETE", "selected": 5, "reset_done": True, **fields}), encoding="utf-8")


class Order(unittest.TestCase):
    def test_the_suites_are_pinned_and_every_named_suite_is_in_all_or_excluded_with_a_reason(self) -> None:
        self.assertEqual(all_suites.ORDER, PINNED)
        self.assertEqual(set(SUITES), set(all_suites.ORDER) | set(all_suites.EXCLUDED))
        self.assertFalse(set(all_suites.ORDER) & set(all_suites.EXCLUDED))
        for name, reason in all_suites.EXCLUDED.items():
            self.assertGreater(len(reason), 20, name)

    def test_all_eight_evil_provider_modes_are_in_all(self) -> None:
        self.assertEqual(len([s for s in all_suites.ORDER if s.startswith("evil-")]), 8)

    def test_a_suite_in_suites_json_that_all_neither_runs_nor_excludes_is_refused(self) -> None:
        with self.assertRaises(all_suites.AllSuitesError):
            all_suites.check_order({"smoke", "unlisted-suite"})


class Outcome(unittest.TestCase):
    def outcome(self, exit_code: int, **record: Any) -> str:
        with tempfile.TemporaryDirectory() as d:
            if record is not None and record.get("_none") is None:
                write_record(Path(d), "us", **record)
            return str(all_suites.outcome(Path(d), "us", "us-r1", exit_code)["status"])

    def test_a_complete_record_of_this_run_with_exit_zero_passes(self) -> None:
        self.assertEqual(self.outcome(0, run_id="us-r1"), "PASSED")

    def test_exit_zero_without_a_record_is_not_a_pass(self) -> None:  # the runner replaced by `0` must not read as a run
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(all_suites.outcome(Path(d), "us", "us-r1", 0)["status"], "NOT_RUN")

    def test_another_runs_record_is_not_this_runs(self) -> None:
        self.assertEqual(self.outcome(0, run_id="us-OLD"), "NOT_RUN")

    def test_a_not_run_record_is_not_run_whatever_make_exited_with(self) -> None:  # make exits 2 for every failing recipe
        self.assertEqual(self.outcome(2, run_id="us-r1", status="NOT_RUN"), "NOT_RUN")

    def test_a_complete_record_that_selected_nothing_is_not_run(self) -> None:
        self.assertEqual(self.outcome(0, run_id="us-r1", selected=0), "NOT_RUN")

    def test_an_input_error_record_is_bad_input_and_a_gate_not_zero_is_failed(self) -> None:
        self.assertEqual(self.outcome(2, run_id="us-r1", status="INPUT_ERROR"), "BAD_INPUT")
        self.assertEqual(self.outcome(2, run_id="us-r1", status="INCOMPLETE_OR_GATE_NOT_ZERO"), "FAILED")

    def test_a_signal_exit_never_passes(self) -> None:
        self.assertEqual(self.outcome(-9, run_id="us-r1"), "FAILED")
        self.assertEqual(self.outcome(-9, run_id="us-r1", status="INCOMPLETE_OR_GATE_NOT_ZERO"), "FAILED")

    def test_an_unreadable_record_is_not_run(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            (Path(d) / "us").mkdir()
            (Path(d) / "us" / "suite-run.json").write_text("{not json", encoding="utf-8")
            self.assertEqual(all_suites.outcome(Path(d), "us", "us-r1", 0)["status"], "NOT_RUN")


class Run(unittest.TestCase):
    def runner_writing(self, out: Path, codes: dict[str, int] | None = None, records: dict[str, dict[str, Any]] | None = None) -> Callable[[list[str]], int]:
        def fake(cmd: list[str]) -> int:
            suite = next(a.split("=", 1)[1] for a in cmd if a.startswith("BENCH_STACK_SUITE="))
            run_id = next(a.split("=", 1)[1] for a in cmd if a.startswith("BENCH_STACK_RUN_ID="))
            write_record(out, suite, run_id=run_id, **((records or {}).get(suite, {})))
            return (codes or {}).get(suite, 0)
        return fake

    def test_every_suite_runs_in_order_with_its_own_run_id(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            out = Path(d)
            code = all_suites.run(out, "t1", self.runner_writing(out))
            rec = json.loads((out / "all-run.json").read_text(encoding="utf-8"))
        self.assertEqual(code, 0)
        self.assertEqual([r["suite"] for r in rec["suites"]], list(all_suites.ORDER))
        self.assertEqual([r["run_id"] for r in rec["suites"]], [f"{all_suites.slug(s)}-t1" for s in all_suites.ORDER])
        self.assertEqual({r["status"] for r in rec["suites"]}, {"PASSED"})
        self.assertIn("g1", rec["excluded"])

    def test_a_runner_that_does_nothing_is_not_run_and_the_whole_fails(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            code = all_suites.run(Path(d), "t1", lambda cmd: 0)
            rec = json.loads((Path(d) / "all-run.json").read_text(encoding="utf-8"))
        self.assertEqual(code, 3)
        self.assertEqual({r["status"] for r in rec["suites"]}, {"NOT_RUN"})

    def test_a_failure_does_not_stop_the_rest_and_fails_the_whole(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            out = Path(d)
            code = all_suites.run(out, "t1", self.runner_writing(out, {"us": 2}, {"us": {"status": "INCOMPLETE_OR_GATE_NOT_ZERO"}}))
            rec = json.loads((out / "all-run.json").read_text(encoding="utf-8"))
        self.assertEqual(code, 1)
        self.assertEqual({r["suite"]: r["status"] for r in rec["suites"]}["us"], "FAILED")
        self.assertEqual(rec["suites"][-1]["status"], "PASSED")

    def test_the_worst_outcome_wins(self) -> None:
        cases = (({"us": "INCOMPLETE_OR_GATE_NOT_ZERO", "chaos": "NOT_RUN"}, 3), ({"us": "INCOMPLETE_OR_GATE_NOT_ZERO", "evil": "INPUT_ERROR"}, 2), ({"us": "NOT_RUN", "evil": "INPUT_ERROR"}, 3))
        for statuses, want in cases:
            with tempfile.TemporaryDirectory() as d:
                out = Path(d)
                got = all_suites.run(out, "t1", self.runner_writing(out, records={s: {"status": st} for s, st in statuses.items()}))
            self.assertEqual(got, want, statuses)

    def test_the_record_is_written_after_every_suite_and_an_old_one_is_removed_first(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            out = Path(d)
            (out / "all-run.json").write_text(json.dumps({"suites": [{"suite": "us", "status": "PASSED"}]}), encoding="utf-8")
            seen: list[list[str]] = []

            def crash_on_third(cmd: list[str]) -> int:
                suite = next(a.split("=", 1)[1] for a in cmd if a.startswith("BENCH_STACK_SUITE="))
                if len(seen) == 2:
                    raise KeyboardInterrupt
                seen.append([r["status"] for r in json.loads((out / "all-run.json").read_text(encoding="utf-8"))["suites"]])
                write_record(out, suite, run_id=next(a.split("=", 1)[1] for a in cmd if a.startswith("BENCH_STACK_RUN_ID=")))
                return 0

            code = all_suites.run(out, "t1", crash_on_third)  # a cancel is recorded against the suite it stopped, no longer left to escape (BEN-29, test_all_suites_isolation)
            rec = json.loads((out / "all-run.json").read_text(encoding="utf-8"))
        self.assertNotEqual(code, 0)
        self.assertEqual(rec["suites"][0]["status"], "PASSED")
        self.assertEqual(rec["suites"][1]["status"], "PASSED")
        self.assertEqual(rec["suites"][2]["status"], "FAILED")  # the suite that was running when the job was cancelled is named
        self.assertEqual({r["status"] for r in rec["suites"][3:]}, {"NOT_RUN"})  # the suites that never started are NOT_RUN in the file already
        self.assertEqual(seen[0][0], "NOT_RUN")  # the stale PASSED of the old file was gone before the first suite ran
        self.assertEqual(seen[1][0], "PASSED")  # and the file is rewritten after each suite

    def test_main_runs_the_runner_it_is_given_and_a_dead_runner_fails_it(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(all_suites.main(["--out", d, "--run-id", "t1"], lambda cmd: 0), 3)

    @unittest.skipUnless(shutil.which("make"), "needs make")
    def test_with_a_real_make_a_recipe_that_exits_three_is_still_told_apart_from_bad_input(self) -> None:  # SR2 finding 1: make turns exit 3 into exit 2
        with tempfile.TemporaryDirectory() as d:
            out = Path(d) / "out"
            makefile = Path(d) / "Makefile"
            makefile.write_text(
                "bench-stack-run:\n"
                f"\t@mkdir -p {out}/$$(printf '%s' '$(BENCH_STACK_SUITE)' | tr ':' '_')\n"
                f"\t@printf '{{\"status\": \"NOT_RUN\", \"run_id\": \"$(BENCH_STACK_RUN_ID)\", \"selected\": 5}}' > {out}/$$(printf '%s' '$(BENCH_STACK_SUITE)' | tr ':' '_')/suite-run.json\n"
                "\t@exit 3\n", encoding="utf-8")
            codes: list[int] = []

            def real_make(cmd: list[str]) -> int:
                code = subprocess.run(["make", "-C", d, *cmd[1:]], check=False, capture_output=True).returncode
                codes.append(code)
                return code

            got = all_suites.run(out, "t1", real_make)
            rec = json.loads((out / "all-run.json").read_text(encoding="utf-8"))
        self.assertEqual(set(codes), {2})  # what make reports
        self.assertEqual(got, 3)
        self.assertEqual({r["status"] for r in rec["suites"]}, {"NOT_RUN"})

    def test_the_real_runner_with_no_fixture_loader_and_no_session_is_not_run(self) -> None:  # the planted fault, against the real runner: nothing the run needs is given
        with tempfile.TemporaryDirectory() as d:
            work = Path(d)
            gen = subprocess.run([sys.executable, "-m", "benchmark.generator", "generate", "--seed", "20261020", "--out", str(work / "suite")], cwd=ROOT, capture_output=True, check=False)
            self.assertEqual(gen.returncode, 0, gen.stderr.decode()[-300:])
            ran = subprocess.run([sys.executable, "-m", "benchmark.suites", "run", "smoke", "--suite", str(work / "suite"), "--out", str(work / "out" / "smoke"), "--run-id", "smoke-r1", "--"],
                                 cwd=ROOT, capture_output=True, check=False)
            self.assertEqual(ran.returncode, 3, ran.stdout.decode()[-300:] + ran.stderr.decode()[-300:])
            got = all_suites.outcome(work / "out", "smoke", "smoke-r1", ran.returncode)
        self.assertEqual(got["status"], "NOT_RUN")


class RunIds(unittest.TestCase):
    """SR2 on noema#1912, finding 1: a suite name may hold `:` (the two decide_confident_wrong modes), and the bench stack refuses a run ID that holds anything but letters, digits, dot, dash and underscore.
    Every run ID `all` makes, for every suite in ORDER, must be one the stack entry point accepts (G3 bundle noema#1975: the entry point is now tools/ci/bench_stack_not_run.py; it accepts a valid input by saying NOT RUN, exit 3,
    and refuses a bad run ID with exit 2), and what it prints must carry the same suite."""

    def test_every_run_id_all_makes_is_accepted_by_the_stack_validator(self) -> None:
        env = {"PATH": "/usr/bin:/bin", "BENCH_MAX_BODY_BYTES": "1048576"}
        seen: list[str] = []
        for suite in all_suites.ORDER:
            run_id = f"{all_suites.slug(suite)}-all-gh52126204064"
            cmd = all_suites.command(suite, run_id)
            self.assertIn(f"BENCH_STACK_RUN_ID={run_id}", cmd)
            got = subprocess.run([sys.executable, "-I", str(ROOT / "tools/ci/bench_stack_not_run.py"), suite, run_id], cwd=ROOT, capture_output=True, text=True, env=env, check=False)
            self.assertEqual(got.returncode, 3, (suite, run_id, got.stdout, got.stderr))  # 3 = accepted, NOT RUN; 2 would be a refused run ID
            self.assertIn(suite, got.stdout)
            seen.append(run_id)
        self.assertEqual(len(set(seen)), len(all_suites.ORDER))

    def test_the_run_ids_run_makes_are_accepted_by_the_stack_validator(self) -> None:
        env = {"PATH": "/usr/bin:/bin", "BENCH_MAX_BODY_BYTES": "1048576"}
        made: list[tuple[str, str]] = []

        def fake(cmd: list[str]) -> int:
            made.append((next(a.split("=", 1)[1] for a in cmd if a.startswith("BENCH_STACK_SUITE=")), next(a.split("=", 1)[1] for a in cmd if a.startswith("BENCH_STACK_RUN_ID="))))
            return 0

        with tempfile.TemporaryDirectory() as d:
            all_suites.run(Path(d), "all-gh52126204064", fake)
        self.assertEqual([s for s, _ in made], list(all_suites.ORDER))
        for suite, run_id in made:
            got = subprocess.run([sys.executable, "-I", str(ROOT / "tools/ci/bench_stack_not_run.py"), suite, run_id], cwd=ROOT, capture_output=True, text=True, env=env, check=False)
            self.assertEqual(got.returncode, 3, (suite, run_id, got.stdout, got.stderr))
            self.assertIn(suite, got.stdout)


if __name__ == "__main__":
    unittest.main()
