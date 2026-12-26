"""BEN-29 (REQ-BEN-004, REQ-TST-005): `make bench-all` runs every named suite in turn, keeps going after a failure, and writes one record naming each suite's run ID and exit code.
A suite that did not run (exit 3) is recorded as such and makes the whole command fail; it is never read as a pass. Synthetic. Usage: python3 -I -m unittest benchmark.suites.test_all_suites"""
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.suites import all_suites

ROOT = Path(__file__).resolve().parents[2]


class AllSuites(unittest.TestCase):
    def run_all(self, codes: dict[str, int], out: Path) -> tuple[int, dict[str, Any]]:
        calls: list[list[str]] = []

        def fake(cmd: list[str]) -> int:
            calls.append(cmd)
            return codes.get(next(s for s in all_suites.ORDER if f"bench-{s}" in cmd or (s == "g1" and "bench-g1" in cmd)), 0)

        code = all_suites.run(out, "t1", fake)
        self.assertEqual(len(calls), len(all_suites.ORDER))
        return code, json.loads((out / "all-run.json").read_text(encoding="utf-8"))

    def test_every_suite_runs_in_order_with_its_own_run_id(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            code, rec = self.run_all({}, Path(d))
        self.assertEqual(code, 0)
        self.assertEqual([r["suite"] for r in rec["suites"]], list(all_suites.ORDER))
        self.assertEqual([r["run_id"] for r in rec["suites"]], [f"{s}-t1" for s in all_suites.ORDER])

    def test_a_failure_does_not_stop_the_rest_and_fails_the_whole(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            code, rec = self.run_all({"us": 1}, Path(d))
        self.assertEqual(code, 1)
        self.assertEqual({r["suite"]: r["exit"] for r in rec["suites"]}["us"], 1)
        self.assertEqual(rec["suites"][-1]["exit"], 0)

    def test_not_run_is_recorded_and_is_never_a_pass(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            code, rec = self.run_all({"chaos": 3}, Path(d))
        self.assertEqual(code, 3)
        self.assertEqual({r["suite"]: r["status"] for r in rec["suites"]}["chaos"], "NOT_RUN")

    def test_the_worst_exit_wins(self) -> None:
        for codes, want in (({"us": 1, "chaos": 3}, 3), ({"us": 1, "evil": 2}, 2), ({"us": 3, "evil": 2}, 3)):
            with tempfile.TemporaryDirectory() as d:
                self.assertEqual(self.run_all(codes, Path(d))[0], want)

    def test_the_make_target_and_the_dispatch_option_exist_and_name_no_held_out_layer(self) -> None:
        make = (ROOT / "Makefile").read_text(encoding="utf-8")
        self.assertIn("\nbench-all:", make)
        wf = (ROOT / ".github/workflows/bench-suites.yml").read_text(encoding="utf-8")
        self.assertIn("all]", wf)
        self.assertNotIn("heldout", make[make.index("\nbench-all:"):make.index("\nbench-all:") + 400])
        self.assertNotIn("pull_request:", wf)
        self.assertNotIn("schedule:", wf)


if __name__ == "__main__":
    unittest.main()
