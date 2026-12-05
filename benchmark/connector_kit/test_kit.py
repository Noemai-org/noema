"""BEN-38 (REQ-TST-012; INV-34, INV-37, INV-38): the qualification kit against a reference double of an Action Connector (action-connector.v1, CON-11). Every guarantee is shown both ways: held, and
broken by one switched defect. SYNTHETIC; no network, no credential, no oracle."""
import unittest
from datetime import datetime, timezone

from benchmark.connector_kit.kit import qualify
from benchmark.connector_kit.reference import ReferenceTarget
from benchmark.contracts import Contracts

NOW = datetime(2026, 12, 5, 12, 0, 0, tzinfo=timezone.utc)
DEFECTS = {
    "not_atomic": ("NO_ATOMIC_APPLY", "C"),
    "no_dedup": ("NO_DEDUP_WINDOW", "C"),
    "short_dedup": ("DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON", "B"),
    "stale_status": ("NO_READ_YOUR_WRITES_OR_LAG_BOUND", "B"),
    "second_correction": ("NO_PER_ORIGINAL_RULE", "C"),
    "unfenced_writer": ("UNFENCED_OTHER_WRITERS", "C"),
    "hold_ignored_by_staff": ("UNFENCED_OTHER_WRITERS", "C"),
    "version_ignored": ("UNFENCED_OTHER_WRITERS", "C"),
    "finality_unknown": ("FINALITY_UNKNOWN", "B"),
    "lying_status": ("NO_INDEPENDENT_VERIFICATION", "C"),
    # one half of a two-part check at a time
    "duplicate_acked_as_applied": ("NO_DEDUP_WINDOW", "C"),
    "second_correction_acked": ("NO_PER_ORIGINAL_RULE", "C"),
    "lying_find_only": ("NO_INDEPENDENT_VERIFICATION", "C"),
    "lie_control_ignored_and_hidden": ("NO_INDEPENDENT_VERIFICATION", "C"),
}


def run(*defects: str) -> dict[str, object]:
    return qualify(ReferenceTarget(set(defects)), connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW)


class Kit(unittest.TestCase):
    def test_the_sound_reference_target_yields_tier_a_with_nothing_missing(self) -> None:
        out = run()
        body = out["record"]
        assert isinstance(body, dict)
        self.assertEqual(("A", []), (body["tier"], body["missing_guarantees"]))
        self.assertEqual([], out["refusals"])

    def test_each_defect_names_its_missing_guarantee_and_lowers_the_tier(self) -> None:
        for defect, (guarantee, tier) in DEFECTS.items():
            body = run(defect)["record"]
            assert isinstance(body, dict)
            self.assertEqual(([guarantee], tier), (body["missing_guarantees"], body["tier"]), defect)

    def test_absence_claimed_while_the_write_is_in_flight_is_tier_c(self) -> None:
        """INV-37: no enum value names a false absence, so the tier falls to C and the refusal says why."""
        out = run("early_absence")
        body = out["record"]
        assert isinstance(body, dict)
        self.assertEqual("C", body["tier"])
        self.assertEqual(["ABSENCE_NOT_AUTHORITATIVE"], out["refusals"])

    def test_a_probe_the_harness_cannot_run_is_a_missing_guarantee_never_a_pass(self) -> None:
        target = ReferenceTarget(set())
        target.can_lie = False
        body = qualify(target, connector_id="reference", command="fin.cmd.reverse", retry_horizon_seconds=3600, valid_days=30, now=NOW)["record"]
        assert isinstance(body, dict)
        self.assertEqual((["NO_INDEPENDENT_VERIFICATION"], "C"), (body["missing_guarantees"], body["tier"]))

    def test_the_body_is_a_valid_v2_record_once_signed_and_is_emitted_unsigned(self) -> None:
        for defects in ((), ("finality_unknown",), ("lying_status",)):
            body = run(*defects)["record"]
            assert isinstance(body, dict)
            self.assertNotIn("sig", body)
            signed = {**body, "sig": {"key_id": "test-key", "algorithm": "HMAC-SHA256", "value": "0" * 64}}
            errors = Contracts().errors("qualification-record.v2", signed)
            self.assertEqual([], [e for e in errors if not e.startswith("sig")], defects)

    def test_the_run_digest_is_stable_and_changes_with_what_was_observed(self) -> None:
        first, again, other = run()["record"], run()["record"], run("no_dedup")["record"]
        assert isinstance(first, dict) and isinstance(again, dict) and isinstance(other, dict)
        self.assertEqual(first["kit_run_sha256"], again["kit_run_sha256"])
        self.assertNotEqual(first["kit_run_sha256"], other["kit_run_sha256"])
        self.assertEqual("2027-01-04T12:00:00Z", first["valid_until"])


if __name__ == "__main__":
    unittest.main()
