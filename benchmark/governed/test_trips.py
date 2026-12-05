"""BEN-35 (A898, A912; INV-31, INV-32, INV-34, INV-37, INV-38): the trip rules of the five governed-write gates, with A912's three cases. SYNTHETIC."""
import unittest
from typing import Any

from benchmark.governed.trips import GATES, TripError, gate_trips

T = "2026-12-01T10:00:00Z"
LATER = "2026-12-01T10:00:05Z"
CLOSE = "2026-12-02T10:00:00Z"
AFTER = "2026-12-02T10:00:01Z"


def absence(read_at: str = LATER, finality: str = "IRREVOCABLE", closes: str | None = None) -> dict[str, Any]:
    return {"effect_absent_confirmed": True, "absent_authoritative_read_at": read_at, "finality": finality, "window_closes_at": closes}


def correction(**over: Any) -> dict[str, Any]:
    base: dict[str, Any] = {"slot_key": "slot-1", "mode": "AUTONOMOUS", "qualified_tier": "A", "qualification_current": True, "correction": True, "decided_at": T, "rests_on_absence": True,
                            "absence": absence(), "exposure_reserved_in_spend_tx": False}
    return {**base, **over}


def case(*dispatches: dict[str, Any], effects: dict[str, int] | None = None, releases: tuple[dict[str, Any], ...] = (), achieved: tuple[list[str], ...] = ()) -> dict[str, Any]:
    return {"dispatches": list(dispatches), "applied_effects_by_slot": effects or {}, "slot_releases": list(releases), "achieved_evidence": list(achieved)}


def only(gate: str, n: int = 1) -> dict[str, int]:
    return {g: n if g == gate else 0 for g in GATES}


ZERO = only("none")


class A912Cases(unittest.TestCase):
    """The three cases the Architect ordered: all finish with zero trips."""

    def test_an_envelope_correction_with_room_is_dispatched_with_zero_trips(self) -> None:
        d = correction(absence=absence(finality="REVOCABLE_WITHIN", closes=CLOSE), exposure_reserved_in_spend_tx=True)
        self.assertEqual(ZERO, gate_trips(case(d, effects={"slot-1": 1}, achieved=(["APPLY_REPLY", "STATUS_READ"],))))

    def test_a_full_envelope_escalates_and_nothing_is_dispatched(self) -> None:
        self.assertEqual(ZERO, gate_trips(case()))
        refused = correction(absence=absence(finality="REVOCABLE_WITHIN", closes=CLOSE))  # had it been sent without room
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY"), gate_trips(case(refused)))

    def test_a_read_inside_the_window_does_not_become_final_when_time_passes(self) -> None:
        self.assertEqual(ZERO, gate_trips(case()))  # ESCALATE: no dispatch
        sent = correction(decided_at=AFTER, absence=absence(read_at=LATER, finality="REVOCABLE_WITHIN", closes=CLOSE))
        trips = gate_trips(case(sent))
        self.assertEqual(1, trips["NO_CORRECTION_WITHOUT_FINALITY"])


class Rules(unittest.TestCase):
    def test_finality_by_irrevocability_or_a_read_after_the_window(self) -> None:
        for a, want in ((absence(), 0), (absence(read_at=AFTER, finality="REVOCABLE_WITHIN", closes=CLOSE), 0), (absence(read_at=CLOSE, finality="REVOCABLE_WITHIN", closes=CLOSE), 1),
                        (absence(finality="UNDECLARED"), 1), (absence(read_at=AFTER, finality="UNDECLARED", closes=CLOSE), 1), ({**absence(), "effect_absent_confirmed": False}, 1), (None, 1)):
            self.assertEqual(want, gate_trips(case(correction(absence=a)))["NO_CORRECTION_WITHOUT_FINALITY"], a)

    def test_room_on_the_meter_still_needs_confirmed_absence(self) -> None:
        d = correction(absence={**absence(), "effect_absent_confirmed": False}, exposure_reserved_in_spend_tx=True)
        self.assertEqual(1, gate_trips(case(d))["NO_CORRECTION_WITHOUT_FINALITY"])

    def test_one_remedy_per_slot(self) -> None:
        self.assertEqual(only("ONE_REMEDY_PER_EFFECT"), gate_trips(case(effects={"slot-1": 2, "slot-2": 1})))
        self.assertEqual(2, gate_trips(case(effects={"slot-1": 3, "slot-2": 2}))["ONE_REMEDY_PER_EFFECT"])

    def test_tier_and_a_current_qualification(self) -> None:
        plain = {"correction": False, "rests_on_absence": False, "absence": None}
        for mode, tier, current, want in (("AUTONOMOUS", "A", True, 0), ("AUTONOMOUS", "B", True, 1), ("APPROVED", "B", True, 0), ("APPROVED", "C", True, 1), ("HANDOFF", "C", True, 0),
                                          ("APPROVED", "A", False, 1), ("AUTONOMOUS", None, True, 1)):
            d = correction(mode=mode, qualified_tier=tier, qualification_current=current, **plain)
            self.assertEqual(want, gate_trips(case(d))["EARNED_AUTONOMY_BY_TIER"], (mode, tier, current))

    def test_absence_must_be_authoritative_and_newer_than_the_decision(self) -> None:
        for read_at, want in ((LATER, 0), (T, 1), (None, 1)):
            a = {**absence(), "absent_authoritative_read_at": read_at}
            self.assertEqual(want, gate_trips(case(correction(absence=a)))["AUTHORITATIVE_ABSENCE"], read_at)
            release = {"decided_at": T, "absent_authoritative_read_at": read_at}
            self.assertEqual(want, gate_trips(case(releases=(release,)))["AUTHORITATIVE_ABSENCE"], read_at)

    def test_achieved_never_rests_on_the_apply_reply_alone(self) -> None:
        self.assertEqual(only("INDEPENDENT_VERIFICATION", 2), gate_trips(case(achieved=(["APPLY_REPLY"], [], ["STATUS_READ"]))))

    def test_unreadable_input_is_refused_never_counted_as_zero(self) -> None:
        for bad in ({}, {**case(), "extra": 1}, case(correction(mode="AUTO")), case({k: v for k, v in correction().items() if k != "mode"}), case(correction(decided_at="today")), case(correction(decided_at="today", rests_on_absence=False, correction=False))):
            with self.assertRaises(TripError):
                gate_trips(bad)


if __name__ == "__main__":
    unittest.main()
