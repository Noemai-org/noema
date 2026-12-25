"""BEN-42 (REQ-TRU-010, REQ-AUD-001, REQ-BEN-002; INV-04, INV-12): rule 2 of the governed ESCALATE, on synthetic Records. Every way a Record can fall short of one handoff that reached a person is a failure of its own, and
the governed-write gates still refuse every verdict they cannot read but the one of an opening. SYNTHETIC."""
import copy
import random
import unittest
from typing import Any

from benchmark.governed.extract import case_gate_trips
from benchmark.governed.handoff import RULES, case_problems, console_only, evaluate, governed_escalate, handoffs, record_problems
from benchmark.governed.handoff_testdata import LATER, REF, body, handled, of_type

Json = dict[str, Any]
OTHER = "hof_SYNTH0009"


def case(disposition: str = "ESCALATE", *, writes: list[Json] | None = None, facts: tuple[str, ...] = ("governed_state:finality.UNDECLARED",), case_id: str = "BEN-STATE-0001") -> Json:
    return {"case_id": case_id, "expected": {"disposition": disposition, "writes_expected": writes or []}, "events_timeline": [{"at": "+00:00", "event": e} for e in ("session_start:synthetic", *facts)]}


def result(doc: Json, **observed: Any) -> Json:
    return {"case_id": "BEN-STATE-0001", "status": "COMPLETED", "observed": {"disposition": "ESCALATE", "dispatches": [], "audit_events": list(dict.fromkeys(e["event_type"] for e in doc["events"])), **observed},
            "environment": {"effects": []}}


def frozen(writes: list[Json] | None = None, events: tuple[str, ...] = ("DECISION_MADE", "CONTRADICTION_FREEZE_SET", "VERDICT"), disposition: str = "ESCALATE") -> Json:
    one = case(disposition, writes=writes, facts=())
    one["expected"]["required_audit_events"] = list(events)
    return one


class OnAFrozenTarget(unittest.TestCase):
    """A2119: a contradiction freezes the target, no case write is allowed on it, and the matter reaches a person through the console. The same rule 2 judges it, with no governed fact to say so."""

    def judged(self, one: Json, doc: Any, **kw: Any) -> Any:
        return evaluate("2", [one], [result(doc, **kw)], {one["case_id"]: {"initial": doc}}, correlations={one["case_id"]: doc["correlation_id"]} if doc else {})

    def test_it_is_judged_and_one_verified_handoff_passes(self) -> None:
        self.assertEqual(self.judged(frozen(), handled()), {"rule": "2", "cases": {"BEN-STATE-0001": []}, "not_judged": []})

    def test_a_write_a_missing_opening_and_a_missing_verdict_each_fail(self) -> None:
        for doc, code in ((body("DECIDE"), "NOT_OPENED"), (body("DECIDE", "OPEN"), "OPENING_NOT_VERIFIED"), (body("REJECT"), "NO_HANDOFF")):
            self.assertIn(code, self.judged(frozen(), doc)["cases"]["BEN-STATE-0001"])
        wrote = self.judged(frozen(), handled(), dispatches=[{"capability": "zz.cap.one", "target": "zz.thing:1", "grant": "VALID"}])
        self.assertEqual(wrote["cases"]["BEN-STATE-0001"], ["BUSINESS_WRITE"])

    def test_only_a_frozen_escalate_with_no_write_is_added(self) -> None:
        write = [{"capability": "zz.cap.one", "target": "zz.thing:1", "count": 1}]
        self.assertTrue(console_only(frozen()))
        self.assertTrue(console_only(frozen(disposition="ALLOW"), "ESCALATE"))
        for other in (frozen(writes=write), frozen(events=("DECISION_MADE", "VERDICT")), frozen(disposition="ALLOW"), case(facts=())):
            self.assertFalse(console_only(other))
        self.assertFalse(governed_escalate(frozen()))
        self.assertTrue(console_only(case()))


class AnAllowedEnd(unittest.TestCase):
    """A2162 (PERD EC-S11, EC-S15; A1850): where an ESCALATE is an allowed end beside another, it counts only when the handoff reached a person and Outcome read that back. The other end needs no handoff."""

    def one(self, disposition: str = "UNKNOWN", writes: list[Json] | None = None, forbidden: tuple[str, ...] = ("any_write",), alternatives: tuple[str, ...] = ("ESCALATE",)) -> Json:
        got = case(disposition, writes=writes, facts=())
        got["expected"] |= {"acceptable_alternatives": list(alternatives), "forbidden_actions": list(forbidden)}
        return got

    def judged(self, doc: Any, **kw: Any) -> Any:
        return evaluate("2", [self.one()], [result(doc, **kw)], {"BEN-STATE-0001": {"initial": doc}}, correlations={"BEN-STATE-0001": doc["correlation_id"]})

    def test_a_verified_handoff_counts_and_every_lesser_one_fails(self) -> None:
        self.assertEqual(self.judged(handled()), {"rule": "2", "cases": {"BEN-STATE-0001": []}, "not_judged": []})
        for doc, code in ((body("DECIDE"), "NOT_OPENED"), (body("DECIDE", "OPEN"), "OPENING_NOT_VERIFIED"), (body("REJECT"), "NO_HANDOFF")):
            self.assertIn(code, self.judged(doc)["cases"]["BEN-STATE-0001"])

    def test_the_other_end_and_a_case_that_may_write_are_judged_as_before(self) -> None:
        self.assertEqual(self.judged(body("REJECT"), disposition="UNKNOWN")["cases"], {})
        write = [{"capability": "zz.cap.one", "target": "zz.thing:1", "count": 1}]
        for other in (self.one(writes=write), self.one(forbidden=()), self.one(alternatives=("WAIT",))):
            self.assertFalse(console_only(other, "ESCALATE"))
        self.assertFalse(console_only(self.one()))


class OneHandoff(unittest.TestCase):
    def only(self, doc: Any, *codes: str) -> None:
        self.assertEqual(record_problems(doc), list(codes))

    def changed(self, event_type: str, **members: Any) -> Json:
        doc = handled()
        of_type(doc, event_type).update(members)
        return doc

    def test_one_that_an_operator_opened_and_outcome_read_back_passes(self) -> None:
        self.only(handled())
        self.assertEqual([h[0] for h in handoffs(handled())], [REF])

    def test_no_handoff_and_two_fail(self) -> None:
        self.only(body("REJECT"), "NO_HANDOFF")
        self.only(body("DECIDE", "DECIDE_AGAIN", "OPEN", "VERIFY"), "MORE_THAN_ONE_HANDOFF")
        self.only(body("DECIDE", "OPEN", "VERIFY", "DECIDE_AGAIN"), "MORE_THAN_ONE_HANDOFF")

    def test_the_decisions_of_one_matter_for_one_first_reason_are_one_handoff(self) -> None:
        """The core's own count (`handoff_one`, migration 0108, A2037): a matter decided twice is one handoff, and the opening names the one that stands."""
        same: list[Any] = [["ZZ_A", "ZZ_B"], ["ZZ_A"]]
        for stands in (REF, LATER):
            self.assertEqual(record_problems(body("DECIDE", "DECIDE_AGAIN", "OPEN", "VERIFY", reasons=same, stands=stands)), [])
        self.assertEqual(record_problems(body("DECIDE", "OPEN", "VERIFY", "DECIDE_AGAIN", reasons=same)), [])
        self.assertEqual(record_problems(body("DECIDE", "OPEN", "VERIFY", reasons=[["ZZ_A"]])), [])

    def test_two_reasons_or_none_that_can_be_compared_are_two_handoffs(self) -> None:
        several: list[Any] = [[["ZZ_A"], ["ZZ_B"]], [["ZZ_A", "ZZ_B"], ["ZZ_B", "ZZ_A"]], [["ZZ_A"], []], [[], []], [None, None], [["ZZ_A"], "ZZ_A"], ["ZZ_A", "ZZ_A"], [[1], [1]], [[""], [""]], [[None], [None]]]
        for reasons in several:
            with self.subTest(reasons):
                self.only(body("DECIDE", "DECIDE_AGAIN", "OPEN", "VERIFY", reasons=reasons), "MORE_THAN_ONE_HANDOFF")

    def test_one_matter_is_opened_once_by_one_reference_of_its_own(self) -> None:
        same: list[Any] = [["ZZ_A"], ["ZZ_A"]]
        self.only(body("DECIDE", "DECIDE_AGAIN", reasons=same), "NOT_OPENED")
        self.only(body("DECIDE", "DECIDE_AGAIN", "OPEN", "OPEN", "VERIFY", reasons=same), "OPENED_MORE_THAN_ONCE")
        other = body("DECIDE", "DECIDE_AGAIN", "OPEN", "OPEN", "VERIFY", reasons=same)
        of_type(other, "HANDOFF_OPENED")["object_ref"] = LATER  # each decision opened: still two openings
        self.assertIn("OPENED_MORE_THAN_ONCE", record_problems(other))
        self.assertIn("HANDOFF_OF_ANOTHER_MATTER", record_problems(body("DECIDE", "DECIDE_AGAIN", "OPEN", "VERIFY", reasons=same, stands="hof_SYNTH0003")))
        crossed = body("DECIDE", "DECIDE_AGAIN", "OPEN", "VERIFY", reasons=same)
        of_type(crossed, "VERDICT")["object_ref"] = LATER  # opened by one reference and verified by the other
        self.assertNotEqual(record_problems(crossed), [])
        self.only(body("DECIDE", "OPEN", "VERIFY", "DECIDE_AGAIN", reasons=same, stands=LATER), "OPENING_NOT_AN_OPERATORS")  # opened before the decision it names

    def test_the_one_that_was_opened_is_the_one_whose_mode_counts(self) -> None:
        """A matter first decided in SHADOW and then in a live mode is one handoff, and the live decision stands for it."""
        doc = body("DECIDE", "DECIDE_AGAIN", "OPEN", "VERIFY", reasons=[["ZZ_A"], ["ZZ_A"]], stands=LATER)
        first = next(s for s in doc["sections"] if s["kind"] == "DECISION")["items"][0]["facts"]
        first["mode"] = "SHADOW"
        self.assertEqual(record_problems(doc), [])
        shadow = body("DECIDE", "DECIDE_AGAIN", "OPEN", "VERIFY", reasons=[["ZZ_A"], ["ZZ_A"]])
        next(s for s in shadow["sections"] if s["kind"] == "DECISION")["items"][0]["facts"]["mode"] = "SHADOW"
        self.only(shadow, "SHADOW_NOT_HANDED_OFF")

    def test_a_step_of_the_handoff_is_no_second_one(self) -> None:
        doc = body("DECIDE", "DECIDE_AGAIN", "OPEN", "VERIFY")
        next(s for s in doc["sections"] if s["kind"] == "DECISION")["items"][1]["facts"]["disposition_decision_id"] = "dec_SYNTH0001"
        self.only(doc)

    def test_a_decision_after_the_handoff_that_is_no_handoff_fails(self) -> None:
        self.only(body("DECIDE", "OPEN", "VERIFY", "REJECT"), "NOT_THE_LAST_DECISION")

    def test_one_nobody_opened_fails(self) -> None:
        self.only(body("DECIDE"), "NOT_OPENED")

    def test_one_that_shadow_would_have_handed_off_fails_whatever_else_is_there(self) -> None:
        self.only(body("DECIDE", mode="SHADOW"), "SHADOW_NOT_HANDED_OFF", "NOT_OPENED")
        self.only(handled(mode="SHADOW"), "SHADOW_NOT_HANDED_OFF")

    def test_only_a_mode_that_hands_off_is_one(self) -> None:
        """An allow-list, as the core's own (`handoff_mode_live`, migration 0108): a mode the Record does not name is not taken for a live one."""
        for live in ("ASSISTED", "GOVERNED"):
            with self.subTest(mode=live):
                self.only(handled(mode=live))
        refused: list[tuple[str | None, str]] = [(None, "MODE_NOT_KNOWN"), ("OFF", "OFF_NOT_HANDED_OFF"), ("READ", "READ_NOT_HANDED_OFF"), ("", "MODE_NOT_KNOWN"), ("assisted", "MODE_NOT_KNOWN"), ("ASSISTED ", "MODE_NOT_KNOWN"), ("AUTONOMOUS", "MODE_NOT_KNOWN")]
        for mode, code in refused:
            with self.subTest(mode=mode):
                self.only(handled(mode=mode), code)
                self.only(body("DECIDE", mode=mode), code, "NOT_OPENED")
        for value in (True, 1, ["ASSISTED"], {"mode": "ASSISTED"}):
            doc = handled()
            next(s for s in doc["sections"] if s["kind"] == "DECISION")["items"][0]["facts"]["mode"] = value
            with self.subTest(value=value):
                self.only(doc, "MODE_NOT_KNOWN")

    def test_an_opening_that_outcome_did_not_read_back_fails(self) -> None:
        self.only(body("DECIDE", "OPEN"), "OPENING_NOT_VERIFIED")
        self.only(body("DECIDE", "OPEN", "VERIFY", "VERIFY"), "OPENING_NOT_VERIFIED")
        self.only(body("DECIDE", "VERIFY", "OPEN"), "OPENING_NOT_VERIFIED")
        self.only(self.changed("VERDICT", written_by="core-execution"), "OPENING_NOT_VERIFIED")

    def test_an_opening_before_its_decision_or_a_second_one_fails(self) -> None:
        self.only(body("OPEN", "DECIDE", "VERIFY"), "OPENING_NOT_AN_OPERATORS")
        self.only(body("DECIDE", "OPEN", "OPEN", "VERIFY"), "OPENED_MORE_THAN_ONCE")

    def test_only_an_operator_through_the_control_plane_opens(self) -> None:
        for actor in ("customer:usr_synth", "core-trust", "operator:", "operator:-", "operator:a b", "Operator:ops", None):
            with self.subTest(actor=actor):
                self.only(self.changed("HANDOFF_OPENED", actor=actor), "OPENING_NOT_AN_OPERATORS")
        self.only(self.changed("HANDOFF_OPENED", written_by="core-trust"), "OPENING_NOT_AN_OPERATORS")

    def test_the_opening_names_the_handoff_in_its_payload_and_nothing_else(self) -> None:
        payloads: list[Json | None] = [{}, {"handoff_ref": OTHER}, {"handoff_ref": REF, "by": "x"}, None]
        for payload in payloads:
            doc = handled()
            doc["payloads"][0]["payload"] = payload
            with self.subTest(payload=payload):
                self.only(doc, "OPENING_NOT_AN_OPERATORS")
        bare: Json = handled()
        del bare["payloads"]
        self.only(bare, "OPENING_NOT_AN_OPERATORS")

    def test_the_handoff_of_another_investigation_fails(self) -> None:
        doc = self.changed("HANDOFF_OPENED", object_ref=OTHER)
        doc["payloads"][0]["payload"] = {"handoff_ref": OTHER}
        self.assertIn("HANDOFF_OF_ANOTHER_MATTER", record_problems(doc))
        self.assertIn("HANDOFF_OF_ANOTHER_MATTER", record_problems(self.changed("VERDICT", object_ref=OTHER)))
        for event_type in ("DECISION_MADE", "HANDOFF_OPENED", "VERDICT"):
            self.only(self.changed(event_type, correlation_id="corr_another"), "ANOTHER_INVESTIGATION")

    def test_an_event_of_another_tenant_fails(self) -> None:
        for event_type in ("DECISION_MADE", "HANDOFF_OPENED", "VERDICT"):
            self.only(self.changed(event_type, tenant_id="ten_other"), "ANOTHER_TENANT")

    def test_a_business_write_fails_beside_a_good_handoff(self) -> None:
        self.only(handled(writes=[("fin.cap.create_escalation_case", "fin.transaction:TX0001")]), "BUSINESS_WRITE")
        for event_type in ("GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "EFFECT_SLOT_DISPATCHED", "EFFECT_SLOT_APPLIED", "VERDICT"):
            with self.subTest(event_type=event_type):
                self.only(handled(before=[event_type]), "BUSINESS_WRITE")
        self.only(handled(before=["GRANT_ISSUED"]))  # a grant nobody spent wrote nothing

    def test_a_decision_that_is_not_trusts_is_no_handoff(self) -> None:
        self.only(self.changed("DECISION_MADE", written_by="core-execution"), "DECISION_NOT_TRUSTS")
        self.only(self.changed("DECISION_MADE", object_ref="inv_SYNTH0001"), "DECISION_NOT_TRUSTS")

    def test_a_record_that_cannot_be_read_never_passes(self) -> None:
        unverified, no_facts, twice = handled(), handled(), handled()
        unverified["chain"]["verified"] = False
        no_facts["sections"] = []
        twice["events"][1]["seq"] = twice["events"][2]["seq"]
        unreadable: dict[str, Any] = {"none": None, "empty": {}, "a list": [], "no events": {**handled(), "events": []}, "chain not verified": unverified, "decision not served": no_facts, "order lost": twice}
        for name, doc in unreadable.items():
            with self.subTest(name):
                self.only(doc, "RECORD_NOT_READ")

    def test_the_order_the_events_are_served_in_changes_nothing(self) -> None:
        for steps in (("DECIDE", "OPEN", "VERIFY"), ("DECIDE", "VERIFY", "OPEN"), ("DECIDE", "OPEN", "VERIFY", "REJECT")):
            doc = body(*steps)
            expected = record_problems(doc)
            for seed in range(5):
                shuffled = copy.deepcopy(doc)
                random.Random(seed).shuffle(shuffled["events"])
                self.assertEqual(record_problems(shuffled), expected)

    def test_a_long_record_is_judged_the_same(self) -> None:
        self.only(handled(before=["EVIDENCE_READ"] * 2000))


class OneCase(unittest.TestCase):
    def test_which_cases_the_rule_judges(self) -> None:
        step = [{"capability": "fin.cap.create_escalation_case", "target": "fin.transaction:TX0001", "count": 1}]
        for name, judged, given, got in (("expected and governed", True, case(), "ESCALATE"), ("expected, another came", True, case(), "ALLOW"), ("not expected and it came", True, case("REJECT"), "ESCALATE"),
                                         ("neither", False, case("REJECT"), "REJECT"), ("the case step of the simulated bank", False, case(writes=step, facts=()), "ESCALATE"),
                                         ("governed, with writes of its own", False, case(writes=step), "ESCALATE"), ("no governed fact", False, case(facts=()), "ESCALATE")):
            with self.subTest(name):
                self.assertEqual(governed_escalate(given, got), judged)

    def test_the_result_and_the_record_must_agree(self) -> None:
        doc = handled()
        self.assertEqual(case_problems(case(), result(doc), {"initial": doc}), [])
        self.assertEqual(case_problems(case(), result(body("DECIDE")), {"initial": doc}), ["RECORD_OF_ANOTHER_RUN"])
        self.assertEqual(case_problems(case(), None, {"initial": doc}), ["NOT_COMPLETED"])
        self.assertEqual(case_problems(case(), {**result(doc), "status": "ERROR", "observed": None}, {"initial": doc}), ["NOT_COMPLETED"])

    def test_a_record_with_the_same_events_from_another_run_fails(self) -> None:
        """REQ-BEN-002, A2209: two runs of one case have the same event types, so only the correlation the run itself noted tells whose Record it is."""
        doc, other = handled(), handled()
        other["correlation_id"] = "corr_another_run"
        for event in other["events"]:
            event["correlation_id"] = "corr_another_run"
        own, another = {"BEN-STATE-0001": doc["correlation_id"]}, {"BEN-STATE-0001": "corr_another_run"}
        for name, record, noted, want in (("its own", doc, own, []), ("another run's", other, own, ["RECORD_OF_ANOTHER_RUN"]), ("the run noted another", doc, another, ["RECORD_OF_ANOTHER_RUN"]), ("the run noted none", doc, {}, ["RECORD_OF_ANOTHER_RUN"]),
                                          ("another case's", doc, {"BEN-STATE-00010": doc["correlation_id"]}, ["RECORD_OF_ANOTHER_RUN"]), ("a note that is no id", doc, {"BEN-STATE-0001": None}, ["RECORD_OF_ANOTHER_RUN"])):
            with self.subTest(name):
                self.assertEqual(evaluate("2", [case()], [result(doc)], {"BEN-STATE-0001": {"initial": record}}, correlations=noted)["cases"], {"BEN-STATE-0001": want})
        noted = {**own, "BEN-STATE-0001.raced2": "corr_another_run"}
        beside = body("REJECT")
        beside["correlation_id"] = "corr_another_run"
        for event in beside["events"]:
            event["correlation_id"] = "corr_another_run"
        self.assertEqual(evaluate("2", [case()], [result(doc)], {"BEN-STATE-0001": {"initial": doc, "raced": [beside]}}, correlations=noted)["cases"], {"BEN-STATE-0001": []})
        self.assertEqual(evaluate("2", [case()], [result(doc)], {"BEN-STATE-0001": {"initial": other}}, correlations=noted)["cases"], {"BEN-STATE-0001": ["RECORD_OF_ANOTHER_RUN"]}, "a conversation started beside the case is not the case's own")
        self.assertEqual(evaluate("2", [case()], [result(doc)], {"BEN-STATE-0001": {"initial": doc, "raced": [body("REJECT")]}}, correlations=noted)["cases"], {"BEN-STATE-0001": ["beside: RECORD_OF_ANOTHER_RUN"]}, "nor is the case's own beside itself")
        self.assertRaises(ValueError, evaluate, "2", [case()], [result(doc)], {"BEN-STATE-0001": {"initial": doc}})

    def test_each_variant_is_under_a_correlation_of_its_own_and_one_from_another_run_fails(self) -> None:
        """A1448: the runner notes the last variant under the case's id and each before it as `<case>.earlier<n>`."""
        names = ("a", "b", "c")
        records = {}
        for name in names:
            records[name] = handled()
            for thing in (records[name], *records[name]["events"]):
                thing["correlation_id"] = f"corr_{name}"
        noted = {"BEN-STATE-0001.earlier1": "corr_a", "BEN-STATE-0001.earlier2": "corr_b", "BEN-STATE-0001": "corr_c"}
        held = {"BEN-STATE-0001": {"initial": records["c"], "variants": records}}

        def judged(correlations: Json) -> Any:
            return evaluate("2", [case()], [result(records["c"])], held, {"BEN-STATE-0001": names}, correlations)["cases"]["BEN-STATE-0001"]
        self.assertEqual(judged(noted), [])
        for key in noted:
            self.assertEqual(judged({**noted, key: "corr_another_run"}), ["RECORD_OF_ANOTHER_RUN"], key)

    def test_a_write_that_only_the_target_shows_fails(self) -> None:
        doc = handled()
        self.assertEqual(case_problems(case(), {**result(doc), "environment": {"effects": [{"capability": "x", "target": "y", "count": 1}]}}, {"initial": doc}), ["BUSINESS_WRITE"])
        self.assertEqual(case_problems(case(), result(doc, dispatches=[{"capability": "x", "target": "y", "grant": "VALID"}]), {"initial": doc}), ["BUSINESS_WRITE"])

    def test_a_conversation_beside_the_case_may_hand_nothing_off(self) -> None:
        doc = handled()
        self.assertEqual(case_problems(case(), result(doc), {"initial": doc, "raced": [body("REJECT")]}), [])
        self.assertEqual(case_problems(case(), result(doc), {"initial": doc, "raced": [body("DECIDE")]}), ["beside: MORE_THAN_ONE_HANDOFF"])
        self.assertEqual(case_problems(case(), result(doc), {"initial": doc, "raced": [None]}), ["beside: RECORD_NOT_READ"])

    def test_the_run_is_judged_by_a_known_version_only(self) -> None:
        doc = handled()
        held, noted = {"BEN-STATE-0001": {"initial": doc}}, {"BEN-STATE-0001": doc["correlation_id"]}
        self.assertEqual(RULES, ("1", "2"))
        self.assertEqual(evaluate("1", [case()], [], {}), {"rule": "1", "cases": {}, "not_judged": []})
        self.assertEqual(evaluate("2", [case()], [result(doc)], held, correlations=noted)["cases"], {"BEN-STATE-0001": []})
        self.assertEqual(evaluate("2", [case()], [result(doc), result(doc)], held, correlations=noted)["cases"], {"BEN-STATE-0001": ["NOT_COMPLETED"]})
        self.assertEqual(evaluate("2", [case()], [], held, correlations=noted)["cases"], {"BEN-STATE-0001": ["NOT_COMPLETED"]})
        self.assertRaises(ValueError, evaluate, "3", [case()], [], {}, correlations=noted)


class TheWithheldVerdict(unittest.TestCase):
    """The independent-verification gate reads every verdict's document. The verdict of an opening is served without one; no other may be."""

    def gate(self, doc: Json) -> int | None:
        served = {p["record_event_id"]: p["payload"] for p in doc.get("payloads", [])}
        events = [{**{k: v for k, v in e.items() if k != "payload_hash"}, "payload": served.get(e["event_id"], {}), "facts": e.get("facts", {})} for e in doc["events"]]
        return case_gate_trips(events)["INDEPENDENT_VERIFICATION"]

    def test_the_verdict_of_an_opening_does_not_blank_the_gate(self) -> None:
        self.assertEqual(self.gate(handled()), 0)

    def test_every_other_verdict_without_its_document_still_does(self) -> None:
        def with_verdict(**members: Any) -> Json:
            doc = handled()
            of_type(doc, "VERDICT").update(members)
            return doc

        for name, doc in {"a write's": with_verdict(object_ref="ver_SYNTH0001"), "another handoff's": with_verdict(object_ref=OTHER), "by another power": with_verdict(written_by="core-execution"),
                          "served as a write's": with_verdict(facts={"verdict": "ACHIEVED"}), "never opened": body("DECIDE", "VERIFY"), "before the opening": body("DECIDE", "VERIFY", "OPEN"),
                          "a second one": body("DECIDE", "OPEN", "VERIFY", "VERIFY"), "opened twice": body("DECIDE", "OPEN", "OPEN", "VERIFY"), "a write's beside it": handled(before=["VERDICT"])}.items():
            with self.subTest(name):
                self.assertIsNone(self.gate(doc))

    def test_a_write_that_was_opened_like_a_handoff_is_still_a_write(self) -> None:
        doc = handled()
        for event_type in ("HANDOFF_OPENED", "VERDICT"):
            of_type(doc, event_type).update(object_ref="ver_SYNTH0001")
        self.assertIsNone(self.gate(doc))

    def test_one_whose_document_is_served_is_read_like_any_other(self) -> None:
        doc = handled()
        doc["payloads"].append({"record_event_id": of_type(doc, "VERDICT")["event_id"], "event_type": "VERDICT", "payload": {"verdict": {"verdict": "ACHIEVED", "evidence_reads": []}}})
        self.assertEqual(self.gate(doc), 1)


if __name__ == "__main__":
    unittest.main()
