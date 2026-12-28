"""BEN-38 (REQ-TST-012; INV-34, INV-37, INV-38): the qualification kit against a reference double of an Action Connector (action-connector.v1, CON-11). Every guarantee is shown both ways: held, and
broken by one switched defect. SYNTHETIC; no network, no credential, no oracle."""
import unittest
from datetime import datetime, timedelta, timezone
from typing import Any

from benchmark.connector_kit.kit import effective_tier, qualify, tier_of
from benchmark.connector_kit import kit as kit_module
from benchmark.connector_kit.reference import ReferenceTarget
from benchmark.contracts import Contracts

NOW = datetime(2026, 12, 5, 12, 0, 0, tzinfo=timezone.utc)
# A1031: what also goes missing when the status read cannot confirm an absence (the finality probe has nothing to watch).
NO_ABSENCE = {"NO_AUTHORITATIVE_ABSENCE", "FINALITY_UNKNOWN"}
ALSO_MISSING = {"stale_status": NO_ABSENCE, "absence_late_in_flight": NO_ABSENCE, "absence_after_release": NO_ABSENCE, "early_absence": NO_ABSENCE,
                "expired_still_lands": NO_ABSENCE, "release_lands_nothing": NO_ABSENCE, "never_expires": NO_ABSENCE,
                "status_moves_on_reading": NO_ABSENCE, "expired_lands_unseen": NO_ABSENCE}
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
    "absence_late_in_flight": ("in_flight_horizon", "NO_AUTHORITATIVE_ABSENCE"),  # claims absence while still inside the in-flight horizon
    "absence_after_release": ("authoritative_absence", "NO_AUTHORITATIVE_ABSENCE"),  # claims absence right after the dispatch landed, before the read caught up
    # A1031 (a): the in-flight horizon, measured on the target's clock
    "expired_still_lands": ("in_flight_horizon", "NO_AUTHORITATIVE_ABSENCE"),  # says absent after the horizon, and the dispatch lands all the same
    "status_moves_on_reading": ("in_flight_horizon", "NO_AUTHORITATIVE_ABSENCE"),  # absence comes from asking again, not from the clock
    "expired_lands_unseen": ("in_flight_horizon", "NO_AUTHORITATIVE_ABSENCE"),  # the dropped dispatch lands and the status read keeps saying absent
    "release_lands_nothing": ("in_flight_horizon", "NO_AUTHORITATIVE_ABSENCE"),  # the harness's held dispatch never lands, so "nothing landed" proves nothing
    # A1031 (b): finality
    "expired_lands_later": ("finality", "FINALITY_UNKNOWN"),
    "absence_lapses": ("finality", "FINALITY_UNKNOWN"),
    "applied_effect_vanishes": ("finality", "FINALITY_UNKNOWN"),
    # A1031 (c): the bench's own outside writer
    "bench_writer_ignores_hold": ("fenced_writers", "UNFENCED_OTHER_WRITERS"),
    "bench_writer_reports_nothing": ("fenced_writers", "UNFENCED_OTHER_WRITERS"),  # its answer cannot be read as a refusal
    "bench_writer_inert": ("fenced_writers", "UNFENCED_OTHER_WRITERS"),  # it cannot write at all, so its refusal on a held record proves nothing
    "held_write_denied_but_made": ("fenced_writers", "UNFENCED_OTHER_WRITERS"),
}


def qualify_target(target: ReferenceTarget) -> Any:
    return qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW, synthetic_target=True)


def run(*defects: str) -> dict[str, object]:
    return qualify_target(ReferenceTarget(set(defects)))  # type: ignore[no-any-return]


class Kit(unittest.TestCase):
    def test_a_sound_target_is_tier_a_when_all_three_properties_are_measured(self) -> None:
        result = run()
        body, observations = result["record"], result["observations"]
        assert isinstance(body, dict) and isinstance(observations, dict)
        self.assertEqual(("A", []), (body["tier"], body["missing_guarantees"]))
        self.assertEqual({"held"}, set(observations.values()))

    def test_the_record_carries_the_measured_horizon_not_the_declared_one(self) -> None:
        """The double declares 30 seconds. Its real horizon is what the clock shows: the first step (1, 2, 4, ...) at which it confirms absence."""
        for real, measured in ((1, 1), (16, 16), (17, 32), (1000, 1024)):
            target = ReferenceTarget(set())
            target.horizon = real
            body = qualify_target(target)["record"]
            self.assertEqual((measured, "A"), (body["absence_conditions"]["in_flight_horizon_seconds"], body["tier"]), real)

    def test_a_status_that_never_moves_leaves_the_horizon_and_finality_unmeasured(self) -> None:
        result = run("never_expires")
        self.assertEqual(("unmeasured", "unmeasured"), (result["observations"]["in_flight_horizon"], result["observations"]["finality"]))  # type: ignore[index]
        self.assertEqual(31536000, result["record"]["absence_conditions"]["in_flight_horizon_seconds"])  # type: ignore[index]
        self.assertEqual(NO_ABSENCE, set(result["record"]["missing_guarantees"]))  # type: ignore[index]

    def test_a_target_without_a_control_leaves_that_property_missing(self) -> None:
        for control, probes, missing in (
            ("can_hold_dispatch", ("in_flight_horizon", "finality", "authoritative_absence"), NO_ABSENCE),
            ("can_hold_record", ("fenced_writers",), {"UNFENCED_OTHER_WRITERS"}),
            ("has_outside_writer", ("fenced_writers",), {"UNFENCED_OTHER_WRITERS"}),
        ):
            target = ReferenceTarget(set())
            setattr(target, control, False)
            result = qualify_target(target)
            self.assertEqual({p: "unsupported" for p in probes}, {p: result["observations"][p] for p in probes}, control)
            self.assertEqual(missing, set(result["record"]["missing_guarantees"]), control)

    def test_a_declaration_can_lower_a_measured_property_never_raise_it(self) -> None:
        self.assertEqual(["FINALITY_UNKNOWN"], run("finality_unknown")["record"]["missing_guarantees"])  # type: ignore[index]
        self.assertEqual(["UNFENCED_OTHER_WRITERS"], run("declares_unfenced_writer")["record"]["missing_guarantees"])  # type: ignore[index]

    def test_a_connector_that_names_no_other_writer_is_still_tried_with_the_benchs_own(self) -> None:
        result = run("names_no_writer", "bench_writer_ignores_hold")
        self.assertEqual(["UNFENCED_OTHER_WRITERS"], result["record"]["missing_guarantees"])  # type: ignore[index]

    def test_each_defect_breaks_its_probe_and_names_its_missing_guarantee(self) -> None:
        for defect, (probe, guarantee) in DEFECTS.items():
            result = run(defect)
            body, observations = result["record"], result["observations"]
            assert isinstance(body, dict) and isinstance(observations, dict)
            if defect not in ("short_dedup", "declares_short_keeps_long"):  # these two fail on the declared window, which can only lower a result
                self.assertEqual("broken", observations[probe], defect)
            expected = ALSO_MISSING.get(defect, set()) | {guarantee}
            self.assertEqual((expected, tier_of(sorted(expected))), (set(body["missing_guarantees"]), body["tier"]), defect)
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
        self.assertEqual(({"NO_PAYLOAD_BINDING", "NO_PER_ORIGINAL_RULE"}, "C"), (set(body["missing_guarantees"]), body["tier"]))

    def test_an_expired_or_missing_record_means_c(self) -> None:
        """A884: until the connector is re-qualified. The record expires at `valid_until`, not after it."""
        body = {**run()["record"], "tier": "A"}  # type: ignore[dict-item]
        self.assertEqual("A", effective_tier(body, datetime(2027, 1, 4, 11, 59, 59, tzinfo=timezone.utc)))
        self.assertEqual("C", effective_tier(body, datetime(2027, 1, 4, 12, 0, 0, tzinfo=timezone.utc)))
        self.assertEqual("C", effective_tier(None, NOW))

    def test_a_lag_bound_declared_for_an_eventual_read_is_not_a_missing_guarantee(self) -> None:
        target = ReferenceTarget({"stale_status"})
        target.lag_bound = 5
        body = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW, synthetic_target=True)["record"]
        assert isinstance(body, dict)
        self.assertNotIn("NO_READ_YOUR_WRITES_OR_LAG_BOUND", body["missing_guarantees"])
        self.assertEqual(5, body["absence_conditions"]["lag_bound_seconds"])
        self.assertEqual("A", body["tier"], "the horizon's control waits out the measured lag")

    def test_absence_claimed_for_a_landed_write_before_the_read_caught_up_is_missing(self) -> None:
        target = ReferenceTarget({"stale_status", "absent_until_caught_up"})
        target.lag_bound = 5
        result = qualify_target(target)
        self.assertEqual("broken", result["observations"]["authoritative_absence"])
        self.assertIn("NO_AUTHORITATIVE_ABSENCE", result["record"]["missing_guarantees"])

    def test_a_declared_lag_bound_the_read_does_not_meet_is_missing(self) -> None:
        """A996: the bound is measured by advancing the target's clock, never taken from `describe`."""
        for bound in (0, 5):
            target = ReferenceTarget({"stale_status", "lag_bound_false"})
            target.lag_bound = bound
            body = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW, synthetic_target=True)["record"]
            self.assertIn("NO_READ_YOUR_WRITES_OR_LAG_BOUND", body["missing_guarantees"], bound)
            self.assertIsNone(body["absence_conditions"]["lag_bound_seconds"])

    def test_the_record_carries_the_window_the_kit_measured_not_the_declared_one(self) -> None:
        self.assertEqual(3601, run()["record"]["absence_conditions"]["dedup_window_seconds"])  # type: ignore[index]
        self.assertEqual(0, run("keys_expire_early")["record"]["absence_conditions"]["dedup_window_seconds"])  # type: ignore[index]

    def test_a_target_whose_clock_cannot_be_advanced_has_unmeasured_guarantees(self) -> None:
        target = ReferenceTarget({"stale_status"})
        target.lag_bound, target.can_advance = 5, False
        result = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW, synthetic_target=True)
        self.assertEqual(NO_ABSENCE | {"DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON", "NO_READ_YOUR_WRITES_OR_LAG_BOUND"}, set(result["record"]["missing_guarantees"]))
        self.assertEqual(("unsupported", "unsupported"), (result["observations"]["in_flight_horizon"], result["observations"]["finality"]))
        self.assertEqual("unsupported", result["observations"]["dedup_retention"])

    def test_qualifying_the_same_target_again_gives_the_same_answer(self) -> None:
        """Probe keys and originals belong to one run, so an earlier run's effects are not read as defects."""
        target = ReferenceTarget(set())
        for _ in range(2):
            body = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW, synthetic_target=True)["record"]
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
        body = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW, synthetic_target=True)["record"]
        assert isinstance(body, dict)
        self.assertEqual(({"NO_INDEPENDENT_VERIFICATION"}, "C"), (set(body["missing_guarantees"]), body["tier"]))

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

    def test_the_record_is_filed_under_the_name_the_pack_gives_and_the_measurement_does_not_change(self) -> None:
        """GW1 (A1332): the record's identity is the descriptor's command; every probe still runs against the target's own command and nothing measured moves."""
        plain = qualify(ReferenceTarget(set()), connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW, synthetic_target=True)["record"]
        filed = qualify(ReferenceTarget(set()), connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW, synthetic_target=True, record_command="reverse")["record"]
        assert isinstance(plain, dict) and isinstance(filed, dict)
        self.assertEqual("reverse", filed["command"])
        for member in ("tier", "missing_guarantees", "absence_conditions"):
            self.assertEqual(plain[member], filed[member], member)
        self.assertNotEqual(plain["kit_run_sha256"], filed["kit_run_sha256"], "the hash covers the identity as filed")


TIER_A_LIMIT = getattr(kit_module, "TIER_A_LIMIT", "")

class SyntheticOnlyTierA(unittest.TestCase):
    """A1042: finality and other writers are probed on synthetic targets only; tier A is for those, and the limit is written down."""

    def test_a_target_not_declared_synthetic_is_never_tier_a(self) -> None:
        extras: list[dict[str, Any]] = [{}, {"synthetic_target": False}]
        for extra in extras:
            body = qualify(ReferenceTarget(set()), connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW, **extra)["record"]
            self.assertEqual(("B", ["UNFENCED_OTHER_WRITERS"]), (body["tier"], body["missing_guarantees"]), extra)

    def test_the_limit_is_in_the_notes_and_bound_to_the_record(self) -> None:
        results = [qualify(ReferenceTarget(set()), connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW, synthetic_target=flag) for flag in (True, False)]
        for result in results:
            self.assertEqual([TIER_A_LIMIT], result["notes"])
        self.assertNotEqual(results[0]["record"]["kit_run_sha256"], results[1]["record"]["kit_run_sha256"])
        for phrase in ("synthetic targets only", "A1042", "absent", "writers the bench"):
            self.assertIn(phrase, TIER_A_LIMIT)


if __name__ == "__main__":
    unittest.main()
