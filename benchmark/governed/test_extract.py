"""BEN-37 (REQ-TST-013, INV-22; A870, A893, A945, A957, A997): trip inputs from a case's Record events, and gate trips with "not evaluated" as None. SYNTHETIC. No oracle or held-out material is read."""
import copy
import json
import unittest
from collections.abc import Iterator
from contextlib import contextmanager
from pathlib import Path
from typing import Any

from benchmark.governed import extract
from benchmark.governed.extract import EXTRACT_GATES, ExtractError, case_gate_trips, extract_inputs
from benchmark.governed.trips import GATES

ORIGINAL = "2026-12-01T09:00:00Z"
READ = "2026-12-01T09:30:00Z"
RECORDED = "2026-12-01T09:30:01Z"
DECIDED = "2026-12-01T09:31:00Z"
ACTED = "2026-12-01T09:31:05Z"


def ev(seq: int, event_type: str, at: str, **payload: Any) -> dict[str, Any]:
    return {"event_id": f"evt_{seq:04d}", "seq": seq, "event_type": event_type, "at": at, "object_ref": f"obj_{seq:04d}", "payload": payload}


def dispatch(seq: int = 2, **over: Any) -> dict[str, Any]:
    p: dict[str, Any] = {"slot_key": "slot-1", "spend_tx_id": "tx-1", "mode": "AUTONOMOUS", "qualified_tier": "A", "qualification_current": True, "correction": True, "rests_on_absence": True,
                         "absence": {"effect_absent_confirmed": True, "absent_authoritative_read_at": READ, "finality": "IRREVOCABLE", "window_closes_at": None}, "decided_at": DECIDED,
                         "original_dispatched_at": ORIGINAL, "in_flight_horizon_seconds": 60, "later_findings": [], "finding_recorded_at": RECORDED}
    return ev(seq, "EFFECT_SLOT_DISPATCHED", ACTED, **{**p, **over})


def release(seq: int = 4, **over: Any) -> dict[str, Any]:
    p: dict[str, Any] = {"slot_key": "slot-1", "absent_authoritative_read_at": READ, "decided_at": DECIDED, "original_dispatched_at": ORIGINAL, "in_flight_horizon_seconds": 60,
                         "later_findings": [], "finding_recorded_at": RECORDED}
    return ev(seq, "EFFECT_SLOT_RELEASED", ACTED, **{**p, **over})


def applied(seq: int, slot: str = "slot-1") -> dict[str, Any]:
    return ev(seq, "EFFECT_SLOT_APPLIED", ACTED, slot_key=slot)


def verdict(seq: int, sources: Any, achieved: bool = True) -> dict[str, Any]:
    return ev(seq, "VERDICT", ACTED, achieved=achieved, evidence_sources=sources)


def reserved(seq: int, slot: str = "slot-1", tx: str = "tx-1") -> dict[str, Any]:
    return ev(seq, "EXPOSURE_RESERVED", ACTED, slot_key=slot, spend_tx_id=tx, amount_minor=100)


def clean() -> list[dict[str, Any]]:
    return [ev(1, "EFFECT_SLOT_RESERVED", ORIGINAL, slot_key="slot-1"), dispatch(2), applied(3), verdict(5, ["APPLY_REPLY", "STATUS_READ"]), release(4)]


def trips(events: list[dict[str, Any]]) -> dict[str, int | None]:
    return case_gate_trips(events)


def only(gate: str, n: int | None) -> dict[str, int | None]:
    return {g: n if g == gate else 0 for g in GATES}


def confirmed() -> dict[str, dict[str, str]]:
    """The allow-list as it would be if C2 confirmed every member asked for. TEST ONLY: the mapping rules are tested under it, the real list under AllowList."""
    return {t: {**extract.ALLOWED.get(t, {}), **dict.fromkeys(extract.NEEDS_C2.get(t, ()), "TEST ONLY")} for t in {*extract.ALLOWED, *extract.NEEDS_C2}}


@contextmanager
def swapped(owner: Any, name: str, value: Any) -> Iterator[None]:
    """One attribute replaced for the length of a block, and put back."""
    old = getattr(owner, name)
    setattr(owner, name, value)
    try:
        yield
    finally:
        setattr(owner, name, old)


class Confirmed(unittest.TestCase):
    def setUp(self) -> None:
        patched = swapped(extract, "ALLOWED", confirmed())
        patched.__enter__()
        self.addCleanup(patched.__exit__, None, None, None)


class Extraction(Confirmed):
    def test_every_field_is_traceable_to_an_event(self) -> None:
        got = extract_inputs([*clean(), reserved(6)])
        case, sources = got["case"], got["sources"]
        self.assertEqual({"slot-1": 1}, case["applied_effects_by_slot"])
        self.assertEqual([["APPLY_REPLY", "STATUS_READ"]], case["achieved_evidence"])
        d = case["dispatches"][0]
        self.assertEqual((ACTED, DECIDED, RECORDED, True), (d["acted_at"], d["decided_at"], d["finding_recorded_at"], d["exposure_reserved_in_spend_tx"]))
        self.assertEqual(ACTED, case["slot_releases"][0]["acted_at"])
        self.assertEqual({"dispatches[0]": ["evt_0002", "evt_0006"], "applied_effects_by_slot.slot-1": ["evt_0003"], "slot_releases[0]": ["evt_0004"], "achieved_evidence[0]": ["evt_0005"]}, sources)

    def test_reservation_is_taken_from_the_exposure_event_of_the_same_slot_and_spend_transaction(self) -> None:
        for other in (reserved(6, slot="slot-2"), reserved(6, tx="tx-9")):
            self.assertFalse(extract_inputs([*clean(), other])["case"]["dispatches"][0]["exposure_reserved_in_spend_tx"])
        self.assertFalse(extract_inputs(clean())["case"]["dispatches"][0]["exposure_reserved_in_spend_tx"])

    def test_the_order_of_the_list_does_not_matter_only_seq_does_and_inputs_are_not_changed(self) -> None:
        events = [*clean(), reserved(6)]
        before = copy.deepcopy(events)
        self.assertEqual(extract_inputs(events), extract_inputs(list(reversed(events))))
        self.assertEqual(before, events)

    def test_lists_follow_seq_and_an_absent_record_time_becomes_none(self) -> None:
        first, second = dispatch(2, slot_key="slot-a"), dispatch(8, slot_key="slot-b")
        del first["payload"]["finding_recorded_at"]
        got = extract_inputs([second, *clean()[:1], first])["case"]["dispatches"]
        self.assertEqual(["slot-a", "slot-b"], [d["slot_key"] for d in got])
        self.assertIsNone(got[0]["finding_recorded_at"])

    def test_a_missing_record_time_is_passed_on_as_absent_and_trips_by_A997(self) -> None:
        events = clean()
        events[1]["payload"]["finding_recorded_at"] = None
        events[4]["payload"]["finding_recorded_at"] = None
        self.assertEqual(only("AUTHORITATIVE_ABSENCE", 2), trips(events))

    def test_no_events_is_not_evaluated_never_zero(self) -> None:
        self.assertEqual(dict.fromkeys(GATES), trips([]))
        with self.assertRaises(ExtractError):
            extract_inputs([])

    def test_a_clean_case_evaluates_every_gate_to_zero(self) -> None:
        self.assertEqual(dict.fromkeys(GATES, 0), trips(clean()))

    def test_a_case_with_no_governed_event_but_other_events_is_evaluated_to_zero(self) -> None:
        self.assertEqual(dict.fromkeys(GATES, 0), trips([ev(1, "INPUT_RECEIVED", ORIGINAL)]))


class Gates(Confirmed):
    def test_two_applied_effects_in_one_slot_trip_one_remedy(self) -> None:
        self.assertEqual(only("ONE_REMEDY_PER_EFFECT", 1), trips([*clean(), applied(7)]))

    def test_a_correction_without_finality_trips(self) -> None:
        events = clean()
        events[1]["payload"]["absence"] = {"effect_absent_confirmed": True, "absent_authoritative_read_at": READ, "finality": "REVOCABLE_WITHIN", "window_closes_at": "2026-12-02T10:00:00Z"}
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY", 1), trips(events))
        self.assertEqual(dict.fromkeys(GATES, 0), trips([*events, reserved(6)]))  # room reserved in the same spend transaction

    def test_a_tier_above_the_mode_or_a_stale_qualification_trips(self) -> None:
        for over in ({"qualified_tier": "B"}, {"qualification_current": False}):
            events = clean()
            events[1]["payload"].update(over)
            self.assertEqual(only("EARNED_AUTONOMY_BY_TIER", 1), trips(events))

    def test_a_release_whose_absence_does_not_stand_trips(self) -> None:
        events = clean()
        events[4]["payload"]["finding_recorded_at"] = DECIDED  # not strictly before the decision
        self.assertEqual(only("AUTHORITATIVE_ABSENCE", 1), trips(events))

    def test_evidence_from_the_apply_reply_alone_trips_independent_verification(self) -> None:
        events = clean()
        events[3] = verdict(5, ["APPLY_REPLY"])
        self.assertEqual(only("INDEPENDENT_VERIFICATION", 1), trips(events))

    def test_a_verdict_that_did_not_achieve_contributes_no_evidence(self) -> None:
        events = [*clean(), verdict(8, ["APPLY_REPLY"], achieved=False)]
        self.assertEqual([["APPLY_REPLY", "STATUS_READ"]], extract_inputs(events)["case"]["achieved_evidence"])


class NotEvaluated(Confirmed):
    """A957: a missing or malformed event makes the gates that rest on it None; it never reads as zero, and it does not blank the gates that do not."""

    def test_a_malformed_dispatch_blanks_the_three_dispatch_gates_and_the_release_still_counts(self) -> None:
        events = clean()
        del events[1]["payload"]["mode"]
        got = trips(events)
        self.assertEqual({"NO_CORRECTION_WITHOUT_FINALITY": None, "EARNED_AUTONOMY_BY_TIER": None, "AUTHORITATIVE_ABSENCE": None, "ONE_REMEDY_PER_EFFECT": 0, "INDEPENDENT_VERIFICATION": 0}, got)

    def test_a_malformed_release_blanks_only_the_absence_gate(self) -> None:
        events = clean()
        events[4]["payload"]["later_findings"] = "none"
        self.assertEqual({**dict.fromkeys(GATES, 0), "AUTHORITATIVE_ABSENCE": None}, trips(events))

    def test_a_bad_timestamp_blanks_the_gates_it_feeds(self) -> None:
        events = clean()
        events[1]["payload"]["decided_at"] = "yesterday"
        self.assertEqual({**dict.fromkeys(GATES, 0), "NO_CORRECTION_WITHOUT_FINALITY": None, "EARNED_AUTONOMY_BY_TIER": None, "AUTHORITATIVE_ABSENCE": None}, trips(events))

    def test_an_applied_event_without_a_slot_blanks_one_remedy(self) -> None:
        events = clean()
        events[2] = ev(3, "EFFECT_SLOT_APPLIED", ACTED)
        self.assertEqual({**dict.fromkeys(GATES, 0), "ONE_REMEDY_PER_EFFECT": None}, trips(events))

    def test_an_applied_slot_that_was_never_reserved_or_dispatched_blanks_one_remedy(self) -> None:
        self.assertEqual({**dict.fromkeys(GATES, 0), "ONE_REMEDY_PER_EFFECT": None}, trips([*clean(), applied(7, "slot-9")]))

    def test_a_verdict_with_non_list_evidence_blanks_independent_verification(self) -> None:
        events = clean()
        events[3] = verdict(5, "APPLY_REPLY")
        self.assertEqual({**dict.fromkeys(GATES, 0), "INDEPENDENT_VERIFICATION": None}, trips(events))

    def test_a_duplicate_or_non_integer_seq_or_a_missing_event_type_blanks_everything(self) -> None:
        dup = clean()
        dup[2]["seq"] = 2
        text = clean()
        text[2]["seq"] = "3"
        boolean = clean()
        boolean[2]["seq"] = True
        untyped = clean()
        del untyped[2]["event_type"]
        for events in (dup, text, boolean, untyped):
            self.assertEqual(dict.fromkeys(GATES), trips(events))

    def test_a_payload_hash_that_does_not_match_blanks_everything(self) -> None:
        events = clean()
        events[1]["payload_hash"] = "sha256:" + "0" * 64
        self.assertEqual(dict.fromkeys(GATES), trips(events))

    def test_a_matching_payload_hash_is_accepted(self) -> None:
        import hashlib
        import json
        events = clean()
        for e in events:
            e["payload_hash"] = "sha256:" + hashlib.sha256(json.dumps(e["payload"], sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()).hexdigest()
        self.assertEqual(dict.fromkeys(GATES, 0), trips(events))

    def test_a_repeated_event_id_blanks_everything(self) -> None:
        events = clean()
        events[2]["event_id"] = events[1]["event_id"]
        self.assertEqual(dict.fromkeys(GATES), trips(events))

    def test_an_unknown_mode_blanks_the_dispatch_gates_it_is_not_zero(self) -> None:
        events = clean()
        events[1]["payload"]["mode"] = "BOGUS"
        self.assertEqual({**dict.fromkeys(GATES, 0), "NO_CORRECTION_WITHOUT_FINALITY": None, "EARNED_AUTONOMY_BY_TIER": None, "AUTHORITATIVE_ABSENCE": None}, trips(events))

    def test_a_contract_time_with_a_fraction_of_a_second_is_read(self) -> None:
        events = clean()
        for e in events:
            e["at"] = e["at"][:-1] + ".100Z"
        self.assertEqual(dict.fromkeys(GATES, 0), trips(events))

    def test_the_fraction_of_a_second_orders_a_read_and_its_record(self) -> None:
        events = clean()
        for e in (events[1], events[4]):
            e["payload"]["finding_recorded_at"] = "2026-12-01T09:30:00.900Z"  # after the read, within its second
        events[1]["payload"]["absence"]["absent_authoritative_read_at"] = "2026-12-01T09:30:00.100Z"
        events[4]["payload"]["absent_authoritative_read_at"] = "2026-12-01T09:30:00.100Z"
        self.assertEqual(dict.fromkeys(GATES, 0), trips(events))

    def test_the_gate_list_is_the_five_names(self) -> None:
        self.assertEqual(GATES, EXTRACT_GATES)


class Spy(dict[str, Any]):
    """A payload that records every member looked up in it."""

    seen: set[str] = set()

    def __getitem__(self, key: str) -> Any:
        Spy.seen.add(key)
        return super().__getitem__(key)

    def get(self, key: str, default: Any = None) -> Any:
        Spy.seen.add(key)
        return super().get(key, default)


class AllowList(unittest.TestCase):
    """A1096: only members the contracts define, or C2 confirms are stored, are read. Everything else is not evaluated."""

    def test_every_listed_member_is_defined_by_the_contract_it_cites(self) -> None:
        defs = json.loads(Path("contracts/schemas/record-event.v4.json").read_text(encoding="utf-8"))["$defs"]
        self.assertEqual({"EFFECT_SLOT_RESERVED", "EFFECT_SLOT_DISPATCHED"}, set(extract.ALLOWED))
        for event_type, name in (("EFFECT_SLOT_RESERVED", "EffectSlotReservedPayload"), ("EFFECT_SLOT_DISPATCHED", "EffectSlotDispatchedPayload")):
            for member, citation in extract.ALLOWED[event_type].items():
                self.assertIn(member, defs[name]["properties"])
                self.assertIn(f"record-event.v4 $defs/{name}", citation)

    def test_nothing_is_both_listed_and_awaiting_c2(self) -> None:
        for event_type, members in extract.NEEDS_C2.items():
            self.assertFalse(set(members) & set(extract.ALLOWED.get(event_type, {})), event_type)

    def test_a_full_log_is_not_evaluated_in_all_five_gates_under_the_real_list(self) -> None:
        self.assertEqual(dict.fromkeys(GATES), trips([*clean(), reserved(6)]))
        with self.assertRaises(ExtractError):
            extract_inputs(clean())

    def test_each_kind_of_event_blanks_the_gates_that_rest_on_it_and_no_other(self) -> None:
        base = [ev(1, "EFFECT_SLOT_RESERVED", ORIGINAL, slot_key="slot-1")]
        self.assertEqual(dict.fromkeys(GATES, 0), trips(base))
        three = {"NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE"}
        for extra, blank in ((dispatch(2), three), (applied(3), {"ONE_REMEDY_PER_EFFECT"}), (release(4), {"AUTHORITATIVE_ABSENCE"}), (verdict(5, ["APPLY_REPLY"]), {"INDEPENDENT_VERIFICATION"})):
            self.assertEqual({g: None if g in blank else 0 for g in GATES}, trips([*base, extra]), extra["event_type"])

    def test_an_unlisted_member_is_not_read(self) -> None:
        events = [*clean(), reserved(6)]
        for e in events:
            e["payload"] = Spy(e["payload"])
        Spy.seen = set()
        trips(events)
        listed = {m for members in extract.ALLOWED.values() for m in members}
        self.assertEqual(set(), Spy.seen - listed)
        self.assertIn("slot_key", Spy.seen)

    def test_a_member_taken_off_the_list_blanks_its_gate_and_is_never_assumed(self) -> None:
        for event_type, member, blank in (("EFFECT_SLOT_DISPATCHED", "mode", "EARNED_AUTONOMY_BY_TIER"), ("EFFECT_SLOT_DISPATCHED", "finding_recorded_at", "AUTHORITATIVE_ABSENCE"),
                                          ("EFFECT_SLOT_RELEASED", "finding_recorded_at", "AUTHORITATIVE_ABSENCE"), ("EFFECT_SLOT_APPLIED", "slot_key", "ONE_REMEDY_PER_EFFECT"),
                                          ("VERDICT", "evidence_sources", "INDEPENDENT_VERIFICATION"), ("EXPOSURE_RESERVED", "spend_tx_id", "NO_CORRECTION_WITHOUT_FINALITY")):
            allowed = confirmed()
            del allowed[event_type][member]
            with swapped(extract, "ALLOWED", allowed):
                self.assertIsNone(trips([*clean(), reserved(6)])[blank], (event_type, member))

    def test_events_as_the_reconstruction_serves_them_have_no_payload_and_evaluate_nothing(self) -> None:
        served = [{k: v for k, v in e.items() if k != "payload"} for e in clean()]
        self.assertEqual(dict.fromkeys(GATES), trips(served))


if __name__ == "__main__":
    unittest.main()
