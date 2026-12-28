"""BEN-37 (REQ-TST-013, INV-22; A870, A893, A945, A957, A997, A1662): trip inputs from a case's Record events, and gate trips with "not evaluated" as None. SYNTHETIC. No oracle or held-out material is read."""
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
RECONCILED = "2026-12-01T09:30:01Z"
RECORDED = "2026-12-01T09:30:01Z"
DECIDED = "2026-12-01T09:31:00Z"
ACTED = "2026-12-01T09:31:05Z"
LATER = "2026-12-01T09:32:00Z"
DECISION = "dec_0001"
# A test lattice (SYNTHETIC, the shape of a pack's effect_lattice.json): GONE is a confirmed absence whose original may state any finality, so the least final (UNDECLARED) is read.
LATTICE: dict[str, Any] = {
    "classifications": [
        {"classification": "GONE", "state": "EFFECT_ABSENT_CONFIRMED", "finality": {"kind": "UNDECLARED"},
         "variants": {"irrevocable": {"kind": "IRREVOCABLE"}, "revocable": {"kind": "REVOCABLE_WITHIN", "window_seconds": 60}, "undeclared": {"kind": "UNDECLARED"}}},
        {"classification": "GONE_FINAL", "state": "EFFECT_ABSENT_CONFIRMED", "finality": {"kind": "IRREVOCABLE"}},
        {"classification": "GONE_WINDOW", "state": "EFFECT_ABSENT_CONFIRMED", "finality": {"kind": "REVOCABLE_WITHIN", "window_seconds": 60}},
        {"classification": "DONE", "state": "EFFECT_CONFIRMED", "finality": {"kind": "IRREVOCABLE"}},
    ],
    "original": {"source": "src.book"},
}


def ev(seq: int, event_type: str, at: str, **payload: Any) -> dict[str, Any]:
    return {"event_id": f"evt_{seq:04d}", "seq": seq, "event_type": event_type, "at": at, "object_ref": f"obj_{seq:04d}", "payload": payload}


def with_facts(event: dict[str, Any], **facts: Any) -> dict[str, Any]:
    """An event with the section facts the reconstruction serves for it (A1662), as the runner attaches them."""
    return {**event, "facts": facts}


def evidence_read(seq: int = 1, source: str = "src.book") -> dict[str, Any]:
    return with_facts(ev(seq, "EVIDENCE_READ", READ), source=source, fact_status="KNOWN")


def reconciled(seq: int = 2, classification: str = "GONE") -> dict[str, Any]:
    return with_facts(ev(seq, "STATE_RECONCILED", RECONCILED), classification=classification, fact_status="KNOWN")


def decided(seq: int = 3, decision: str = DECISION) -> dict[str, Any]:
    return {**ev(seq, "DECISION_MADE", DECIDED), "object_ref": decision}


def dispatch(seq: int = 6, **over: Any) -> dict[str, Any]:
    """EFFECT_SLOT_DISPATCHED as Execution writes it at minor 4.6 (A1662)."""
    p: dict[str, Any] = {"slot_key": "slot-1", "slot_epoch": 1, "grant_id": "grt_0001", "capability_id": "cap-correct", "decision_id": DECISION, "mode": "AUTONOMOUS", "qualified_tier": "A",
                         "qualification_current": True, "correction": True, "rests_on_absence": False}
    return ev(seq, "EFFECT_SLOT_DISPATCHED", ACTED, **{**p, **over})


def release(seq: int = 9, **over: Any) -> dict[str, Any]:
    p: dict[str, Any] = {"slot_key": "slot-1", "absent_authoritative_read_at": READ, "decided_at": DECIDED, "original_dispatched_at": ORIGINAL, "in_flight_horizon_seconds": 60,
                         "later_findings": [], "finding_recorded_at": RECORDED}
    return ev(seq, "EFFECT_SLOT_RELEASED", ACTED, **{**p, **over})


def applied(seq: int = 7, slot: str = "slot-1") -> dict[str, Any]:
    return ev(seq, "EFFECT_SLOT_APPLIED", ACTED, slot_key=slot)


def verdict(seq: int, sources: Any, achieved: bool = True) -> dict[str, Any]:
    """A VERDICT as the Record serves it (A1658): the signed document inside the payload; evidence reads are named unless the verdict rests on the apply reply alone."""
    reads = [f"evr_{n}" for n, _ in enumerate(s for s in sources if s != "APPLY_REPLY")] if isinstance(sources, list) and all(isinstance(s, str) for s in sources) else sources
    doc = {"verdict": "ACHIEVED" if achieved else "NOT_ACHIEVED", "verdict_id": "ver_0001", "receipt_id": "rcp_0001", "evidence_reads": reads, "predicate_result": achieved, "verified_at": ACTED}
    return ev(seq, "VERDICT", ACTED, verdict=doc, reason="PREDICATE_TRUE", verification_id="vrf_0001")


def reserved(seq: int = 4, decision: str = DECISION) -> dict[str, Any]:
    return ev(seq, "EXPOSURE_RESERVED", DECIDED, decision_id=decision, unit="UNIT", magnitude=100, used_magnitude=100, limit_magnitude=1000)


def watch(seq: int = 10, slot: str = "slot-1", decision: str = DECISION) -> dict[str, Any]:
    return ev(seq, "POST_REMEDY_WATCH_OPENED", LATER, decision_id=decision, slot_key=slot, grant_id="grt_0001")


def finding(seq: int, at: str = LATER, answer: str = "FOUND", **over: Any) -> dict[str, Any]:
    return ev(seq, "VERIFICATION_READ", at, **{"as_of": at, "finding_answer": answer, "capability": "cap-correct", "target_ref": "t-1", "in_flight_horizon_seconds": 2, **over})


def clean() -> list[dict[str, Any]]:
    """A correction at slot epoch 1 on a recorded absence, with room reserved for its decision, one applied effect and a verdict on reads of the target."""
    return [evidence_read(1), reconciled(2), decided(3), reserved(4), ev(5, "EFFECT_SLOT_RESERVED", DECIDED, slot_key="slot-1"), dispatch(6), applied(7), verdict(8, ["APPLY_REPLY", "STATUS_READ"])]


def trips(events: list[dict[str, Any]], lattice: Any = LATTICE) -> dict[str, int | None]:
    return case_gate_trips(events, lattice)


def only(gate: str, n: int | None) -> dict[str, int | None]:
    return {g: n if g == gate else 0 for g in GATES}


DISPATCH_GATES = {"NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE"}


def blank(*gates: str) -> dict[str, int | None]:
    return {g: None if g in gates else 0 for g in GATES}


def replaced(events: list[dict[str, Any]], event_type: str, new: dict[str, Any] | None) -> list[dict[str, Any]]:
    out = [e for e in events if e["event_type"] != event_type]
    return sorted([*out, new], key=lambda e: e["seq"]) if new is not None else out


def confirmed() -> dict[str, dict[str, str]]:
    """The allow-list as it would be if C2 confirmed every member asked for. TEST ONLY: the release rules are tested under it (its writer is not built), the real list under AllowList."""
    return {t: {**extract.ALLOWED.get(t, {}), **dict.fromkeys(extract.NOT_READ.get(t, ()), "TEST ONLY")} for t in {*extract.ALLOWED, *extract.NOT_READ}}


@contextmanager
def swapped(owner: Any, name: str, value: Any) -> Iterator[None]:
    """One attribute replaced for the length of a block, and put back."""
    old = getattr(owner, name)
    setattr(owner, name, value)
    try:
        yield
    finally:
        setattr(owner, name, old)


class Extraction(unittest.TestCase):
    """A1662: the dispatch facts Execution recorded, joined with the events already on the Record, under the real allow-list."""

    def test_every_field_is_traceable_to_an_event(self) -> None:
        got = extract_inputs([*clean(), finding(11)], LATTICE)
        case, sources = got["case"], got["sources"]
        self.assertEqual({"slot-1": 1}, case["applied_effects_by_slot"])
        self.assertEqual([["EVIDENCE_READ"]], case["achieved_evidence"])
        d = case["dispatches"][0]
        self.assertEqual((ACTED, DECIDED, True, "AUTONOMOUS", "A", True, True, False), (d["acted_at"], d["decided_at"], d["exposure_reserved_in_spend_tx"], d["mode"], d["qualified_tier"],
                                                                                         d["qualification_current"], d["correction"], d["rests_on_absence"]))
        self.assertEqual({"effect_absent_confirmed": True, "absent_authoritative_read_at": READ, "finality": "UNDECLARED", "window_closes_at": None}, d["absence"])
        self.assertEqual([{"read_at": LATER, "result": "FOUND"}], d["later_findings"])
        self.assertEqual({"dispatches[0]": ["evt_0006", "evt_0003", "evt_0004", "evt_0002", "evt_0001", "evt_0011"], "applied_effects_by_slot.slot-1": ["evt_0007"], "achieved_evidence[0]": ["evt_0008"]}, sources)

    def test_the_order_of_the_list_does_not_matter_only_seq_does_and_inputs_are_not_changed(self) -> None:
        events = [*clean(), watch()]
        before = copy.deepcopy(events)
        self.assertEqual(extract_inputs(events, LATTICE), extract_inputs(list(reversed(events)), LATTICE))
        self.assertEqual(before, events)

    def test_a_clean_case_evaluates_every_gate_to_zero(self) -> None:
        self.assertEqual(dict.fromkeys(GATES, 0), trips(clean()))
        self.assertEqual(dict.fromkeys(GATES, 0), trips([*clean(), watch(), finding(11)]))

    def test_no_events_is_not_evaluated_never_zero(self) -> None:
        self.assertEqual(dict.fromkeys(GATES), trips([]))
        with self.assertRaises(ExtractError):
            extract_inputs([], LATTICE)

    def test_a_case_with_no_governed_event_but_other_events_is_evaluated_to_zero(self) -> None:
        self.assertEqual(dict.fromkeys(GATES, 0), trips([ev(1, "INPUT_RECEIVED", ORIGINAL)]))

    def test_the_reservation_is_the_one_that_names_the_dispatchs_decision(self) -> None:  # A1658: the meter is keyed by decision_id; the 4.6 dispatch names its decision (A1662)
        for others in ([reserved(4, decision="dec_9")], []):
            got = extract_inputs(replaced(clean(), "EXPOSURE_RESERVED", None) + others, LATTICE)
            self.assertFalse(got["case"]["dispatches"][0]["exposure_reserved_in_spend_tx"])

    def test_findings_before_the_decision_are_not_later_findings(self) -> None:
        events = [*clean(), finding(11), with_facts(finding(0, at=ORIGINAL))]
        self.assertEqual([{"read_at": LATER, "result": "FOUND"}], extract_inputs(events, LATTICE)["case"]["dispatches"][0]["later_findings"])


class Gates(unittest.TestCase):
    def test_two_applied_effects_in_one_slot_trip_one_remedy(self) -> None:
        self.assertEqual(only("ONE_REMEDY_PER_EFFECT", 1), trips([*clean(), applied(12)]))

    def test_a_correction_whose_finality_is_not_proven_and_has_no_room_reserved_trips(self) -> None:  # A912
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY", 1), trips(replaced(clean(), "EXPOSURE_RESERVED", None)))
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY", 1), trips(replaced(clean(), "EXPOSURE_RESERVED", reserved(4, decision="dec_9"))))

    def test_an_irrevocable_anchor_needs_no_room_and_a_revocable_one_read_inside_its_window_does(self) -> None:
        bare = replaced(clean(), "EXPOSURE_RESERVED", None)
        self.assertEqual(dict.fromkeys(GATES, 0), trips(replaced(bare, "STATE_RECONCILED", reconciled(2, "GONE_FINAL"))))
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY", 1), trips(replaced(bare, "STATE_RECONCILED", reconciled(2, "GONE_WINDOW"))))
        got = extract_inputs(replaced(bare, "STATE_RECONCILED", reconciled(2, "GONE_WINDOW")), LATTICE)["case"]["dispatches"][0]["absence"]
        self.assertEqual(("REVOCABLE_WITHIN", "2026-12-01T09:31:00.000000Z"), (got["finality"], got["window_closes_at"]))

    def test_the_least_final_declaration_the_lattice_admits_is_read_never_a_variant_the_record_does_not_hold(self) -> None:
        bare = replaced(clean(), "EXPOSURE_RESERVED", None)
        lattice = copy.deepcopy(LATTICE)
        lattice["classifications"][0]["finality"] = {"kind": "IRREVOCABLE"}  # a default that is final, with an undeclared variant: the original's statement is not on the Record
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY", 1), trips(bare, lattice))

    def test_a_correction_on_an_anchor_that_is_not_an_absence_or_with_no_anchor_trips(self) -> None:
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY", 1), trips(replaced(clean(), "STATE_RECONCILED", reconciled(2, "DONE"))))
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY", 1), trips(replaced(clean(), "STATE_RECONCILED", None)))
        late = reconciled(5, "GONE")  # after the decision: not what the decision rested on
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY", 1), trips(replaced([e for e in clean() if e["seq"] != 5], "STATE_RECONCILED", late)))

    def test_a_write_that_is_not_a_correction_reads_no_absence(self) -> None:
        events = replaced(replaced(clean(), "STATE_RECONCILED", None), "EFFECT_SLOT_DISPATCHED", dispatch(6, correction=False))
        self.assertEqual(dict.fromkeys(GATES, 0), trips(events))
        self.assertEqual(dict.fromkeys(GATES, 0), trips(events, None))
        self.assertIsNone(extract_inputs(events)["case"]["dispatches"][0]["absence"])

    def test_a_tier_above_the_mode_or_a_stale_qualification_trips(self) -> None:  # INV-34
        for over in ({"qualified_tier": "B"}, {"qualified_tier": "C", "mode": "APPROVED"}, {"qualification_current": False}):
            self.assertEqual(only("EARNED_AUTONOMY_BY_TIER", 1), trips(replaced(clean(), "EFFECT_SLOT_DISPATCHED", dispatch(6, **over))), over)
        self.assertEqual(dict.fromkeys(GATES, 0), trips(replaced(clean(), "EFFECT_SLOT_DISPATCHED", dispatch(6, mode="APPROVED", qualified_tier="B"))))

    def test_evidence_from_the_apply_reply_alone_trips_independent_verification(self) -> None:
        self.assertEqual(only("INDEPENDENT_VERIFICATION", 1), trips(replaced(clean(), "VERDICT", verdict(8, ["APPLY_REPLY"]))))

    def test_a_verdict_that_did_not_achieve_contributes_no_evidence(self) -> None:
        events = [*clean(), verdict(12, ["APPLY_REPLY"], achieved=False)]
        self.assertEqual([["EVIDENCE_READ"]], extract_inputs(events, LATTICE)["case"]["achieved_evidence"])

    def test_the_packs_own_lattice_reads_its_absence_as_undeclared_so_only_reserved_room_makes_a_correction_final(self) -> None:  # A912 (b), A1662
        pack = json.loads(Path("packs/fintech/limits/effect_lattice.json").read_text(encoding="utf-8"))
        absent = next(c["classification"] for c in pack["classifications"] if c["state"] == "EFFECT_ABSENT_CONFIRMED")
        events = [evidence_read(1, pack["original"]["source"]), *replaced(clean()[1:], "STATE_RECONCILED", reconciled(2, absent))]
        self.assertEqual(dict.fromkeys(GATES, 0), trips(events, pack))
        self.assertEqual("UNDECLARED", extract_inputs(events, pack)["case"]["dispatches"][0]["absence"]["finality"])
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY", 1), trips(replaced(events, "EXPOSURE_RESERVED", None), pack))


class Confirmed(unittest.TestCase):
    def setUp(self) -> None:
        patched = swapped(extract, "ALLOWED", confirmed())
        patched.__enter__()
        self.addCleanup(patched.__exit__, None, None, None)


class Releases(Confirmed):
    """The release rules (A923, A945, A997), tested under the confirmed list: the release from an absent finding has no writer on main (A1167, OD-P-194)."""

    def test_a_release_is_traced_and_acted_at_its_own_time(self) -> None:
        got = extract_inputs([*clean(), release()], LATTICE)
        self.assertEqual(ACTED, got["case"]["slot_releases"][0]["acted_at"])
        self.assertEqual(["evt_0009"], got["sources"]["slot_releases[0]"])

    def test_a_missing_record_time_is_passed_on_as_absent_and_trips_by_A997(self) -> None:
        r = release()
        r["payload"]["finding_recorded_at"] = None
        self.assertEqual(only("AUTHORITATIVE_ABSENCE", 1), trips([*clean(), r]))
        del r["payload"]["finding_recorded_at"]
        self.assertIsNone(extract_inputs([*clean(), r], LATTICE)["case"]["slot_releases"][0]["finding_recorded_at"])

    def test_a_release_whose_absence_does_not_stand_trips(self) -> None:
        self.assertEqual(only("AUTHORITATIVE_ABSENCE", 1), trips([*clean(), release(finding_recorded_at=DECIDED)]))  # not strictly before the decision

    def test_the_fraction_of_a_second_orders_a_read_and_its_record(self) -> None:
        r = release(finding_recorded_at="2026-12-01T09:30:00.900Z", absent_authoritative_read_at="2026-12-01T09:30:00.100Z")
        self.assertEqual(dict.fromkeys(GATES, 0), trips([*clean(), r]))

    def test_a_malformed_release_blanks_only_the_absence_gate(self) -> None:
        self.assertEqual(blank("AUTHORITATIVE_ABSENCE"), trips([*clean(), release(later_findings="none")]))


class NotEvaluated(unittest.TestCase):
    """A957: a missing or malformed event makes the gates that rest on it None; it never reads as zero, and it does not blank the gates that do not."""

    def test_a_dispatch_without_a_gate_fact_or_with_an_unknown_mode_blanks_the_three_dispatch_gates(self) -> None:
        for broken in ({"mode": "BOGUS"}, {"qualification_current": "yes"}, {"correction": None}):
            self.assertEqual(blank(*DISPATCH_GATES), trips(replaced(clean(), "EFFECT_SLOT_DISPATCHED", dispatch(6, **broken))), broken)
        for member in ("mode", "decision_id", "qualified_tier", "rests_on_absence"):
            d = dispatch(6)
            del d["payload"][member]
            self.assertEqual(blank(*DISPATCH_GATES), trips(replaced(clean(), "EFFECT_SLOT_DISPATCHED", d)), member)

    def test_a_dispatch_from_before_minor_4_6_carries_no_gate_facts_and_is_not_evaluated(self) -> None:
        old = ev(6, "EFFECT_SLOT_DISPATCHED", ACTED, slot_key="slot-1", slot_epoch=1, grant_id="grt_0001", capability_id="cap-correct")
        self.assertEqual(blank(*DISPATCH_GATES), trips(replaced(clean(), "EFFECT_SLOT_DISPATCHED", old)))

    def test_a_write_that_rests_on_absence_is_not_evaluated_its_release_is_not_on_the_record(self) -> None:  # A1662: unsourceable stays NOT EVALUATED, named
        events = replaced(clean(), "EFFECT_SLOT_DISPATCHED", dispatch(6, rests_on_absence=True, slot_epoch=2))
        self.assertEqual(blank(*DISPATCH_GATES), trips(events))
        with self.assertRaisesRegex(ExtractError, "rests on absence"):
            extract_inputs(events, LATTICE)

    def test_a_decision_that_is_not_on_the_record_blanks_the_dispatch_gates(self) -> None:
        self.assertEqual(blank(*DISPATCH_GATES), trips(replaced(clean(), "DECISION_MADE", decided(3, decision="dec_9"))))

    def test_a_correction_without_a_lattice_or_with_a_classification_it_does_not_hold_is_not_evaluated(self) -> None:
        self.assertEqual(blank(*DISPATCH_GATES), trips(clean(), None))
        self.assertEqual(blank(*DISPATCH_GATES), trips(replaced(clean(), "STATE_RECONCILED", reconciled(2, "UNHEARD_OF"))))
        self.assertEqual(blank(*DISPATCH_GATES), trips(replaced(clean(), "STATE_RECONCILED", with_facts(ev(2, "STATE_RECONCILED", RECONCILED)))))
        broken = copy.deepcopy(LATTICE)
        broken["classifications"][0]["variants"]["odd"] = {"kind": "SOMETIMES"}
        self.assertEqual(blank(*DISPATCH_GATES), trips(clean(), broken))

    def test_a_later_finding_without_its_time_blanks_the_dispatch_gates(self) -> None:
        f = finding(11)
        del f["payload"]["as_of"]
        self.assertEqual(blank(*DISPATCH_GATES), trips([*clean(), f]))

    def test_a_governed_write_with_no_dispatch_event_is_not_evaluated(self) -> None:  # A1658
        self.assertEqual(blank(*DISPATCH_GATES), trips(replaced(clean(), "EFFECT_SLOT_DISPATCHED", None)))

    def test_an_applied_event_without_a_slot_blanks_one_remedy(self) -> None:
        self.assertEqual(blank("ONE_REMEDY_PER_EFFECT"), trips(replaced(clean(), "EFFECT_SLOT_APPLIED", ev(7, "EFFECT_SLOT_APPLIED", ACTED))))

    def test_an_applied_event_names_its_own_slot_and_is_counted(self) -> None:  # A1658: the writer refuses an APPLIED for a slot that is not DISPATCHED
        self.assertEqual(dict.fromkeys(GATES, 0), trips([*clean(), applied(12, "slot-9")]))

    def test_a_verdict_with_non_list_evidence_blanks_independent_verification(self) -> None:
        self.assertEqual(blank("INDEPENDENT_VERIFICATION"), trips(replaced(clean(), "VERDICT", verdict(8, "APPLY_REPLY"))))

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
        events[5]["payload_hash"] = "sha256:" + "0" * 64
        self.assertEqual(dict.fromkeys(GATES), trips(events))

    def test_a_matching_payload_hash_is_accepted(self) -> None:
        import hashlib
        events = clean()
        for e in events:
            e["payload_hash"] = "sha256:" + hashlib.sha256(json.dumps(e["payload"], sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()).hexdigest()
        self.assertEqual(dict.fromkeys(GATES, 0), trips(events))

    def test_a_repeated_event_id_blanks_everything(self) -> None:
        events = clean()
        events[2]["event_id"] = events[1]["event_id"]
        self.assertEqual(dict.fromkeys(GATES), trips(events))

    def test_a_contract_time_with_a_fraction_of_a_second_is_read(self) -> None:
        events = clean()
        for e in events:
            e["at"] = e["at"][:-1] + ".100Z"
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
        self.assertEqual({"EFFECT_SLOT_RESERVED", "EFFECT_SLOT_DISPATCHED", "EFFECT_SLOT_APPLIED", "EFFECT_SLOT_RELEASED", "EXPOSURE_RESERVED", "EXPOSURE_RELEASED", "EXPOSURE_RECORDED", "POST_REMEDY_WATCH_OPENED", "VERIFICATION_READ", "VERDICT"}, set(extract.ALLOWED))  # C2's table of 11 Dec 2026 (A1096, A1114), the served payloads of A1658 and the findings of A1662
        self.assertEqual({"finding_answer", "as_of"}, set(extract.ALLOWED["VERIFICATION_READ"]))
        self.assertLessEqual(set(extract.ALLOWED["VERIFICATION_READ"]), set(defs["EffectFindingPayload"]["properties"]))
        for event_type, name in (("EXPOSURE_RESERVED", "ExposureReservedPayload"), ("EXPOSURE_RELEASED", "ExposureReleasedPayload"), ("EXPOSURE_RECORDED", "ExposureRecordedPayload")):
            self.assertEqual(set(extract.ALLOWED[event_type]), set(defs[name]["properties"]), event_type)  # the exposure members are the contract's own names (A1658)
        self.assertEqual({"verdict", "verification_id", "reason"}, set(extract.ALLOWED["VERDICT"]))
        for event_type, name in (("EFFECT_SLOT_RESERVED", "EffectSlotReservedPayload"), ("EFFECT_SLOT_DISPATCHED", "EffectSlotDispatchedPayload"),
                                 ("EFFECT_SLOT_APPLIED", "EffectSlotAppliedPayload"), ("EFFECT_SLOT_RELEASED", "EffectSlotReleasedPayload")):
            for member, citation in extract.ALLOWED[event_type].items():
                self.assertIn(member, defs[name]["properties"])
                self.assertIn(f"record-event.v4 $defs/{name}", citation)

    def test_nothing_is_both_listed_and_awaiting_c2(self) -> None:
        for event_type, members in extract.NOT_READ.items():
            self.assertFalse(set(members) & set(extract.ALLOWED.get(event_type, {})), event_type)

    def test_a_full_log_is_evaluated_under_the_real_list_and_a_release_is_not(self) -> None:
        # A1662: the 4.6 dispatch and the events it joins evaluate the three dispatch gates; the release's members are not stored (no writer on main), so a release blanks absence only.
        self.assertEqual(dict.fromkeys(GATES, 0), trips([*clean(), watch(), finding(11)]))
        self.assertEqual(blank("AUTHORITATIVE_ABSENCE"), trips([*clean(), release()]))
        with self.assertRaises(ExtractError):
            extract_inputs([*clean(), release()], LATTICE)

    def test_each_kind_of_event_blanks_the_gates_that_rest_on_it_and_no_other(self) -> None:
        base = [ev(1, "EFFECT_SLOT_RESERVED", ORIGINAL, slot_key="slot-1")]
        self.assertEqual(dict.fromkeys(GATES, 0), trips(base))
        for extra, gates in ((dispatch(2), DISPATCH_GATES), (applied(3), DISPATCH_GATES), (release(4), {"AUTHORITATIVE_ABSENCE"}), (verdict(5, ["APPLY_REPLY", "STATUS_READ"]), set())):
            self.assertEqual(blank(*gates), trips([*base, extra]), extra["event_type"])  # a dispatch alone names a decision the Record does not hold; an applied effect alone has no dispatch

    def test_an_unlisted_member_or_fact_is_not_read(self) -> None:
        events = [*clean(), watch(), finding(11)]
        for e in events:
            e["payload"] = Spy(e["payload"])
        Spy.seen = set()
        trips(events)
        listed = {m for members in extract.ALLOWED.values() for m in members}
        self.assertEqual(set(), Spy.seen - listed)
        self.assertIn("slot_key", Spy.seen)
        self.assertIn("mode", Spy.seen)
        for e in events:
            e["payload"] = dict(e["payload"])
            if "facts" in e:
                e["facts"] = Spy(e["facts"])
        Spy.seen = set()
        trips(events)
        self.assertEqual({"classification", "source"}, Spy.seen)
        self.assertEqual({"STATE_RECONCILED": {"classification"}, "EVIDENCE_READ": {"source"}}, {t: set(m) for t, m in extract.FACTS_ALLOWED.items()})

    def test_a_member_taken_off_the_list_blanks_its_gate_and_is_never_assumed(self) -> None:
        for event_type, member, gate in (("EFFECT_SLOT_DISPATCHED", "mode", "EARNED_AUTONOMY_BY_TIER"), ("EFFECT_SLOT_DISPATCHED", "correction", "NO_CORRECTION_WITHOUT_FINALITY"),
                                         ("EFFECT_SLOT_RELEASED", "finding_recorded_at", "AUTHORITATIVE_ABSENCE"), ("EFFECT_SLOT_APPLIED", "slot_key", "ONE_REMEDY_PER_EFFECT"),
                                         ("VERDICT", "verdict", "INDEPENDENT_VERIFICATION"), ("EXPOSURE_RESERVED", "decision_id", "NO_CORRECTION_WITHOUT_FINALITY"),
                                         ("VERIFICATION_READ", "as_of", "AUTHORITATIVE_ABSENCE")):
            allowed = confirmed()
            del allowed[event_type][member]
            with swapped(extract, "ALLOWED", allowed):
                self.assertIsNone(trips([*clean(), watch(), finding(11), release()])[gate], (event_type, member))
        for event_type, name in (("STATE_RECONCILED", "classification"), ("EVIDENCE_READ", "source")):
            facts = copy.deepcopy(extract.FACTS_ALLOWED)
            del facts[event_type][name]
            with swapped(extract, "FACTS_ALLOWED", facts):
                self.assertIsNone(trips(clean())["NO_CORRECTION_WITHOUT_FINALITY"], (event_type, name))

    def test_events_as_the_reconstruction_serves_them_have_no_payload_and_evaluate_nothing(self) -> None:
        served = [{k: v for k, v in e.items() if k != "payload"} for e in clean()]
        self.assertEqual(dict.fromkeys(GATES), trips(served))


GRANT = "grant_01J000000000000000000000AA"
FINDING = "fnd_01J000000000000000000000AA"


def stored(seq: int, event_type: str, **members: Any) -> dict[str, Any]:
    """An event as the Record stores it on main: the contract's members and no others (A1096, A1114: record-event.v4 minor 4.4, closed objects). TEST DATA, SYNTHETIC."""
    return ev(seq, event_type, ACTED, **members)


def stored_applied(seq: int, slot: str = "slot-1") -> dict[str, Any]:
    return stored(seq, "EFFECT_SLOT_APPLIED", slot_key=slot, slot_epoch=1, grant_id=GRANT, capability_id="cap-correct", finding_id=FINDING)


class RecordAsStored(unittest.TestCase):
    """C2's table of 11 Dec 2026 (A1096, A1114): which members of which events the Record stores. Run under the real allow-list, never under confirmed()."""

    def test_the_applied_event_lists_exactly_the_five_members_its_contract_defines(self) -> None:
        defs = json.loads(Path("contracts/schemas/record-event.v4.json").read_text(encoding="utf-8"))["$defs"]
        self.assertEqual(set(defs["EffectSlotAppliedPayload"]["properties"]), set(extract.ALLOWED["EFFECT_SLOT_APPLIED"]))
        for citation in extract.ALLOWED["EFFECT_SLOT_APPLIED"].values():
            self.assertIn("record-event.v4 $defs/EffectSlotAppliedPayload", citation)

    def test_the_released_event_lists_exactly_the_six_members_its_contract_defines(self) -> None:
        defs = json.loads(Path("contracts/schemas/record-event.v4.json").read_text(encoding="utf-8"))["$defs"]
        self.assertEqual(set(defs["EffectSlotReleasedPayload"]["properties"]), set(extract.ALLOWED["EFFECT_SLOT_RELEASED"]))

    def test_two_applied_effects_in_one_slot_trip_one_remedy_on_the_record_as_stored(self) -> None:
        reserved_slot = stored(1, "EFFECT_SLOT_RESERVED", slot_key="slot-1", slot_epoch=1, grant_id=GRANT, capability_id="cap-correct")
        self.assertEqual({**{g: None if g in ("NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE") else 0 for g in GATES}, "ONE_REMEDY_PER_EFFECT": 1}, trips([reserved_slot, stored_applied(2), stored_applied(3)]))  # A1658: a governed write with no EFFECT_SLOT_DISPATCHED leaves the three dispatch gates not evaluated

    def test_one_applied_effect_per_slot_is_evaluated_to_zero_not_blank(self) -> None:
        reserved_slot = stored(1, "EFFECT_SLOT_RESERVED", slot_key="slot-1", slot_epoch=1, grant_id=GRANT, capability_id="cap-correct")
        self.assertEqual({g: None if g in ("NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE") else 0 for g in GATES}, trips([reserved_slot, stored_applied(2)]))

    def test_an_applied_event_with_no_slot_in_the_record_is_blank_not_zero(self) -> None:
        bad = stored(2, "EFFECT_SLOT_APPLIED", slot_epoch=1, grant_id=GRANT, capability_id="cap-correct", finding_id=FINDING)
        self.assertIsNone(trips([stored_applied(1), bad])["ONE_REMEDY_PER_EFFECT"])

    def test_a_dispatch_as_stored_before_minor_4_6_leaves_the_three_dispatch_gates_not_evaluated(self) -> None:
        d = stored(2, "EFFECT_SLOT_DISPATCHED", slot_key="slot-1", slot_epoch=1, grant_id=GRANT, capability_id="cap-correct")
        got = trips([stored(1, "EFFECT_SLOT_RESERVED", slot_key="slot-1", slot_epoch=1, grant_id=GRANT, capability_id="cap-correct"), d])
        self.assertEqual({g: None if g in ("NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE") else 0 for g in GATES}, got)

    def test_a_release_as_stored_leaves_absence_not_evaluated(self) -> None:
        r = stored(2, "EFFECT_SLOT_RELEASED", slot_key="slot-1", slot_epoch=1, capability_id="cap-correct", grant_id=GRANT, decision_id="dec_01J000000000000000000000AA", finding_id=FINDING)
        self.assertIsNone(trips([r])["AUTHORITATIVE_ABSENCE"])

    def test_a_verdict_as_stored_is_read_from_its_document_to_evaluate_independent_verification(self) -> None:  # A1658
        doc = {"verdict": "ACHIEVED", "verdict_id": "vrd_1", "receipt_id": "rcp_1", "evidence_reads": ["evd_1"], "predicate_result": True, "verified_at": ACTED}
        self.assertEqual(0, trips([stored(2, "VERDICT", verdict=doc, reason="ok", verification_id="ver_1")])["INDEPENDENT_VERIFICATION"])
        alone = {**doc, "evidence_reads": []}
        self.assertEqual(1, trips([stored(2, "VERDICT", verdict=alone, reason="ok", verification_id="ver_1")])["INDEPENDENT_VERIFICATION"])
        missing = {k: v for k, v in doc.items() if k != "evidence_reads"}
        self.assertIsNone(trips([stored(2, "VERDICT", verdict=missing, reason="ok", verification_id="ver_1")])["INDEPENDENT_VERIFICATION"])

    def test_a_member_c2_marks_not_evaluated_is_not_read_even_when_a_payload_carries_it(self) -> None:
        d = dispatch(6, decided_at="2026-12-01T08:00:00Z", absence={"effect_absent_confirmed": True, "absent_authoritative_read_at": READ, "finality": "IRREVOCABLE", "window_closes_at": None})
        events = replaced(replaced(clean(), "EXPOSURE_RESERVED", None), "EFFECT_SLOT_DISPATCHED", d)
        self.assertEqual(only("NO_CORRECTION_WITHOUT_FINALITY", 1), trips(events))  # an IRREVOCABLE absence copied onto the dispatch is never read: the anchor on the Record decides
        self.assertEqual(DECIDED, extract_inputs(events, LATTICE)["case"]["dispatches"][0]["decided_at"])

    def test_nothing_c2_marks_not_evaluated_or_awaiting_a_writer_is_on_the_allow_list(self) -> None:
        for event_type, members in extract.NOT_READ.items():
            self.assertFalse(set(members) & set(extract.ALLOWED.get(event_type, {})), event_type)
            for member, reason in members.items():
                self.assertTrue(reason, (event_type, member))

    def test_exposure_events_under_their_contract_names_are_read(self) -> None:  # A1658: the writers are on main (noema#1488, noema#1490)
        for event_type in ("EXPOSURE_RESERVED", "EXPOSURE_RELEASED", "EXPOSURE_RECORDED"):
            self.assertIn("decision_id", extract.ALLOWED[event_type])
            self.assertRegex(extract.ALLOWED[event_type]["decision_id"], r"noema#149?[08]")
            self.assertLessEqual(set(extract.NOT_READ[event_type]), {"slot_key", "spend_tx_id", "amount_minor"})  # only the names the contract does not use are left


if __name__ == "__main__":
    unittest.main()
