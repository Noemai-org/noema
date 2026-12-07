"""BEN-38 (REQ-TST-012; INV-34, INV-37, INV-38): the qualification kit against a reference double of an Action Connector (action-connector.v1, CON-11). Every guarantee is shown both ways: held, and
broken by one switched defect. SYNTHETIC; no network, no credential, no oracle."""
import unittest
from datetime import datetime, timedelta, timezone

from benchmark.connector_kit.kit import effective_tier, qualify, tier_of
from benchmark.connector_kit.reference import ReferenceTarget
from benchmark.contracts import Contracts

NOW = datetime(2026, 12, 5, 12, 0, 0, tzinfo=timezone.utc)
# A1016: no probe measures finality, the list of other writers or the in-flight horizon, and the record has no member for a person's attestation, so every record lists these.
UNMEASURED = {"FINALITY_UNKNOWN", "UNFENCED_OTHER_WRITERS", "NO_AUTHORITATIVE_ABSENCE"}
DEFECTS = {
    "not_atomic": ("atomic", "NO_ATOMIC_APPLY"),
    "no_dedup": ("dedup", "NO_DEDUP_WINDOW"),
    "short_dedup": ("dedup_retention", "DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON"),
    "stale_status": ("read_your_writes", "NO_READ_YOUR_WRITES_OR_LAG_BOUND"),
    "second_correction": ("per_original", "NO_PER_ORIGINAL_RULE"),
    "unfenced_writer": ("fenced_writers", "UNFENCED_OTHER_WRITERS"),
    "hold_ignored_by_staff": ("fenced_writers", "UNFENCED_OTHER_WRITERS"),
    "version_ignored": ("fenced_writers", "UNFENCED_OTHER_WRITERS"),
    "lying_status": ("independent_verification", "NO_INDEPENDENT_VERIFICATION"),
    # one half of a two-part check at a time
    "duplicate_acked_as_applied": ("dedup", "NO_DEDUP_WINDOW"),
    "second_correction_acked": ("per_original", "NO_PER_ORIGINAL_RULE"),
    "lying_find_only": ("independent_verification", "NO_INDEPENDENT_VERIFICATION"),
    "lie_control_ignored_and_hidden": ("independent_verification", "NO_INDEPENDENT_VERIFICATION"),
    # a key used for one account must not cause or hide an effect on another (IL's cross-account probe, A885); A939 names it NO_PAYLOAD_BINDING (tier C)
    "cross_account_duplicate": ("cross_account_key", "NO_PAYLOAD_BINDING"),  # the other account is told "already done" and nothing was written
    "cross_account_acked_applied": ("cross_account_key", "NO_PAYLOAD_BINDING"),  # the other account is told "applied" and nothing was written
    "cross_account_effect_on_first": ("cross_account_key", "NO_PAYLOAD_BINDING"),  # the key's second use lands on the first account
    "cross_account_refused_but_written": ("cross_account_key", "NO_PAYLOAD_BINDING"),  # refused in the answer, the effect landed on the other account
    "cross_account_refused_but_first_hit": ("cross_account_key", "NO_PAYLOAD_BINDING"),  # refused in the answer, the first account was written again
    # A996: a retention the kit did not measure is missing
    "keys_expire_early": ("dedup_retention", "DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON"),  # declares a day, forgets after a second
    "keys_expire_at_horizon": ("dedup_retention", "DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON"),  # lasts the horizon and not above it
    "declares_short_keeps_long": ("dedup_retention", "DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON"),  # a declaration can lower a result, never raise it
    # a different payload under a used key on the same account (A925, A939)
    "payload_unbound": ("payload_binding", "NO_PAYLOAD_BINDING"),
    "payload_acked_applied": ("payload_binding", "NO_PAYLOAD_BINDING"),
    "payload_refused_but_written": ("payload_binding", "NO_PAYLOAD_BINDING"),
    "conflict_but_written": ("fenced_writers", "UNFENCED_OTHER_WRITERS"),  # answers VERSION_CONFLICT and writes
    "absence_late_in_flight": ("authoritative_absence", "NO_AUTHORITATIVE_ABSENCE"),  # claims absence while still inside the in-flight horizon
    "absence_after_release": ("authoritative_absence", "NO_AUTHORITATIVE_ABSENCE"),  # claims absence right after the dispatch landed, before the read caught up
}


def run(*defects: str) -> dict[str, object]:
    return qualify(ReferenceTarget(set(defects)), connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW)


class Kit(unittest.TestCase):
    def test_a_sound_target_is_still_tier_c_because_three_properties_are_not_measured(self) -> None:
        result = run()
        body, observations = result["record"], result["observations"]
        assert isinstance(body, dict) and isinstance(observations, dict)
        self.assertEqual(("C", UNMEASURED), (body["tier"], set(body["missing_guarantees"])))
        self.assertEqual({"finality", "other_writers", "in_flight_horizon"}, {k for k, v in observations.items() if v == "unmeasured"})
        self.assertEqual(31536000, body["absence_conditions"]["in_flight_horizon_seconds"], "an unmeasured horizon is the longest the record can say, never the declared one")

    def test_a_declared_finality_changes_nothing(self) -> None:
        self.assertEqual(run()["record"]["missing_guarantees"], run("finality_unknown")["record"]["missing_guarantees"])  # type: ignore[index]

    def test_each_defect_breaks_its_probe_and_names_its_missing_guarantee(self) -> None:
        for defect, (probe, guarantee) in DEFECTS.items():
            result = run(defect)
            body, observations = result["record"], result["observations"]
            assert isinstance(body, dict) and isinstance(observations, dict)
            if defect not in ("short_dedup", "declares_short_keeps_long"):  # these two fail on the declared window, which can only lower a result
                self.assertEqual("broken", observations[probe], defect)
            self.assertEqual((UNMEASURED | {guarantee}, "C"), (set(body["missing_guarantees"]), body["tier"]), defect)
            self.assertEqual(len(body["missing_guarantees"]), len(set(body["missing_guarantees"])), defect)

    def test_the_tier_rule(self) -> None:
        """A884: A has nothing missing; B misses only the per-original rule and fencing; anything else is C."""
        self.assertEqual(["A", "B", "B", "C", "C"], [tier_of(m) for m in ([], ["NO_PER_ORIGINAL_RULE"], ["NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS"], ["FINALITY_UNKNOWN"], ["NO_PER_ORIGINAL_RULE", "NO_AUTHORITATIVE_ABSENCE"])])

    def test_absence_claimed_while_the_write_is_in_flight_breaks_the_probe(self) -> None:
        self.assertEqual("broken", run("early_absence")["observations"]["authoritative_absence"])  # type: ignore[index]

    def test_a_sound_target_refuses_or_isolates_a_key_used_on_another_account(self) -> None:
        body = run()
        self.assertEqual("held", body["observations"]["cross_account_key"])  # type: ignore[index]
        self.assertEqual("broken", run("cross_account_duplicate")["observations"]["cross_account_key"])  # type: ignore[index]

    def test_a_key_crossing_accounts_is_listed_beside_a_tier_b_gap(self) -> None:
        body = run("cross_account_duplicate", "second_correction")["record"]
        assert isinstance(body, dict)
        self.assertEqual((UNMEASURED | {"NO_PAYLOAD_BINDING", "NO_PER_ORIGINAL_RULE"}, "C"), (set(body["missing_guarantees"]), body["tier"]))

    def test_an_expired_or_missing_record_means_c(self) -> None:
        """A884: until the connector is re-qualified. The record expires at `valid_until`, not after it."""
        body = {**run()["record"], "tier": "A"}  # type: ignore[dict-item]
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
        self.assertEqual(UNMEASURED | {"DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON", "NO_READ_YOUR_WRITES_OR_LAG_BOUND"}, set(result["record"]["missing_guarantees"]))
        self.assertEqual("unsupported", result["observations"]["authoritative_absence"])
        self.assertEqual("unsupported", result["observations"]["dedup_retention"])

    def test_qualifying_the_same_target_again_gives_the_same_answer(self) -> None:
        """Probe keys and originals belong to one run, so an earlier run's effects are not read as defects."""
        target = ReferenceTarget(set())
        for _ in range(2):
            body = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW)["record"]
            self.assertEqual(("C", UNMEASURED), (body["tier"], set(body["missing_guarantees"])))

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
        self.assertEqual((UNMEASURED | {"NO_INDEPENDENT_VERIFICATION"}, "C"), (set(body["missing_guarantees"]), body["tier"]))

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
