"""BEN-36 (A2323): the observer's faults planted against the real target. A throwaway `mock_ledger` and PostgreSQL (as benchmark/connector_kit/test_live.py); the observer reads the target's own
`GET /truth/v1/state`. Each fault is made on the real target and must turn the observer red; the same writes without the fault must pass. Runs in CI (skipped here without go and PostgreSQL). SYNTHETIC."""
import os
import unittest
import urllib.error
from typing import Any

from benchmark.connector_kit.live import BENCH, LedgerProcess, LiveTarget, missing_tools
from benchmark.governed import soak
from benchmark.governed.observer import ObserverError, TargetStateObserver
from benchmark.governed.test_observer import record

COMMAND = "fin.cap.reverse_failed_debit"
Json = dict[str, Any]


def reader(target: LiveTarget) -> Any:
    return lambda: target._call(target._bench, "GET", "/truth/v1/state", BENCH)


def need_tools() -> None:
    missing = missing_tools()
    if missing and not os.environ.get("GITHUB_ACTIONS"):
        raise unittest.SkipTest(f"not run: no {', '.join(missing)} here")
    if missing:
        raise RuntimeError(f"the live observer test must run in CI; missing: {', '.join(missing)}")


class LiveObserver(unittest.TestCase):
    ledger: LedgerProcess

    @classmethod
    def setUpClass(cls) -> None:
        need_tools()
        cls.ledger = LedgerProcess()
        cls.addClassCleanup(cls.ledger.stop)
        cls.ledger.start()

    def one_correction(self) -> tuple[LiveTarget, TargetStateObserver, str]:
        target = self.ledger.target("crash_midway")
        observer = TargetStateObserver(reader(target))
        observer.start()
        subject = target.new_subject()
        target.apply(subject, COMMAND, "k-live-1", target.read_state(subject)["version_token"], "orig-1")
        return target, observer, subject

    def test_a_real_effect_is_read_with_its_command_and_slot(self) -> None:  # green: the fault removed
        _, observer, _ = self.one_correction()
        gained = observer._gained()
        self.assertEqual([COMMAND], [e["command"] for e in gained])
        self.assertTrue(gained[0]["slot_key"])

    def test_an_empty_log_from_a_live_target_is_a_write_that_did_nothing_not_a_clean_one(self) -> None:  # planted: the Record says APPLIED, the real target holds nothing
        target = self.ledger.target("crash_midway")
        observer = TargetStateObserver(reader(target))
        observer.start()
        write = next(w for w in soak.writes(20261226, 400) if w.min_effects == 0 and w.max_effects == 1)
        self.assertTrue(soak._judge(write, observer(write, None, record()))[0])

    def test_an_effect_the_record_does_not_know_fails_the_write(self) -> None:  # planted: a real effect under a slot the Record never dispatched
        _, observer, _ = self.one_correction()
        write = next(w for w in soak.writes(20261226, 400) if w.min_effects == 0 and w.max_effects == 1)
        seen = observer(write, None, record())
        self.assertTrue(seen["foreign_effects"])
        self.assertTrue(soak._judge(write, seen)[0])

    def test_the_end_of_the_run_reads_a_write_nobody_judged(self) -> None:  # planted: a real effect after the last read
        target, observer, _ = self.one_correction()
        self.assertEqual(1, len(observer.finish()["late_effects"]))

    def test_a_stale_snapshot_that_lost_an_effect_is_refused(self) -> None:  # planted: the read is served from before the effect
        target, observer, _ = self.one_correction()
        observer._gained()
        observer.read_state = lambda: {"effects": []}
        with self.assertRaises(ObserverError):
            observer._gained()


class DownTarget(unittest.TestCase):
    def test_a_target_that_is_down_is_an_error_not_zero_effects(self) -> None:  # planted: the process is stopped
        need_tools()
        ledger = LedgerProcess()
        ledger.start()
        try:
            target = ledger.target("crash_midway")
            observer = TargetStateObserver(reader(target))
            observer.start()
        finally:
            ledger.stop()
        with self.assertRaises((OSError, urllib.error.URLError)):
            observer(next(iter(soak.writes(20261226, 1))), None, record())


if __name__ == "__main__":
    unittest.main()
