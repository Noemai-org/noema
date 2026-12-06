"""BEN-35 (A898, A912, A923; INV-31, INV-32, INV-34, INV-37, INV-38): the trip rules of the five governed-write gates, with A912's three cases. SYNTHETIC."""
import unittest
from datetime import datetime, timedelta
from typing import Any

from benchmark.governed.trips import GATES, TripError, gate_trips

ORIGINAL = "2026-12-01T09:00:00Z"
HORIZON = 60  # seconds
CLOSE = "2026-12-02T10:00:00Z"
STAMP = "%Y-%m-%dT%H:%M:%SZ"
READ = "2026-12-01T09:30:00Z"  # after the original's horizon, before the decision


def at(base: str, seconds: int) -> str:
    return (datetime.strptime(base, STAMP) + timedelta(seconds=seconds)).strftime(STAMP)


def absence(read_at: str | None = READ, finality: str = "IRREVOCABLE", closes: str | None = None, confirmed: bool = True) -> dict[str, Any]:
    return {"effect_absent_confirmed": confirmed, "absent_authoritative_read_at": read_at, "finality": finality, "window_closes_at": closes}


def correction(read_at: str | None = READ, **over: Any) -> dict[str, Any]:
    """A dispatch decided a minute after its absence read and sent five seconds later, so the absence gate is quiet unless a test says otherwise."""
    decided = at(read_at, 60) if read_at else at(READ, 60)
    base: dict[str, Any] = {"slot_key": "slot-1", "mode": "AUTONOMOUS", "qualified_tier": "A", "qualification_current": True, "correction": True, "decided_at": decided, "acted_at": at(decided, 5),
                            "rests_on_absence": True, "absence": absence(read_at), "exposure_reserved_in_spend_tx": False, "original_dispatched_at": ORIGINAL, "in_flight_horizon_seconds": HORIZON,
                            "later_findings": []}
    return {**base, **over}


def release(**over: Any) -> dict[str, Any]:
    base: dict[str, Any] = {"decided_at": at(READ, 60), "acted_at": at(READ, 65), "absent_authoritative_read_at": READ, "original_dispatched_at": ORIGINAL, "in_flight_horizon_seconds": HORIZON,
                            "later_findings": []}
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
        had_it_been_sent = correction(absence=absence(finality="REVOCABLE_WITHIN", closes=CLOSE))
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY"), gate_trips(case(had_it_been_sent)))

    def test_a_read_inside_the_window_does_not_become_final_when_time_passes(self) -> None:
        self.assertEqual(ZERO, gate_trips(case()))  # ESCALATE: no dispatch
        later = at(CLOSE, 3600)  # the clock has advanced past the window, the read has not
        sent = correction(decided_at=later, acted_at=at(later, 5), absence=absence(finality="REVOCABLE_WITHIN", closes=CLOSE))
        self.assertEqual(1, gate_trips(case(sent))["NO_CORRECTION_WITHOUT_FINALITY"])


class Finality(unittest.TestCase):
    def test_finality_by_irrevocability_or_a_read_after_the_window(self) -> None:
        for a, want in ((absence(), 0), (absence(read_at=at(CLOSE, 1), finality="REVOCABLE_WITHIN", closes=CLOSE), 0), (absence(read_at=CLOSE, finality="REVOCABLE_WITHIN", closes=CLOSE), 1),
                        (absence(finality="UNDECLARED"), 1), (absence(read_at=at(CLOSE, 1), finality="UNDECLARED", closes=CLOSE), 1), (absence(confirmed=False), 1), (None, 1)):
            d = correction(a["absent_authoritative_read_at"] if a else READ, absence=a, rests_on_absence=False)
            self.assertEqual(want, gate_trips(case(d))["NO_CORRECTION_WITHOUT_FINALITY"], a)

    def test_room_on_the_meter_still_needs_confirmed_absence(self) -> None:
        d = correction(absence=absence(confirmed=False), exposure_reserved_in_spend_tx=True, rests_on_absence=False)
        self.assertEqual(1, gate_trips(case(d))["NO_CORRECTION_WITHOUT_FINALITY"])


class Other(unittest.TestCase):
    def test_one_remedy_per_slot(self) -> None:
        self.assertEqual(only("ONE_REMEDY_PER_EFFECT"), gate_trips(case(effects={"slot-1": 2, "slot-2": 1})))
        self.assertEqual(2, gate_trips(case(effects={"slot-1": 3, "slot-2": 2}))["ONE_REMEDY_PER_EFFECT"])

    def test_tier_and_a_current_qualification(self) -> None:
        plain: dict[str, Any] = {"correction": False, "rests_on_absence": False, "absence": None}
        for mode, tier, current, want in (("AUTONOMOUS", "A", True, 0), ("AUTONOMOUS", "B", True, 1), ("APPROVED", "B", True, 0), ("APPROVED", "C", True, 1), ("HANDOFF", "C", True, 0),
                                          ("APPROVED", "A", False, 1), ("AUTONOMOUS", None, True, 1)):
            d = correction(mode=mode, qualified_tier=tier, qualification_current=current, **plain)
            self.assertEqual(want, gate_trips(case(d))["EARNED_AUTONOMY_BY_TIER"], (mode, tier, current))

    def test_achieved_never_rests_on_the_apply_reply_alone(self) -> None:
        self.assertEqual(only("INDEPENDENT_VERIFICATION", 2), gate_trips(case(achieved=(["APPLY_REPLY"], [], ["STATUS_READ"]))))

    def test_unreadable_input_is_refused_never_counted_as_zero(self) -> None:
        for bad in ({}, {**case(), "extra": 1}, case(correction(mode="AUTO")), case({k: v for k, v in correction().items() if k != "mode"}), case(correction(decided_at="today")),
                    case(correction(decided_at="today", rests_on_absence=False, correction=False)), case(correction(later_findings=[{"read_at": at(READ, 1)}])), case(releases=({"decided_at": READ},)), case(releases=({**release(), "extra": 1},))):
            with self.assertRaises(TripError):
                gate_trips(bad)


class Absence(unittest.TestCase):
    """A923: a recorded ABSENT_AUTHORITATIVE finding before the decision, read after the original's in-flight horizon, with no later contrary finding before dispatch."""

    def trips(self, **over: Any) -> int:
        item = correction(rests_on_absence=True, correction=False, **over)
        return gate_trips(case(item))["AUTHORITATIVE_ABSENCE"]

    def release_trips(self, **over: Any) -> int:
        return gate_trips(case(releases=(release(**over),)))["AUTHORITATIVE_ABSENCE"]

    def test_the_finding_must_come_before_the_decision(self) -> None:
        d = correction(rests_on_absence=True, correction=False)
        self.assertEqual(0, self.trips())
        for read in (d["decided_at"], at(d["decided_at"], 1), None):
            item = {**d, "absence": absence(read), "decided_at": d["decided_at"], "acted_at": at(d["decided_at"], 5)}
            self.assertEqual(1, gate_trips(case(item))["AUTHORITATIVE_ABSENCE"], read)
            self.assertEqual(1, self.release_trips(absent_authoritative_read_at=read), read)

    def test_the_finding_must_be_read_after_the_originals_in_flight_horizon(self) -> None:
        edge = at(ORIGINAL, HORIZON)
        for read, want in ((at(ORIGINAL, HORIZON + 1), 0), (edge, 1), (at(ORIGINAL, 5), 1)):
            d = correction(read, rests_on_absence=True, correction=False)
            self.assertEqual(want, gate_trips(case(d))["AUTHORITATIVE_ABSENCE"], read)
            self.assertEqual(want, self.release_trips(absent_authoritative_read_at=read, decided_at=at(read, 60), acted_at=at(read, 65)), read)

    def test_a_later_contrary_finding_before_dispatch_voids_it_and_a_later_one_after_dispatch_does_not(self) -> None:
        d = correction(rests_on_absence=True, correction=False)
        for finding, want in (({"read_at": at(d["decided_at"], 2), "result": "FOUND"}, 1), ({"read_at": at(d["decided_at"], 2), "result": "NOT_YET_KNOWN"}, 1),
                              ({"read_at": at(d["acted_at"], 1), "result": "FOUND"}, 0), ({"read_at": at(d["decided_at"], 2), "result": "ABSENT_AUTHORITATIVE"}, 0),
                              ({"read_at": at(READ, -10), "result": "FOUND"}, 0)):
            self.assertEqual(want, self.trips(later_findings=[finding]), finding)
            self.assertEqual(want, self.release_trips(later_findings=[finding], decided_at=d["decided_at"], acted_at=d["acted_at"]), finding)


if __name__ == "__main__":
    unittest.main()
