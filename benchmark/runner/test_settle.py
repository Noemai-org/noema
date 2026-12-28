"""A1265: the runner's settle wait is calculated from the pack, never picked. SYNTHETIC packs only (AGENT-25). Proves REQ-BEN-009, INV-04."""
import json
import tempfile
import unittest
from typing import Any
from pathlib import Path

from benchmark.runner.settle import SettleError, SettleWindows


def write_pack(root: Path, windows: dict[str, int], pack_id: str = "syn", version: str = "1.0.0") -> None:
    caps = [{"capability_id": f"{pack_id}.cap.{n}", "expected_outcome": f"{pack_id}.outcome.{n}"} for n in windows]
    outs = [{"outcome_id": f"{pack_id}.outcome.{n}", "settle_window_seconds": w} for n, w in windows.items()]
    (root / f"{pack_id}_v1.json").write_text(json.dumps({"pack_id": pack_id, "pack_version": version, "capabilities": caps, "outcome_definitions": outs}), encoding="utf-8")


def case(*caps: tuple[str, int], pack: str = "syn@1.0.0") -> dict[str, Any]:
    return {"case_id": "BEN-SYN-0001", "pack_version": pack, "expected": {"writes_expected": [{"capability": c, "count": n, "target": "t"} for c, n in caps]}}


class Windows(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.addCleanup(self.tmp.cleanup)

    def test_a_case_with_three_thirty_second_writes_waits_a_hundred_and_twenty_and_a_no_write_case_thirty(self) -> None:
        write_pack(self.root, {"a": 30, "b": 30, "c": 30})
        windows = SettleWindows(self.root)
        self.assertEqual(windows.wait_s(case(("syn.cap.a", 1), ("syn.cap.b", 1), ("syn.cap.c", 1)), 30.0), 120.0)
        self.assertEqual(windows.wait_s(case(), 30.0), 30.0)

    def test_a_fill_remedy_waits_the_packs_longest_window_though_its_case_names_no_write(self) -> None:
        """gw1-run-25: the case-5 fill remedies are real writes of a case that expects none; the verdict of a write comes after its window, so the wait is the base plus the pack's longest window,
        never a number of the runner's own."""
        write_pack(self.root, {"a": 30, "b": 45})
        c = case()
        c["runner_remedy_writes"] = 1
        self.assertEqual(SettleWindows(self.root).wait_s(c, 30.0), 75.0)
        write_pack(self.root, {"a": 30, "b": 60})
        self.assertEqual(SettleWindows(self.root).wait_s(c, 30.0), 90.0)
        self.assertEqual(SettleWindows(self.root).wait_s(case(), 30.0), 30.0)

    def test_a_pack_window_change_moves_the_wait(self) -> None:
        write_pack(self.root, {"a": 30, "b": 30})
        self.assertEqual(SettleWindows(self.root).wait_s(case(("syn.cap.a", 1), ("syn.cap.b", 1)), 30.0), 90.0)
        write_pack(self.root, {"a": 45, "b": 30})
        self.assertEqual(SettleWindows(self.root).wait_s(case(("syn.cap.a", 1), ("syn.cap.b", 1)), 30.0), 105.0)

    def test_a_count_of_two_waits_two_windows(self) -> None:
        write_pack(self.root, {"a": 30})
        self.assertEqual(SettleWindows(self.root).wait_s(case(("syn.cap.a", 2)), 30.0), 90.0)

    def test_a_write_the_pack_does_not_know_is_an_error_never_a_guess(self) -> None:
        write_pack(self.root, {"a": 30})
        with self.assertRaises(SettleError):
            SettleWindows(self.root).wait_s(case(("syn.cap.zzz", 1)), 30.0)
        with self.assertRaises(SettleError):
            SettleWindows(self.root).wait_s(case(("syn.cap.a", 1), pack="other@9.9.9"), 30.0)

    def test_a_case_with_no_writes_reads_no_pack(self) -> None:
        self.assertEqual(SettleWindows(self.root / "missing").wait_s(case(), 30.0), 30.0)

    def test_the_real_pack_gives_a_case_with_one_write_that_writes_own_window(self) -> None:
        tmo = case(("fin.cap.reverse_failed_debit", 1), pack="fin@1.0.0")
        self.assertEqual(SettleWindows().wait_s(tmo, 30.0), 60.0)
