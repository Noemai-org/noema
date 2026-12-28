"""PCK-08 (AGENT-16, REQ-CAP-003; TRU-15, EXE-13): the finance pack's safety values are those of `status/PCK-08-proposed-values.md`. SYNTHETIC. A change of one is a decision of its owner, so it fails here and not only at the manifest's hash."""

import json
import unittest
from pathlib import Path

LIMITS = Path(__file__).resolve().parents[1] / "fintech" / "limits"
WRITES = {"fin.cap.reverse_failed_debit", "fin.cap.refund_unmatched_charge", "fin.cap.place_dispute_hold"}


def limits(name: str) -> dict:
    return json.loads((LIMITS / name).read_text(encoding="utf-8"))


class SafetyValues(unittest.TestCase):
    def test_an_approver_signed_in_at_most_five_minutes_ago_with_something_they_hold(self) -> None:
        evidence = limits("approval_evidence.json")
        self.assertEqual(evidence["max_age_seconds"], 300)
        self.assertEqual(evidence["max_age_seconds"] * 1000, limits("governed_write_limits.json")["approver_step_up_max_age_ms"], "one age, written in two files")
        self.assertEqual((evidence["allowed_amr"], evidence["possession_amr"], evidence["channel"]), (["otp", "hwk"], ["hwk"], "approver_app"))

    def test_each_money_write_has_one_automatic_brake_with_the_same_bounds(self) -> None:
        rules = limits("tripwires.json")["rules"]
        self.assertEqual(sorted(r["scope"]["key"] for r in rules), sorted(WRITES))
        for rule in rules:
            self.assertEqual((rule["scope"]["kind"], rule["signal"]), ("CAPABILITY", "STALE_VERSION_REJECTIONS"))
            self.assertEqual((rule["threshold"], rule["distinct_principals"], rule["window_ms"]), (5, 3, 600_000), rule["id"])

    def test_every_value_is_labelled_synthetic(self) -> None:
        for name in ("approval_evidence.json", "tripwires.json"):
            self.assertEqual(limits(name)["label"], "SYNTHETIC")


if __name__ == "__main__":
    unittest.main()
