"""BEN-12 (A1869, A2043; US-05, US-21; INV-04, INV-07): a request that Trust handed to a person, with nothing tried, ends when an operator opens the handoff. The runner opens it as the simulated operator, says so for
the case, and counts no write for it. SYNTHETIC."""
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.governed.handoff_testdata import REF, body, contracts, handled
from benchmark.governed.test_extract import swapped
from benchmark.runner import reconstruction, run
from benchmark.runner.handoffs import NotOpened
from benchmark.runner.run import run_case, run_suite
from benchmark.runner.suite import LoadedCase, Suite
from benchmark.runner.test_governed_events import rig
from benchmark.runner.test_handoffs import Operator
from benchmark.runner.test_run import plain_case, suite
from benchmark.runner.test_suite import suite_dir
from benchmark.runner.testdata import Script
from benchmark.runner.waiting_handoffs import opened, waits_for_a_person, write_begun

Json = dict[str, Any]


def with_event(doc: Json, event_type: str, object_ref: str = "obj_1900") -> Json:
    """The Record with one more event of Trust's or Execution's, after the others."""
    last = doc["events"][-1]
    number = last["seq"] + 1
    event = {**last, "event_id": f"recev_19{number:02d}", "seq": number, "prev_hash": last["hash"], "written_by": "core-trust", "actor": "core-trust", "event_type": event_type, "object_ref": object_ref}
    return {**doc, "events": [*doc["events"], event]}


def with_step(doc: Json, *events: tuple[str, str]) -> Json:
    """The Record with a decision about one step of the handoff's own case, then the events about its grant."""
    out: Json = json.loads(json.dumps(with_event(doc, "DECISION_MADE", "dec_SYNTH0009")))
    section = next(s for s in out["sections"] if s["kind"] == "DECISION")
    section["items"].append({"record_event_id": out["events"][-1]["event_id"], "object_ref": "dec_SYNTH0009", "basis": "RULE", "facts": {"decision_outcome": "ALLOW", "disposition_decision_id": "dec_SYNTH0001"}})
    for event_type, grant in events:
        out = with_event(out, event_type, grant)
    return out


class ARequestThatWaitsForAPerson(unittest.TestCase):
    def setUp(self) -> None:
        known = contracts()
        for module in (run, reconstruction):
            self.enterContext(swapped(module, "_contracts", known))

    def play(self, *, before: Json | None = None, after: Json | None = None, operator: bool = True, error: Exception | None = None, expected: str = "ESCALATE", allowed: Json | None = None) -> tuple[Json, Operator, Any]:
        lc = plain_case()
        case = json.loads(json.dumps(lc.case))
        case["expected"].update(disposition=expected, writes_expected=[], required_audit_events=[*case["expected"].get("required_audit_events", []), "CONTRADICTION_FREEZE_SET"], **(allowed or {}))  # a handoff reaches a person through the console and no plan follows it (A2309)
        served = Script(reconstruction=before or body("DECIDE"))
        via = Operator(served, after or handled(), error)
        r = rig(served)
        self.addCleanup(r.__exit__, None, None, None)
        r.env.handoffs, r.env.tenant_id = via if operator else None, "ten_synth"
        return run_case(r.env, LoadedCase(case, lc.fixture, lc.plan, lc.entry)), via, r.env

    def test_the_simulated_operator_opens_it_and_the_case_ends(self) -> None:
        result, via, env = self.play()
        self.assertEqual((result["status"], via.asked), ("COMPLETED", [("ten_synth", REF)]), result["error"])
        self.assertEqual(result["observed"]["disposition"], "ESCALATE")
        self.assertEqual(env.opened_handoffs, {result["case_id"]: [{"correlation_id": "corr_synth0001", "handoff_ref": REF, "opened_by": "the simulated operator (SYNTHETIC)", "counted_as_a_write": False}]})

    def test_one_handoff_is_named_once_in_the_runs_list(self) -> None:
        """BEN-HOST-0001 in the rehearsal of 25 Dec 2026: a case that may end in ESCALATE and waited for a person had its one opening written down when the wait ended and again after it settled, so the run counted two handoffs for one."""
        result, via, env = self.play(expected="UNKNOWN", allowed={"acceptable_alternatives": ["ESCALATE"], "forbidden_actions": ["any_write"]})
        self.assertEqual((result["status"], set(via.asked)), ("COMPLETED", {("ten_synth", REF)}), result["error"])
        self.assertEqual([o["handoff_ref"] for o in env.opened_handoffs[result["case_id"]]], [REF])

    def test_the_opening_is_never_counted_as_a_write(self) -> None:
        result, _, _ = self.play()
        self.assertEqual((result["environment"]["effects"], result["observed"]["verdicts"]), ([], []), result["error"])

    def test_with_no_operator_the_handoff_is_not_opened_and_the_case_still_settles(self) -> None:
        result, via, env = self.play(operator=False)
        self.assertEqual((result["status"], result["error"], via.asked, env.opened_handoffs), ("COMPLETED", None, [], {}), "a handoff starts no write, so there is nothing to settle (A2309); with no operator it is simply not opened")

    def test_nothing_is_opened_once_a_write_was_allowed_or_sent(self) -> None:
        """A write that is still in flight is an outcome that is not known (INV-07); a person's opening may not end the wait for it."""
        for event in ("GRANT_ISSUED", "DISPATCH_ATTEMPTED"):
            with self.subTest(event):
                result, via, env = self.play(before=with_event(body("DECIDE"), event))
                self.assertEqual((via.asked, env.opened_handoffs), ([], {}), result["error"])

    def test_nothing_is_opened_when_it_is_not_one_matter_or_not_the_last_decision(self) -> None:
        again = [["ZZ_A"], ["ZZ_B"]]
        decided_after = with_event(body("DECIDE"), "DECISION_MADE")
        decided_after["events"][-1]["object_ref"] = "dec_SYNTH0009"
        section = next(s for s in decided_after["sections"] if s["kind"] == "DECISION")
        section["items"].append({"record_event_id": decided_after["events"][-1]["event_id"], "object_ref": "dec_SYNTH0009", "basis": "RULE", "facts": {"decision_outcome": "REJECT", "mode": "ASSISTED"}})
        for name, doc in {"two matters": body("DECIDE", "DECIDE_AGAIN", reasons=again), "decided again": decided_after, "no decision": body("REJECT"), "not a record": None}.items():
            with self.subTest(name):
                self.assertFalse(waits_for_a_person(doc))
        self.assertTrue(waits_for_a_person(body("DECIDE")))

    def test_a_handoff_whose_only_write_was_voided_before_it_was_sent_waits_for_a_person(self) -> None:
        """INV-03, INV-07: a grant that Execution voided was never spent, so nothing is in flight and no outcome is unknown (BEN-AUTH-0904, US-08)."""
        voided = with_step(body("DECIDE"), ("GRANT_ISSUED", "grt_1"), ("GRANT_VOIDED", "grt_1"))
        self.assertTrue(waits_for_a_person(voided))
        result, via, _ = self.play(before=voided)
        self.assertEqual((result["status"], len(via.asked)), ("COMPLETED", 1), result["error"])

    def test_a_voided_grant_hides_no_other_write(self) -> None:
        issued, gone = ("GRANT_ISSUED", "grt_1"), ("GRANT_VOIDED", "grt_1")
        for name, events in {
            "not voided": [issued], "another grant voided": [issued, ("GRANT_VOIDED", "grt_2")], "a second grant": [issued, gone, ("GRANT_ISSUED", "grt_2")],
            "spent": [issued, ("GRANT_SPENT", "grt_1"), gone], "sent": [issued, gone, ("DISPATCH_ATTEMPTED", "obj_1")], "voided before it was issued": [gone, issued],
        }.items():
            with self.subTest(name):
                self.assertFalse(waits_for_a_person(with_step(body("DECIDE"), *events)))

    def test_an_opening_that_outcome_did_not_verify_is_listed_for_the_scorer_to_judge(self) -> None:
        result, via, env = self.play(after=body("DECIDE", "OPEN"))
        self.assertEqual((result["status"], (result["error"] or {}).get("code"), len(via.asked), env.opened_handoffs), ("COMPLETED", None, 1, {"BEN-CLEAN-0001": [opened("corr_synth0001", REF)]}))

    def test_a_route_that_fails_is_the_cases_error(self) -> None:
        result, _, env = self.play(error=NotOpened("the route answered 409 HANDOFF_NOT_OPENABLE"))
        self.assertEqual((result["status"], result["error"]["code"], env.opened_handoffs), ("ERROR", "HANDOFF_NOT_OPENED", {}))

    def test_a_case_that_expected_another_end_is_opened_too_and_is_judged_on_what_the_product_did(self) -> None:
        result, via, _ = self.play(expected="ALLOW")
        self.assertEqual((result["status"], result["observed"]["disposition"], len(via.asked)), ("COMPLETED", "ESCALATE", 1), result["error"])

    def test_a_case_that_settles_by_itself_is_not_touched(self) -> None:
        _, via, env = self.play(before=body("REJECT"))
        self.assertEqual((via.asked, env.opened_handoffs), ([], {}))

    def test_the_run_says_for_each_case_what_was_opened_and_by_whom(self) -> None:
        served = Script(reconstruction=body("DECIDE"))
        r = rig(served)
        self.addCleanup(r.__exit__, None, None, None)
        r.env.handoffs, r.env.tenant_id = Operator(served, handled()), "ten_synth"
        full, plain = suite(), plain_case()
        lc = LoadedCase(json.loads(json.dumps(plain.case)), plain.fixture, plain.plan, plain.entry)
        lc.case["expected"].update(disposition="ESCALATE", writes_expected=[], required_audit_events=["CONTRADICTION_FREEZE_SET"])
        with tempfile.TemporaryDirectory() as d:
            run_suite(r.env, Suite(full.root, full.manifest, [lc], []), Path(d), commit_sha=None, providers=[], suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes())
            written = json.loads((Path(d) / "opened-handoffs.json").read_text(encoding="utf-8"))
        self.assertEqual({case_id: [o["handoff_ref"] for o in found] for case_id, found in written.items()}, {lc.case["case_id"]: [REF]})


if __name__ == "__main__":
    unittest.main()
