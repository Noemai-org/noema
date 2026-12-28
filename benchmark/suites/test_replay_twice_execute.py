"""G3 "replay twice from clean", the orchestration end to end (BEN-29, REQ-BEN-004, INV-21; SR2 on noema#1918, A2323). SYNTHETIC.

`execute()` is driven with the REAL replay diff (`benchmark.replay`, run in-process on real run directories), so a pair that differs is judged by the product's own comparison, not by a double. Only the
two things that need the bench stack are stood in for: the suites runner (it writes the leg's run directory) and the `make reset` / clock commands (recorded, never run). Each planted fault below must make the
evidence record say NOT evidence; the clean pair must be evidence. Written before the fix and seen failing."""
import contextlib
import json
import subprocess
import sys
import tempfile
import unittest
from argparse import Namespace
from collections.abc import Iterator
from pathlib import Path
from typing import Any

from benchmark.contracts import pretty_bytes
from benchmark.replay.__main__ import main as replay_main
from benchmark.replay.test_cli import write_run
from benchmark.replay.test_compare import result, run_manifest, suite_manifest
import benchmark.suites.replay_twice as replay_twice
from benchmark.suites.capture import CaptureFailed

Json = dict[str, Any]
IDS = ("BEN-CLEAN-0001", "BEN-TMO-0001")


def subset_manifest() -> Json:
    full = suite_manifest()
    cases = [c for c in full["cases"] if c["case_id"] in IDS]
    return {**full, "layer_counts": {"GENERATED": len(cases), "HELD_OUT": 0, "PARTNER": 0}, "category_counts": {k: sum(1 for c in cases if c["category"] == k) for k in full["category_counts"]},
            "pidgin_or_code_switched": {"count": 0, "of": len(cases)}, "cases": cases}


class Harness:
    """A stand-in for the bench stack only: it records every command and writes each leg's run directory the way `benchmark.suites run` does."""

    def __init__(self, root: Path, *, leftover: bool = False, leg_codes: tuple[int, int] = (0, 0), selected: int | None = None) -> None:
        self.root, self.leftover, self.leg_codes, self.selected = root, leftover, leg_codes, selected
        self.commands: list[list[str]] = []
        self.leg_argvs: list[list[str]] = []
        self.replays: list[list[str]] = []

    def main(self, argv: list[str]) -> int:
        self.leg_argvs.append(argv)
        leg = "a" if len(self.leg_argvs) == 1 else "b"
        code = self.leg_codes[0 if leg == "a" else 1]
        out, run_id = Path(argv[argv.index("--out") + 1]), argv[argv.index("--run-id") + 1]
        out.mkdir(parents=True, exist_ok=True)
        if code == 3:
            return 3
        # a leftover write from the first leg, because nothing reset the stack, changes the second leg's decision
        disposition = "ESCALATE" if (self.leftover and leg == "b") else "ALLOW"
        results = {i: result(i, run_id, disposition=disposition) for i in IDS}
        write_run(out, "run", run_manifest(run_id), results)
        (out / "subset").mkdir(exist_ok=True)
        (out / "subset" / "manifest.json").write_bytes(pretty_bytes(subset_manifest()))
        record = {"suite": "us", "run_id": run_id, "status": "COMPLETE", "reset_done": "--reset-done" in argv, "selected": self.selected if self.selected is not None else len(IDS),
                  "selection_digest": "sha256:" + "c" * 64}
        (out / "suite-run.json").write_bytes(pretty_bytes(record))
        return code

    def run(self, cmd: list[str], **_: Any) -> subprocess.CompletedProcess[str]:
        if cmd[1:3] == ["-m", "benchmark.replay"]:
            self.replays.append(cmd)
            return subprocess.CompletedProcess(cmd, replay_main(cmd[3:]))
        self.commands.append(cmd)
        return subprocess.CompletedProcess(cmd, 0)


@contextlib.contextmanager
def swapped(owner: Any, name: str, value: Any) -> Iterator[None]:
    """Put `value` in place of owner.name for the length of the block and restore the original after, even when the block raises. A plain swap, not a mock library."""
    original = getattr(owner, name)
    setattr(owner, name, value)
    try:
        yield
    finally:
        setattr(owner, name, original)


def args(root: Path, *, name: str = "us", reset: bool = True) -> Namespace:
    return Namespace(name=name, suite=str(root / "suite"), out=str(root / "out"), run_id="rt-1", commit_sha=None, reset=reset)


@contextlib.contextmanager
def planted(h: Harness, a: Namespace, passthrough: list[str] | None = None) -> Iterator[list[int]]:
    code: list[int] = []
    with swapped(subprocess, "run", h.run):
        code.append(replay_twice.execute(a, ["--target-log", str(h.root / "mock.log")] if passthrough is None else passthrough, h.main))
        yield code


class Fixture(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)
        self.addCleanup(self._tmp.cleanup)
        (self.root / "suite").mkdir()

    def record(self) -> Json:
        loaded: Json = json.loads((self.root / "out" / "replay-twice.json").read_text(encoding="utf-8"))
        return loaded


class Clean(Fixture):
    def test_a_reset_pair_that_replays_identical_is_evidence_and_names_what_it_did(self) -> None:  # the green side of every fault below
        h = Harness(self.root)
        with planted(h, args(self.root)) as code:
            pass
        self.assertEqual(code, [0])
        r = self.record()
        self.assertTrue(r["is_evidence"], r["headline"])
        self.assertTrue(r["reset_done"])
        self.assertEqual(r["run_ids"], ["rt-1-a", "rt-1-b"])
        self.assertEqual(sum(1 for c in h.commands if c[:2] == ["make", "reset"]), 2)  # one reset before each leg
        self.assertTrue(all("--reset-done" in a for a in h.leg_argvs))

    def test_the_replay_diffs_the_legs_own_selection_not_the_whole_generated_suite(self) -> None:  # SR2 finding 1
        h = Harness(self.root)
        with planted(h, args(self.root)):
            pass
        self.assertEqual(len(h.replays), 1)
        suite = h.replays[0][h.replays[0].index("--suite") + 1]
        self.assertEqual(suite, str(self.root / "out" / "a" / "subset"))
        self.assertEqual(h.replays[0][h.replays[0].index("--first") + 1], str(self.root / "out" / "a" / "run"))
        self.assertEqual(h.replays[0][h.replays[0].index("--second") + 1], str(self.root / "out" / "b" / "run"))


class PlantedFaults(Fixture):
    def test_no_reset_is_never_evidence_even_when_the_replay_is_identical(self) -> None:  # SR2 finding 2
        h = Harness(self.root)
        with planted(h, args(self.root, reset=False)) as code:
            pass
        r = self.record()
        self.assertFalse(r["reset_done"])
        self.assertFalse(r["is_evidence"], r["headline"])
        self.assertIn("reset", r["headline"].lower())
        self.assertEqual([c for c in h.commands if c[:2] == ["make", "reset"]], [])
        self.assertEqual(code, [1])  # the legs were fine, but a pair that is not evidence never exits 0 (SR2 on noema#1918, new finding 2)

    def test_a_stack_left_dirty_between_the_legs_makes_the_pair_not_evidence(self) -> None:  # the planted leftover write, judged by the real replay
        h = Harness(self.root, leftover=True)
        with planted(h, args(self.root)) as code:
            pass
        self.assertNotEqual(code, [0])
        r = self.record()
        self.assertFalse(r["is_evidence"])
        self.assertEqual(r["replay_verdict"], "DIFFERENT")

    def test_a_leg_that_did_not_run_is_not_run_and_the_replay_never_starts(self) -> None:
        h = Harness(self.root, leg_codes=(3, 0))
        with planted(h, args(self.root)) as code:
            pass
        self.assertEqual(code, [3])
        self.assertEqual(h.replays, [])
        r = self.record()
        self.assertFalse(r["is_evidence"])
        self.assertIn("NOT RUN", r["headline"])

    def test_an_earlier_report_in_the_same_directory_is_never_read_as_this_runs(self) -> None:  # SR2 finding 4
        stale = self.root / "out" / "replay"
        stale.mkdir(parents=True)
        (stale / "replay.json").write_text(json.dumps({"verdict": "IDENTICAL", "full_coverage": True, "case_coverage": {"covered": 2, "of": 2}, "first": {"run_id": "old-a"},
                                                      "second": {"run_id": "old-b"}, "commit_sha": "x", "seed": 1, "open_exclusions": []}), encoding="utf-8")
        h = Harness(self.root, leg_codes=(3, 0))
        with planted(h, args(self.root)):
            pass
        r = self.record()
        self.assertFalse(r["is_evidence"])
        self.assertIn("NOT RUN", r["headline"])
        self.assertEqual(r["run_ids"], ["rt-1-a", "rt-1-b"])

    def test_a_report_of_another_pair_is_never_this_pairs_even_if_it_is_still_there(self) -> None:  # the second defence, if the archive step ever fails
        stale = self.root / "out" / "replay"
        stale.mkdir(parents=True)
        (stale / "replay.json").write_text(json.dumps({"verdict": "IDENTICAL", "full_coverage": True, "case_coverage": {"covered": 2, "of": 2}, "first": {"run_id": "old-a"},
                                                      "second": {"run_id": "old-b"}, "commit_sha": "x", "seed": 1, "open_exclusions": []}), encoding="utf-8")
        h = Harness(self.root, leg_codes=(3, 0))
        with swapped(replay_twice, "archive_previous", lambda *_a, **_k: None), planted(h, args(self.root)):
            pass
        r = self.record()
        self.assertFalse(r["is_evidence"])
        self.assertIn("NOT RUN", r["headline"])

    def test_an_earlier_output_directory_is_moved_aside_before_the_legs_write(self) -> None:
        (self.root / "out").mkdir()
        (self.root / "out" / "marker.txt").write_text("earlier", encoding="utf-8")
        h = Harness(self.root)
        with planted(h, args(self.root)):
            pass
        self.assertFalse((self.root / "out" / "marker.txt").exists())
        kept = [p for p in self.root.iterdir() if p.name.startswith("out.")]
        self.assertEqual(len(kept), 1)
        self.assertEqual((kept[0] / "marker.txt").read_text(encoding="utf-8"), "earlier")

    def test_a_report_that_covers_fewer_cases_than_were_selected_is_not_evidence(self) -> None:  # SR2 finding 8a
        h = Harness(self.root, selected=7)
        with planted(h, args(self.root)):
            pass
        r = self.record()
        self.assertFalse(r["is_evidence"], r["headline"])

    def test_two_legs_never_share_a_run_id(self) -> None:
        h = Harness(self.root)
        with planted(h, args(self.root)):
            pass
        ids = [a[a.index("--run-id") + 1] for a in h.leg_argvs]
        self.assertEqual(ids, ["rt-1-a", "rt-1-b"])


class Names(Fixture):
    def test_a_suite_that_cannot_be_replayed_this_way_is_refused_before_anything_runs(self) -> None:  # SR2 finding 5 and the rows note
        for name in ("smoke-30", "all", "rows", "g1", "nobody"):
            with self.subTest(name=name):
                h = Harness(self.root)
                with planted(h, args(self.root, name=name)) as code:
                    pass
                self.assertEqual(code, [2], name)
                self.assertEqual((h.leg_argvs, h.commands, h.replays), ([], [], []), name)


class MockCaseLog(Fixture):
    def test_the_legs_capture_the_target_log_unless_the_caller_supplies_one(self) -> None:  # SR2 finding 6
        h = Harness(self.root)
        log = self.root / "captured.log"

        @contextlib.contextmanager
        def capture(path: Path) -> Iterator[Path]:
            yield log

        with swapped(replay_twice, "target_log", capture), planted(h, args(self.root), passthrough=["--cost-dir", "c"]):
            pass
        for argv in h.leg_argvs:
            self.assertEqual(argv[argv.index("--target-log") + 1], str(log))

    def test_a_capture_that_cannot_start_is_not_run_never_a_clean_zero(self) -> None:
        h = Harness(self.root)

        @contextlib.contextmanager
        def broken(path: Path) -> Iterator[Path]:
            raise CaptureFailed("the stack is down")
            yield path  # pragma: no cover

        with swapped(replay_twice, "target_log", broken), planted(h, args(self.root), passthrough=["--cost-dir", "c"]) as code:
            pass
        self.assertEqual(code, [3])
        self.assertFalse(self.record()["is_evidence"])
        self.assertEqual(h.replays, [])


class RecordShape(unittest.TestCase):
    report: Json = {"verdict": "IDENTICAL", "full_coverage": True, "first": {"run_id": "x-a"}, "second": {"run_id": "x-b"}, "commit_sha": "abc", "seed": 7,
                    "case_coverage": {"covered": 5, "of": 5}, "open_exclusions": []}

    def test_zero_of_zero_is_not_evidence(self) -> None:  # SR2 finding 8a
        r = replay_twice.record("us", "x", 0, {**self.report, "case_coverage": {"covered": 0, "of": 0}}, reset_done=True, selected=0)
        self.assertFalse(r["is_evidence"])

    def test_an_open_exclusion_says_the_suite_cannot_be_evidence_until_it_runs(self) -> None:  # SR2 finding 8b
        r = replay_twice.record("full", "x", 0, {**self.report, "full_coverage": False, "open_exclusions": [{"case_id": "BEN-CLEAN-1007"}]}, reset_done=True, selected=5)
        self.assertFalse(r["is_evidence"])
        self.assertIn("BEN-CLEAN-1007", r["headline"])

    def test_the_record_carries_reset_done_and_the_selected_count(self) -> None:
        r = replay_twice.record("us", "x", 0, self.report, reset_done=True, selected=5)
        self.assertTrue(r["is_evidence"])
        self.assertEqual((r["reset_done"], r["selected"]), (True, 5))
        self.assertFalse(replay_twice.record("us", "x", 0, self.report, reset_done=False, selected=5)["is_evidence"])


if __name__ == "__main__":
    unittest.main()
    sys.exit(0)
