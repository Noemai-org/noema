"""BEN-38 self-test against a running Vellum target (A926, A937, A994; INV-34, INV-37, INV-38): the kit drives the live `mock_ledger` through its own HTTP surfaces. The kit is shown both ways on a real
target: what the build holds, and what it loses when the midway failure commits a part. Builds the mock and starts a throwaway PostgreSQL. SYNTHETIC."""
import os
import unittest
from datetime import datetime, timezone

from benchmark.connector_kit.kit import qualify
from benchmark.connector_kit.live import LedgerProcess, missing_tools
from benchmark.contracts import Contracts

NOW = datetime(2026, 12, 7, 12, 0, 0, tzinfo=timezone.utc)
COMMAND = "fin.cap.reverse_failed_debit"


def run(ledger: LedgerProcess, midway: str) -> dict[str, object]:
    return qualify(ledger.target(midway), connector_id="vellum_ledger", command=COMMAND, retry_horizon_seconds=3600, valid_days=30, now=NOW)


class LiveLedger(unittest.TestCase):
    ledger: LedgerProcess

    @classmethod
    def setUpClass(cls) -> None:
        missing = missing_tools()
        if missing and not os.environ.get("GITHUB_ACTIONS"):
            raise unittest.SkipTest(f"not run: no {', '.join(missing)} here")
        if missing:
            raise RuntimeError(f"the live self-test must run in CI; missing: {', '.join(missing)}")
        cls.ledger = LedgerProcess()
        cls.addClassCleanup(cls.ledger.stop)
        cls.ledger.start()

    def test_every_probe_holds_on_the_reference_ledger(self) -> None:
        """A996, A1017: retention is measured on the target's advanced clock, and a dispute hold refuses the connector. A1016: what no probe measures is still missing, so the record is tier C."""
        result = run(self.ledger, "crash_midway")
        observations, body = result["observations"], result["record"]
        assert isinstance(observations, dict) and isinstance(body, dict)
        self.assertEqual({"finality": "unmeasured", "other_writers": "unmeasured", "in_flight_horizon": "unmeasured"}, {k: v for k, v in observations.items() if v != "held"})
        self.assertEqual(("C", ["FINALITY_UNKNOWN", "UNFENCED_OTHER_WRITERS", "NO_AUTHORITATIVE_ABSENCE"], 3601), (body["tier"], body["missing_guarantees"], body["absence_conditions"]["dedup_window_seconds"]))
        signed = {**body, "sig": {"key_id": "test-key", "algorithm": "HMAC-SHA256", "value": "0" * 64}}
        self.assertEqual([], [e for e in Contracts().errors("connector-qualification-record.v1", signed) if not e.startswith("sig")])

    def test_a_held_dispatch_is_not_absent_and_lands_when_released(self) -> None:
        target = self.ledger.target("crash_midway")
        subject = target.new_subject()
        target.hold_in_flight(subject, COMMAND, "k-held-dispatch")
        try:
            during = target.find_effect("k-held-dispatch")["result"]
        finally:
            target.release_in_flight()
        self.assertEqual(("NOT_YET_KNOWN", "FOUND"), (during, target.find_effect("k-held-dispatch")["result"]))

    def test_a_dispatch_past_the_horizon_on_the_targets_clock_never_lands(self) -> None:
        """A1031: what a horizon probe needs from the target. The kit has no such probe yet."""
        target = self.ledger.target("crash_midway")
        subject = target.new_subject()
        horizon = target.describe()["in_flight_horizon_seconds"]
        target.hold_in_flight(subject, COMMAND, "k-expired-dispatch")
        try:
            target.advance_clock(horizon + 1)
        finally:
            target.release_in_flight()
        self.assertEqual(("ABSENT_AUTHORITATIVE", 0), (target.find_effect("k-expired-dispatch")["result"], target.true_effects(subject)))

    def test_a_partial_commit_is_reported_as_no_atomic_apply(self) -> None:
        body = run(self.ledger, "apply_partial")["record"]
        assert isinstance(body, dict)
        self.assertIn("NO_ATOMIC_APPLY", body["missing_guarantees"])
        self.assertEqual("C", body["tier"])


if __name__ == "__main__":
    unittest.main()
