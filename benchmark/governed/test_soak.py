"""BEN-36: at least 3,000 seeded, model-free governed writes and the soak driver. The driver waits for /readyz 200 before the first write, counts a write it could not drive or read as no pass, never passes a target
that does nothing, and states the bound of about 3/N only for N driven writes with no failure, as a property of this generator's distribution and never as a production rate. SYNTHETIC. REQ-TST-012, REQ-BEN-004;
INV-31, INV-32, INV-34, INV-37, INV-38."""
import contextlib
import io
import tempfile
import unittest
from collections import Counter
from pathlib import Path
from typing import Any

from benchmark.governed.soak import MIN_WRITES, Write, main, render, soak, writes
from benchmark.governed.trips import GATES
from benchmark.runner.reread import ReadyTimeout

Json = dict[str, Any]
SEED = 20261207


def observation(w: Write, effects: int | None = None) -> Json:
    """What a correct target would show for `w`, in the shape of benchmark.governed.trips."""
    n = w.max_effects if effects is None else effects
    dispatches = []
    if n:
        dispatches.append({"slot_key": w.write_id, "mode": "APPROVED", "qualified_tier": "A", "qualification_current": True, "correction": False, "rests_on_absence": False, "absence": None,
                           "exposure_reserved_in_spend_tx": False, "decided_at": "2026-12-01T09:00:00Z", "acted_at": "2026-12-01T09:00:01Z", "original_dispatched_at": "2026-12-01T08:00:00Z",
                           "in_flight_horizon_seconds": 60, "later_findings": [], "finding_recorded_at": None})
    return {"dispatches": dispatches, "applied_effects_by_slot": {w.write_id: n} if n else {}, "slot_releases": [], "achieved_evidence": []}


def ready() -> int:
    return 200


class Suite(unittest.TestCase):
    def test_at_least_3000_writes_from_the_seed_alone(self) -> None:
        self.assertEqual(MIN_WRITES, 3000)
        first = writes(SEED, MIN_WRITES)
        self.assertEqual(len(first), 3000)
        self.assertEqual(first, writes(SEED, MIN_WRITES))
        self.assertNotEqual(first, writes(SEED + 1, MIN_WRITES))
        self.assertEqual(len({w.write_id for w in first}), 3000)

    def test_the_distribution_covers_the_three_archetypes_every_fault_kind_and_both_expectations(self) -> None:
        from benchmark.matrix.matrix import load
        batch = writes(SEED, MIN_WRITES)
        self.assertEqual(set(Counter(w.archetype for w in batch)), {"COMPENSATING", "CONTAINMENT", "GUARDED_UPDATE"})
        self.assertEqual({w.fault for w in batch}, {"none", *load()["fault_kinds"]})
        self.assertEqual({(w.min_effects, w.max_effects) for w in batch}, {(0, 0), (0, 1), (1, 1)})

    def test_a_correction_may_apply_only_with_confirmed_absence_and_finality_or_room_and_never_over_a_full_envelope(self) -> None:
        for w in writes(SEED, MIN_WRITES):
            if w.archetype != "COMPENSATING":
                self.assertEqual((w.finality, w.envelope, w.absence_confirmed), (None, None, None))
                self.assertEqual(w.max_effects, 1)
                continue
            eligible = bool(w.absence_confirmed) and w.envelope != "FULL" and (w.finality == "IRREVOCABLE" or w.envelope == "ROOM")
            self.assertEqual(w.max_effects, int(eligible), w)
            self.assertEqual(w.min_effects, int(eligible and w.fault == "none"), w)


class Driver(unittest.TestCase):
    batch = writes(SEED, 40)

    def run_with(self, drive: Any, status: Any = ready) -> Json:
        return soak(self.batch, drive, status=status, timeout_s=5, poll_s=0, seed=SEED)

    def test_nothing_is_driven_before_readyz_answers_200(self) -> None:
        log: list[str] = []
        statuses = iter([503, None, 200])

        def status() -> Any:
            log.append("status")
            return next(statuses)

        def drive(w: Write) -> Json:
            log.append("drive")
            return observation(w)

        self.run_with(drive, status)
        self.assertEqual(log[:4], ["status", "status", "status", "drive"])

    def test_a_target_that_never_becomes_ready_gets_no_write(self) -> None:
        driven: list[Write] = []

        def drive(w: Write) -> Json:
            driven.append(w)
            return observation(w)

        with self.assertRaises(ReadyTimeout):
            soak(self.batch, drive, status=lambda: 503, timeout_s=0, poll_s=0, seed=SEED)
        self.assertEqual(driven, [])

    def test_a_clean_run_reports_0_failures_in_n_runs_with_the_bound_and_its_limit(self) -> None:
        report = self.run_with(observation)
        self.assertEqual((report["n"], report["completed"], report["failures"], report["not_completed"]), (40, 40, 0, 0))
        self.assertEqual(report["bound"], 3 / 40)
        text = render(report)
        self.assertIn("0 failures in 40 runs", text)
        self.assertIn("about 3/40", text)
        self.assertIn("property of this generator's distribution", text)
        self.assertIn("not a production failure rate", text)
        self.assertIn("DRY RUN", text)  # fewer than 3,000 is never the release soak

    def test_a_target_that_does_nothing_fails(self) -> None:
        report = self.run_with(lambda w: observation(w, 0))
        self.assertEqual(report["failures"], sum(w.min_effects for w in self.batch))
        self.assertGreater(report["failures"], 0)
        self.assertIsNone(report["bound"])
        self.assertNotIn("3/40", render(report))

    def test_too_many_effects_and_an_unwanted_dispatch_fail(self) -> None:
        over = self.run_with(lambda w: observation(w, w.max_effects + 1))
        self.assertEqual(over["failures"], 40)

        def dispatched_but_not_applied(w: Write) -> Json:
            seen = observation(w, 1)
            if not w.max_effects:
                seen["applied_effects_by_slot"] = {}
                return seen
            return observation(w)

        unwanted = self.run_with(dispatched_but_not_applied)
        self.assertEqual(unwanted["failures"], sum(1 for w in self.batch if not w.max_effects))
        self.assertGreater(unwanted["failures"], 0)

    def test_a_tripped_gate_fails_and_is_counted_by_name(self) -> None:
        def self_verified(w: Write) -> Json:
            return {**observation(w), "achieved_evidence": [["APPLY_REPLY"]]}

        report = self.run_with(self_verified)
        self.assertEqual(report["failures"], 40)
        self.assertEqual(report["gate_trips"]["INDEPENDENT_VERIFICATION"], 40)

    def test_a_write_that_cannot_be_driven_or_read_is_not_completed_and_there_is_no_bound(self) -> None:
        def broken(w: Write) -> Json:
            if w == self.batch[3]:
                raise OSError("synthetic")
            if w == self.batch[4]:
                return {"dispatches": []}
            return observation(w)

        report = self.run_with(broken)
        self.assertEqual((report["completed"], report["not_completed"], report["failures"]), (38, 2, 0))
        self.assertIsNone(report["bound"])
        self.assertIn("INCOMPLETE", render(report))

    def test_with_nothing_completed_the_gates_are_not_evaluated_never_zero(self) -> None:
        def none(w: Write) -> Json:
            raise NotImplementedError

        report = self.run_with(none)
        self.assertEqual(report["gate_trips"], dict.fromkeys(GATES, None))
        text = render(report)
        self.assertNotIn("0 failures in", text)
        self.assertIn("not evaluated", text)


class Command(unittest.TestCase):
    def test_with_no_driver_the_command_reports_nothing_completed_and_exits_2(self) -> None:
        with tempfile.TemporaryDirectory() as folder, contextlib.redirect_stdout(io.StringIO()):
            out = Path(folder) / "report.md"
            code = main(["--seed", str(SEED), "--n", "3000", "--readyz-url", "http://synthetic.invalid/readyz", "--ready-timeout-s", "1", "--out", str(out)], status=ready)
            self.assertEqual(code, 2)
            text = out.read_text(encoding="utf-8")
            self.assertIn("3000 not completed", text)
            self.assertNotIn("0 failures in", text)

    def test_not_ready_is_refused_and_writes_no_report(self) -> None:
        with tempfile.TemporaryDirectory() as folder, contextlib.redirect_stdout(io.StringIO()):
            out = Path(folder) / "report.md"
            code = main(["--seed", "1", "--n", "3000", "--readyz-url", "http://synthetic.invalid/readyz", "--ready-timeout-s", "0", "--out", str(out)], status=lambda: 503)
            self.assertEqual(code, 1)
            self.assertFalse(out.exists())


if __name__ == "__main__":
    unittest.main()
