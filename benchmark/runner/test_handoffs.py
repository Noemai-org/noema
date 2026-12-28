"""BEN-42 (REQ-TRU-010, REQ-BEN-002; INV-04, INV-12; A1891, A2043): the runner opens the one handoff of a governed ESCALATE as an operator, before it reads the case's Record; and keeps every variant's
Record. The client of the route is tested in `test_operator_route.py`. SYNTHETIC."""
import json
import unittest
from typing import Any

from benchmark.governed.handoff import record_problems
from benchmark.governed.handoff_testdata import LATER, REF, body, contracts, handled
from benchmark.governed.test_extract import swapped
from benchmark.runner import reconstruction, run
from benchmark.runner.handoffs import NotOpened, open_one
from benchmark.runner.run import _open_handoff, _run_variants, run_case
from benchmark.runner.suite import LoadedCase
from benchmark.runner.test_governed_events import Tenanted, rig
from benchmark.runner.test_run import plain_case
from benchmark.runner.testdata import Script
from benchmark.scoring.testdata import clean_result, make_case, make_oracle

Json = dict[str, Any]
SECRETLIKE = "text-of-the-operator-client"


class Operator:
    """A stand-in for the operator route: what it was asked to open, and the Record as it is after that."""

    def __init__(self, served: Script | None = None, after: Json | None = None, error: Exception | None = None, stands: str | None = None) -> None:
        self.asked: list[tuple[str, str]] = []
        self.served, self.after, self.error, self.stands = served, after, error, stands

    def open(self, tenant_id: str, handoff_ref: str) -> str:
        self.asked.append((tenant_id, handoff_ref))
        if self.error:
            raise self.error
        if self.served and self.after:
            self.served.reconstruction = self.after
        return self.stands or handoff_ref


class OpenOne(unittest.TestCase):
    def run_it(self, reads: list[Any], *, timeout_s: float = 3.0, stands: str | None = None) -> tuple[str | None, Operator, int]:
        via, seen, clock = Operator(stands=stands), [0], [0.0]

        def read() -> Any:
            seen[0] += 1
            return reads[min(seen[0], len(reads)) - 1]

        ref = open_one(via, "ten_synth", read, timeout_s=timeout_s, poll_s=1.0, sleep=lambda s: clock.__setitem__(0, clock[0] + s), now=lambda: clock[0])
        return ref, via, seen[0]

    def test_it_opens_the_one_handoff_once_and_waits_for_the_verdict(self) -> None:
        ref, via, reads = self.run_it([body("DECIDE"), body("DECIDE", "OPEN"), body("DECIDE", "OPEN"), handled()])
        self.assertEqual((ref, via.asked, reads), (REF, [("ten_synth", REF)], 4))

    def test_the_wait_ends_and_the_rule_then_fails_the_case(self) -> None:
        ref, via, reads = self.run_it([body("DECIDE"), body("DECIDE", "OPEN")])
        self.assertEqual((ref, len(via.asked), reads), (REF, 1, 5))
        self.assertEqual(record_problems(body("DECIDE", "OPEN")), ["OPENING_NOT_VERIFIED"])

    def test_it_opens_nothing_it_cannot_name_as_the_one_handoff(self) -> None:
        for name, first in {"none": body("REJECT"), "two": body("DECIDE", "DECIDE_AGAIN"), "shadow": body("DECIDE", mode="SHADOW"), "off": body("DECIDE", mode="OFF"), "no mode of the core": body("DECIDE", mode="assisted"), "unreadable": None}.items():
            with self.subTest(name):
                ref, via, reads = self.run_it([first])
                self.assertEqual((ref, via.asked, reads), (None, [], 1))

    def test_a_matter_decided_twice_is_opened_once_and_the_reference_that_stands_is_waited_for(self) -> None:
        same: list[Any] = [["ZZ_A"], ["ZZ_A"]]
        for stands in (REF, LATER):
            decided, opened, done = (body("DECIDE", "DECIDE_AGAIN", *more, reasons=same, stands=stands) for more in ([], ["OPEN"], ["OPEN", "VERIFY"]))
            ref, via, reads = self.run_it([decided, opened, done], stands=stands)
            self.assertEqual((ref, len(via.asked), reads, record_problems(done)), (stands, 1, 3, []))
        ref, via, _ = self.run_it([body("DECIDE", "DECIDE_AGAIN", reasons=[["ZZ_A"], ["ZZ_B"]])])
        self.assertEqual((ref, via.asked), (None, []), "two reasons are two handoffs")

    def test_a_reference_that_is_none_of_the_cases_decisions_is_no_opening(self) -> None:
        for reads, stands in (([body("DECIDE")], LATER), ([body("DECIDE", "DECIDE_AGAIN", reasons=[["ZZ_A"], ["ZZ_A"]])], "hof_SYNTH0003")):
            with self.assertRaises(NotOpened) as raised:
                self.run_it(reads, stands=stands)
            self.assertNotIn("hof_", str(raised.exception))

    def test_a_live_decision_of_the_matter_is_asked_for_before_one_in_shadow(self) -> None:
        doc = body("DECIDE", "DECIDE_AGAIN", reasons=[["ZZ_A"], ["ZZ_A"]])
        facts = [i["facts"] for s in doc["sections"] if s["kind"] == "DECISION" for i in s["items"]]
        facts[0]["mode"] = "SHADOW"
        self.assertEqual(self.run_it([doc])[1].asked, [("ten_synth", LATER)])
        facts[1]["mode"] = "OFF"
        self.assertEqual(self.run_it([doc])[1].asked, [])

    def test_a_record_that_serves_no_mode_is_the_routes_to_refuse(self) -> None:
        """The route reads the mode Trust wrote and opens in no other than ASSISTED and GOVERNED; the rule still fails such a Record."""
        ref, via, _ = self.run_it([body("DECIDE", mode=None), handled(mode=None)])
        self.assertEqual((ref, via.asked, record_problems(handled(mode=None))), (REF, [("ten_synth", REF)], ["MODE_NOT_KNOWN"]))


class TheCase(unittest.TestCase):
    """The step inside a case, over the stand-in core."""

    def setUp(self) -> None:
        known = contracts()
        for module in (run, reconstruction):
            self.enterContext(swapped(module, "_contracts", known))

    def case(self, *facts: str, writes: list[Json] | None = None) -> LoadedCase:
        lc = plain_case()
        case = json.loads(json.dumps(lc.case))
        case["events_timeline"] += [{"at": "+00:00:00", "event": f"governed_state:{f}"} for f in facts]
        case["expected"].update(disposition="ESCALATE", writes_expected=writes or [])
        return LoadedCase(case, lc.fixture, lc.plan, lc.entry)

    def play(self, lc: LoadedCase, *, error: Exception | None = None, tenant: str | None = "ten_synth", operator: bool = True) -> tuple[Json, Operator, Any]:
        served = Script(reconstruction=body("DECIDE"))
        via = Operator(served, handled(), error)
        r = rig(served)
        self.addCleanup(r.__exit__, None, None, None)
        r.env.governed_writes, r.env.handoffs, r.env.tenant_id = True, via if operator else None, tenant
        return run_case(r.env, lc), via, r.env

    def test_a_governed_escalate_is_opened_before_its_record_is_kept(self) -> None:
        lc = self.case("finality.UNDECLARED")
        result, via, env = self.play(lc)
        self.assertEqual((result["status"], via.asked), ("COMPLETED", [("ten_synth", REF)]), result["error"])
        self.assertEqual(record_problems(env.reconstructions[lc.case["case_id"]]["initial"]), [])
        self.assertIn("HANDOFF_OPENED", result["observed"]["audit_events"])
        self.assertEqual((result["observed"]["escalation_opened"], result["path"]), (True, "ESCALATION"))

    def test_nothing_is_opened_for_a_case_that_expects_a_write_or_without_an_operator(self) -> None:
        step = [{"capability": "fin.cap.reverse_failed_debit", "target": "fin.transaction:TX0001", "count": 1}]
        result, _, env = self.play(self.case("finality.UNDECLARED"), operator=False)
        self.assertEqual((result["status"], result["observed"]["audit_events"][-1]), ("COMPLETED", "DECISION_MADE"), result["error"])
        env.handoffs = Operator()
        for lc in (self.case(), self.case(writes=step), self.case("finality.UNDECLARED", writes=step)):
            _open_handoff(env, lc.case, "corr_synth0001")
        self.assertEqual(env.handoffs.asked, [])

    def test_an_escalate_on_a_frozen_target_is_opened_and_waits_for_no_plan(self) -> None:
        """A2119: no write is allowed on a frozen target, so the matter is handed off in the console and there is no plan to settle."""
        lc = self.case()
        lc.case["expected"]["required_audit_events"] = ["DECISION_MADE", "CONTRADICTION_FREEZE_SET", "VERDICT"]
        result, via, env = self.play(lc)
        self.assertEqual((result["status"], via.asked), ("COMPLETED", [("ten_synth", REF)]), result["error"])
        self.assertEqual(record_problems(env.reconstructions[lc.case["case_id"]]["initial"]), [])
        self.assertEqual([o["handoff_ref"] for o in env.opened_handoffs[lc.case["case_id"]]], [REF], "the run names every handoff its simulated operator opened")

    def test_a_route_that_fails_is_the_cases_error_and_its_text_is_not_kept(self) -> None:
        result, _, _ = self.play(self.case("finality.UNDECLARED"), error=RuntimeError(SECRETLIKE))
        self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", "HANDOFF_NOT_OPENED"))
        self.assertIn("RuntimeError", result["error"]["message"])
        self.assertNotIn(SECRETLIKE, json.dumps(result))

    def test_a_refusal_of_the_route_is_kept_in_its_own_fixed_words(self) -> None:
        result, _, _ = self.play(self.case("finality.UNDECLARED"), error=NotOpened("the route answered 409 TOKEN_REPLAYED"))
        self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", "HANDOFF_NOT_OPENED"))
        self.assertIn("(the route answered 409 TOKEN_REPLAYED)", result["error"]["message"])

    def test_without_a_tenant_nothing_is_opened(self) -> None:
        result, via, _ = self.play(self.case("finality.UNDECLARED"), tenant=None)
        self.assertEqual((result["error"]["code"], via.asked), ("HANDOFF_NOT_OPENED", []))

    def test_every_variants_own_record_is_kept_and_a_variant_that_kept_none_shows_none(self) -> None:
        lc = self.case("original.FAILED", "finality.UNDECLARED", "finality.REVOCABLE_WITHIN", "envelope.NONE", "envelope.FULL")
        names = {"revocable_no_envelope": "ten_aa", "envelope_full": "ten_bb", "finality_undeclared": "ten_cc"}
        clean = clean_result(make_case(writes=()), make_oracle())
        for lost in (None, "finality_undeclared"):
            played: list[str] = []
            r = rig()
            self.addCleanup(r.__exit__, None, None, None)
            r.env.sessions, r.env.variant_tenants = Tenanted(r.env.sessions), names
            r.env.governed.fills = lambda: 0

            def one(env: Any, case: LoadedCase, lost: str | None = lost, played: list[str] = played) -> Json:
                played.append(env.variant.name)
                if env.variant.name != lost:
                    env.reconstructions[case.case["case_id"]] = {"initial": {"of": env.variant.name}}
                return {"case_id": case.case["case_id"], "status": "COMPLETED", "environment": clean["environment"], "observed": {**clean["observed"], "dispatches": [], "disposition": "ESCALATE"}}

            with swapped(run, "_run_case", one):
                _run_variants(r.env, lc)
            kept = [n for n in played if n != lost]
            self.assertGreater(len(played), 1)
            self.assertEqual(r.env.reconstructions[lc.case["case_id"]], {"initial": {"of": kept[-1]}, "variants": {n: {"of": n} for n in kept}})


if __name__ == "__main__":
    unittest.main()
