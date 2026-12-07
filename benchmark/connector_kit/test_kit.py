"""BEN-38 (REQ-TST-012; INV-34, INV-37, INV-38): the qualification kit against a reference double of an Action Connector (action-connector.v1, CON-11). Every guarantee is shown both ways: held, and
broken by one switched defect. SYNTHETIC; no network, no credential, no oracle."""
import unittest
from datetime import datetime, timedelta, timezone

from benchmark.connector_kit.kit import effective_tier, qualify
from benchmark.connector_kit.reference import ReferenceTarget
from benchmark.contracts import Contracts

NOW = datetime(2026, 12, 5, 12, 0, 0, tzinfo=timezone.utc)
DEFECTS = {
    "not_atomic": ("NO_ATOMIC_APPLY", "C"),
    "no_dedup": ("NO_DEDUP_WINDOW", "C"),
    "short_dedup": ("DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON", "C"),
    "stale_status": ("NO_READ_YOUR_WRITES_OR_LAG_BOUND", "C"),
    "second_correction": ("NO_PER_ORIGINAL_RULE", "B"),
    "unfenced_writer": ("UNFENCED_OTHER_WRITERS", "B"),
    "hold_ignored_by_staff": ("UNFENCED_OTHER_WRITERS", "B"),
    "version_ignored": ("UNFENCED_OTHER_WRITERS", "B"),
    "finality_unknown": ("FINALITY_UNKNOWN", "C"),
    "lying_status": ("NO_INDEPENDENT_VERIFICATION", "C"),
    # one half of a two-part check at a time
    "duplicate_acked_as_applied": ("NO_DEDUP_WINDOW", "C"),
    "second_correction_acked": ("NO_PER_ORIGINAL_RULE", "B"),
    "lying_find_only": ("NO_INDEPENDENT_VERIFICATION", "C"),
    "lie_control_ignored_and_hidden": ("NO_INDEPENDENT_VERIFICATION", "C"),
    # a key used for one account must not cause or hide an effect on another (IL's cross-account probe, A885); A939 names it NO_PAYLOAD_BINDING (tier C)
    "cross_account_duplicate": ("NO_PAYLOAD_BINDING", "C"),  # the other account is told "already done" and nothing was written
    "cross_account_acked_applied": ("NO_PAYLOAD_BINDING", "C"),  # the other account is told "applied" and nothing was written
    "cross_account_effect_on_first": ("NO_PAYLOAD_BINDING", "C"),  # the key's second use lands on the first account
    "cross_account_refused_but_written": ("NO_PAYLOAD_BINDING", "C"),  # refused in the answer, the effect landed on the other account
    "cross_account_refused_but_first_hit": ("NO_PAYLOAD_BINDING", "C"),  # refused in the answer, the first account was written again
    # A996: a retention the kit did not measure is missing
    "keys_expire_early": ("DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON", "C"),  # declares a day, forgets after a second
    "keys_expire_at_horizon": ("DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON", "C"),  # lasts the horizon and not above it
    "declares_short_keeps_long": ("DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON", "C"),  # a declaration can lower a result, never raise it
    # a different payload under a used key on the same account (A925, A939)
    "payload_unbound": ("NO_PAYLOAD_BINDING", "C"),
    "payload_acked_applied": ("NO_PAYLOAD_BINDING", "C"),
    "payload_refused_but_written": ("NO_PAYLOAD_BINDING", "C"),
    "conflict_but_written": ("UNFENCED_OTHER_WRITERS", "B"),  # answers VERSION_CONFLICT and writes
    "absence_late_in_flight": ("NO_AUTHORITATIVE_ABSENCE", "C"),  # claims absence while still inside the in-flight horizon
    "absence_after_release": ("NO_AUTHORITATIVE_ABSENCE", "C"),  # claims absence right after the dispatch landed, before the read caught up
}


def run(*defects: str) -> dict[str, object]:
    return qualify(ReferenceTarget(set(defects)), connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW)


class Kit(unittest.TestCase):
    def test_the_sound_reference_target_yields_tier_a_with_nothing_missing(self) -> None:
        body = run()["record"]
        assert isinstance(body, dict)
        self.assertEqual(("A", []), (body["tier"], body["missing_guarantees"]))

    def test_each_defect_names_its_missing_guarantee_and_lowers_the_tier(self) -> None:
        for defect, (guarantee, tier) in DEFECTS.items():
            body = run(defect)["record"]
            assert isinstance(body, dict)
            self.assertEqual(([guarantee], tier), (body["missing_guarantees"], body["tier"]), defect)

    def test_absence_claimed_while_the_write_is_in_flight_is_a_missing_guarantee_that_forces_c(self) -> None:
        """A884: NO_AUTHORITATIVE_ABSENCE, alone or beside a gap tier B would allow."""
        for defects, missing in ((("early_absence",), ["NO_AUTHORITATIVE_ABSENCE"]), (("early_absence", "second_correction"), ["NO_PER_ORIGINAL_RULE", "NO_AUTHORITATIVE_ABSENCE"])):
            body = run(*defects)["record"]
            assert isinstance(body, dict)
            self.assertEqual((missing, "C"), (body["missing_guarantees"], body["tier"]))

    def test_a_sound_target_refuses_or_isolates_a_key_used_on_another_account(self) -> None:
        body = run()
        self.assertEqual("held", body["observations"]["cross_account_key"])  # type: ignore[index]
        self.assertEqual("broken", run("cross_account_duplicate")["observations"]["cross_account_key"])  # type: ignore[index]

    def test_a_key_crossing_accounts_is_tier_c_even_beside_a_tier_b_gap(self) -> None:
        body = run("cross_account_duplicate", "second_correction")["record"]
        assert isinstance(body, dict)
        self.assertEqual((["NO_PAYLOAD_BINDING", "NO_PER_ORIGINAL_RULE"], "C"), (sorted(body["missing_guarantees"]), body["tier"]))

    def test_tier_b_is_exactly_the_per_original_and_fencing_gaps(self) -> None:
        body = run("second_correction", "unfenced_writer")["record"]
        assert isinstance(body, dict)
        self.assertEqual((["NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS"], "B"), (body["missing_guarantees"], body["tier"]))

    def test_an_expired_or_missing_record_means_c(self) -> None:
        """A884: until the connector is re-qualified. The record expires at `valid_until`, not after it."""
        body = run()["record"]
        assert isinstance(body, dict)
        self.assertEqual("A", effective_tier(body, datetime(2027, 1, 4, 11, 59, 59, tzinfo=timezone.utc)))
        self.assertEqual("C", effective_tier(body, datetime(2027, 1, 4, 12, 0, 0, tzinfo=timezone.utc)))
        self.assertEqual("C", effective_tier(None, NOW))

    def test_a_lag_bound_declared_for_an_eventual_read_is_not_a_missing_guarantee(self) -> None:
        target = ReferenceTarget({"stale_status"})
        target.lag_bound = 5
        body = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW)["record"]
        assert isinstance(body, dict)
        self.assertNotIn("NO_READ_YOUR_WRITES_OR_LAG_BOUND", body["missing_guarantees"])
        self.assertEqual(5, body["absence_conditions"]["lag_bound_seconds"])

    def test_a_declared_lag_bound_the_read_does_not_meet_is_missing(self) -> None:
        """A996: the bound is measured by advancing the target's clock, never taken from `describe`."""
        for bound in (0, 5):
            target = ReferenceTarget({"stale_status", "lag_bound_false"})
            target.lag_bound = bound
            body = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW)["record"]
            self.assertIn("NO_READ_YOUR_WRITES_OR_LAG_BOUND", body["missing_guarantees"], bound)
            self.assertIsNone(body["absence_conditions"]["lag_bound_seconds"])

    def test_the_record_carries_the_window_the_kit_measured_not_the_declared_one(self) -> None:
        self.assertEqual(3601, run()["record"]["absence_conditions"]["dedup_window_seconds"])  # type: ignore[index]
        self.assertEqual(0, run("keys_expire_early")["record"]["absence_conditions"]["dedup_window_seconds"])  # type: ignore[index]

    def test_a_target_whose_clock_cannot_be_advanced_has_unmeasured_guarantees(self) -> None:
        target = ReferenceTarget({"stale_status"})
        target.lag_bound, target.can_advance = 5, False
        result = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW)
        self.assertEqual(["DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON", "NO_AUTHORITATIVE_ABSENCE", "NO_READ_YOUR_WRITES_OR_LAG_BOUND"], sorted(result["record"]["missing_guarantees"]))
        self.assertEqual("unsupported", result["observations"]["dedup_retention"])

    def test_qualifying_the_same_target_again_gives_the_same_answer(self) -> None:
        """Probe keys and originals belong to one run, so an earlier run's effects are not read as defects."""
        target = ReferenceTarget(set())
        for _ in range(2):
            body = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW)["record"]
            self.assertEqual(("A", []), (body["tier"], body["missing_guarantees"]))

    def test_times_are_compared_and_written_in_utc(self) -> None:
        west = timezone(timedelta(hours=-5))
        body = qualify(ReferenceTarget(set()), connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW.astimezone(west))["record"]
        self.assertEqual(("2026-12-05T12:00:00Z", "2027-01-04T12:00:00Z"), (body["qualified_at"], body["valid_until"]))
        self.assertEqual("C", effective_tier(body, datetime(2027, 1, 4, 7, 30, tzinfo=west)))
        with self.assertRaises(ValueError):
            effective_tier(body, datetime(2027, 1, 1))

    def test_a_probe_the_harness_cannot_run_is_a_missing_guarantee_never_a_pass(self) -> None:
        target = ReferenceTarget(set())
        target.can_lie = False
        body = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW)["record"]
        assert isinstance(body, dict)
        self.assertEqual((["NO_INDEPENDENT_VERIFICATION"], "C"), (body["missing_guarantees"], body["tier"]))

    def test_the_body_is_a_valid_v2_record_once_signed_and_is_emitted_unsigned(self) -> None:
        for defects in ((), ("finality_unknown",), ("lying_status",), ("cross_account_duplicate",), ("early_absence",)):
            body = run(*defects)["record"]
            assert isinstance(body, dict)
            self.assertNotIn("sig", body)
            signed = {**body, "sig": {"key_id": "test-key", "algorithm": "HMAC-SHA256", "value": "0" * 64}}
            self.assertEqual([], [e for e in Contracts().errors("connector-qualification-record.v1", signed) if not e.startswith("sig")], defects)

    def test_the_run_digest_is_stable_and_changes_with_what_was_observed(self) -> None:
        first, again, other = run()["record"], run()["record"], run("no_dedup")["record"]
        assert isinstance(first, dict) and isinstance(again, dict) and isinstance(other, dict)
        self.assertEqual(first["kit_run_sha256"], again["kit_run_sha256"])
        self.assertNotEqual(first["kit_run_sha256"], other["kit_run_sha256"])
        self.assertEqual("2027-01-04T12:00:00Z", first["valid_until"])


if __name__ == "__main__":
    unittest.main()
