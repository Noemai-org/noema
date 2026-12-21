"""A1615 (INV-34, A1312): `LiveTarget.true_effects` leaves out the harness's own hold, by its exact idempotency key, never by command type. The hold's own precondition (`place_hold`, key `hold-<subject>`) was counted
as an effect of the command when the command under test is the hold, so the kit's `_fenced` probe (a held record must show no effect of the connector's command) could not pass. Needs no running target. SYNTHETIC."""
import unittest
from typing import Any

from benchmark.connector_kit.live import LiveTarget

Json = dict[str, Any]
HOLD = "fin.cap.place_dispute_hold"
REVERSE = "fin.cap.reverse_failed_debit"
SUBJECT = "fin.transaction:TX1"
RECORD = {"kind": "DEBIT", "amount_minor": 100, "_version": "1"}


class FakeTruth(LiveTarget):
    """A target whose truth is whatever the test says; nothing else of `LiveTarget` is replaced."""

    def __init__(self, command: str, effects: list[Json], now: Json | None = None) -> None:
        super().__init__("runtime", "bench", "crash_midway", "run1", command)
        self._fresh[SUBJECT] = dict(RECORD)
        self._truth_doc = {"records": {"TX1": now if now is not None else dict(RECORD)}, "effects": effects}

    def _call(self, base: str, method: str, path: str, token: str, body: Json | None = None) -> Json:
        return self._truth_doc

    def effect(self, command: str, key: str) -> Json:
        return {"subject": "TX1", "command": command, "idempotency_key": key}


class HarnessHoldIsNotAnEffect(unittest.TestCase):
    def test_the_harness_hold_is_not_counted_when_the_hold_is_the_command_under_test(self) -> None:
        t = FakeTruth(HOLD, [])
        t._truth_doc["effects"] = [t.effect(HOLD, t._key(f"hold-{SUBJECT}"))]
        self.assertEqual(t.true_effects(SUBJECT), 0)

    def test_a_hold_the_connector_applied_is_counted(self) -> None:
        t = FakeTruth(HOLD, [])
        t._truth_doc["effects"] = [t.effect(HOLD, t._key("k-one"))]
        self.assertEqual(t.true_effects(SUBJECT), 1)

    def test_a_hold_applied_on_an_already_held_record_is_counted_so_fenced_still_fails(self) -> None:
        """Hand mutant (a): the target applies the hold command on the held record, so the effect count is not 0 and `_fenced` (`== 0`) fails."""
        t = FakeTruth(HOLD, [])
        t._truth_doc["effects"] = [t.effect(HOLD, t._key(f"hold-{SUBJECT}")), t.effect(HOLD, t._key("k-held-0-run"))]
        self.assertEqual(t.true_effects(SUBJECT), 1)

    def test_a_hold_with_another_subjects_key_is_not_excluded(self) -> None:
        t = FakeTruth(HOLD, [])
        t._truth_doc["effects"] = [t.effect(HOLD, t._key("hold-fin.transaction:TX2"))]
        self.assertEqual(t.true_effects(SUBJECT), 1)

    def test_a_correction_is_counted_and_the_harness_hold_is_not_when_the_command_is_another(self) -> None:
        t = FakeTruth(REVERSE, [])
        t._truth_doc["effects"] = [t.effect(HOLD, t._key(f"hold-{SUBJECT}")), t.effect(REVERSE, t._key("k-one"))]
        self.assertEqual(t.true_effects(SUBJECT), 1)


if __name__ == "__main__":
    unittest.main()
