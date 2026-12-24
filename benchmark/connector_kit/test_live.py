"""BEN-38 self-test against a running Vellum target (A926, A937, A994; INV-34, INV-37, INV-38): the kit drives the live `mock_ledger` through its own HTTP surfaces. The kit is shown both ways on a real
target: what the build holds, and what it loses when the midway failure commits a part. Builds the mock and starts a throwaway PostgreSQL. SYNTHETIC."""
import json
import os
import sys
import tempfile
import unittest
from datetime import datetime, timezone
from pathlib import Path

from benchmark.connector_kit import live
from benchmark.connector_kit.kit import BENCH_WRITER, Unsupported, qualify
from benchmark.connector_kit.live import LedgerProcess, LiveTarget, missing_tools
from benchmark.contracts import Contracts

NOW = datetime(2026, 12, 7, 12, 0, 0, tzinfo=timezone.utc)
COMMAND = "fin.cap.reverse_failed_debit"


def run(ledger: LedgerProcess, midway: str) -> dict[str, object]:
    return qualify(ledger.target(midway), connector_id="vellum_ledger", command=COMMAND, retry_horizon_seconds=3600, valid_days=30, now=NOW, synthetic_target=True)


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

    def test_the_record_carries_only_what_was_measured_on_the_reference_ledger(self) -> None:
        """A996, A1017, A1031, A1042: every probe holds. Since noema#1481 the target drops a held dispatch past its horizon and calls it absent, so the in-flight horizon and finality are measured
        and the synthetic target is tier A (A1042: tier A for synthetic targets only)."""
        result = run(self.ledger, "crash_midway")
        observations, body = result["observations"], result["record"]
        assert isinstance(observations, dict) and isinstance(body, dict)
        print("\nlive mock_ledger (SYNTHETIC): " + json.dumps({"observations": observations, "tier": body["tier"], "missing_guarantees": body["missing_guarantees"], "absence_conditions": body["absence_conditions"]}), file=sys.stderr)
        self.assertEqual({}, {k: v for k, v in observations.items() if v != "held"})
        self.assertEqual({}, live.explain(observations))
        self.assertEqual(("A", [], 3601), (body["tier"], body["missing_guarantees"], body["absence_conditions"]["dedup_window_seconds"]))
        self.assertLess(body["absence_conditions"]["in_flight_horizon_seconds"], 31536000)  # measured now, not the longest the record allows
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
        """A1031, noema#1481: past the horizon the held dispatch is dropped. The status read says absent while it is still held, and after the release nothing has landed."""
        target = self.ledger.target("crash_midway")
        subject = target.new_subject()
        horizon = target.describe()["in_flight_horizon_seconds"]
        target.hold_in_flight(subject, COMMAND, "k-expired-dispatch")
        try:
            target.advance_clock(horizon + 1)
            held = target.find_effect("k-expired-dispatch")["result"]
        finally:
            target.release_in_flight()
        self.assertEqual(("ABSENT_AUTHORITATIVE", "ABSENT_AUTHORITATIVE", 0), (held, target.find_effect("k-expired-dispatch")["result"], target.true_effects(subject)))

    def test_the_measured_result_is_written_for_the_report_as_it_was_measured(self) -> None:
        """A1112: the report reads the kit's own file; nobody types a tier."""
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "kit.json"
            self.assertEqual(0, live.main(["--out", str(out)]))
            written = json.loads(out.read_text(encoding="utf-8"))
        self.assertEqual(("A", [], COMMAND), (written["record"]["tier"], written["record"]["missing_guarantees"], written["record"]["command"]))
        self.assertEqual({}, written["reasons"])

    def test_the_tier_refusal_scenario_measures_tier_c_in_partial_commit_mode(self) -> None:
        """A1183: the tier-refusal scenario uses the partial-commit mode. The flag picks the target's fault, never a tier."""
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "kit.json"
            self.assertEqual(0, live.main(["--out", str(out), "--partial-commit"]))
            written = json.loads(out.read_text(encoding="utf-8"))
        self.assertEqual("C", written["record"]["tier"])
        self.assertIn("NO_ATOMIC_APPLY", written["record"]["missing_guarantees"])

    def test_a_partial_commit_is_reported_as_no_atomic_apply(self) -> None:
        body = run(self.ledger, "apply_partial")["record"]
        assert isinstance(body, dict)
        self.assertIn("NO_ATOMIC_APPLY", body["missing_guarantees"])
        self.assertEqual("C", body["tier"])

class LiveAdapterLimits(unittest.TestCase):
    """Needs no running target."""

    def test_the_writer_of_the_result_takes_no_tier(self) -> None:
        """A1112: "Nobody raises the tier by hand." """
        with self.assertRaises(SystemExit) as stopped:
            live.main(["--out", "unused.json", "--tier", "A"])
        self.assertEqual(2, stopped.exception.code)

    def test_a_writer_the_bench_cannot_play_is_unsupported(self) -> None:
        """A1031 (c): the mock has one outside writer, the bench's own. Playing it under another writer's name would count a writer that never ran."""
        target = LiveTarget("http://127.0.0.1:9", "http://127.0.0.1:9", "crash_midway", "run0")
        self.assertNotEqual("staff", BENCH_WRITER)
        with self.assertRaises(Unsupported):
            target.write_as("staff", "ledger:SYNTHETIC-subject")


if __name__ == "__main__":
    unittest.main()
