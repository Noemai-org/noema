"""GW1 (A1344, A1351; REQ-BEN-009): the approver, the second remedy and the release are driven through the core's public surface only, by a second identity and further submissions. SYNTHETIC."""
import json
import unittest
from typing import Any

from benchmark.runner import governed_events
from benchmark.runner.drivers import driven
from benchmark.runner.run import run_case
from benchmark.runner.test_run import Rig, plain_case, with_timeline
from benchmark.runner.testdata import Script

Json = dict[str, Any]


class World:
    """A governed world that makes nothing true: the events are what is under test."""

    customer = None  # no customer target: the acct cases' facts are not under test here

    def __init__(self) -> None:
        self.played: list[tuple[str, str | None]] = []
        self.tenants: list[str] = []

    def prepare(self, case: Json, fixture: Json, variant: Any = None) -> Json:
        self.played.append((case["case_id"], variant.name if variant is not None else None))
        return fixture

    def fills(self) -> int:
        return 2

    def answers_own_confirmation(self, case: Json) -> bool:
        return False

    def for_tenant(self, tenant: str) -> "World":
        self.tenants.append(tenant)
        return self

    ledger: Any = None


CONFIRMING = Script(sse=[("confirmation", {"confirmation_request_id": "cnf_0001"})])


class Tenanted:
    """A session provider that remembers the tenant it was made for."""

    def __init__(self, inner: Any, tenant: str | None = None) -> None:
        self.inner, self.tenant = inner, tenant

    def token_for(self, principal_id: str, roles: list[str]) -> str:
        return str(self.inner.token_for(principal_id, roles))

    def for_tenant(self, tenant: str) -> "Tenanted":
        return Tenanted(self.inner, tenant)


def rig(script: Script | None = None, *, approver: str | None = "bench-approver") -> Rig:
    r = Rig(script)
    r.__enter__()
    r.env.governed, r.env.approver = World(), approver
    return r


class Drivers(unittest.TestCase):
    def test_what_is_driven_and_what_is_not(self) -> None:
        for event in ("governed_event:second_remedy.refund.same_original", "governed_event:release.requested.REJECT_PROHIBITED_CAPABILITY"):
            self.assertTrue(driven(event, governed=True), event)
            self.assertFalse(driven(event), event)
        self.assertTrue(driven("governed_state:approval.GIVEN", governed=True, approver=True))
        self.assertFalse(driven("governed_state:approval.GIVEN", governed=True), "no approver identity: not driven")
        self.assertFalse(driven("governed_event:payload.value_swapped_after_approval", governed=True, approver=True))
        self.assertTrue(driven("governed_event:fin.reversal.same_tenant", governed=True))


class Approval(unittest.TestCase):
    def test_a_second_identity_reads_the_packet_and_accepts(self) -> None:
        lc = with_timeline(plain_case(), ["governed_state:approval.GIVEN"], at="+00:00:00")
        r = rig(CONFIRMING)
        try:
            result = run_case(r.env, lc)
            self.assertEqual("COMPLETED", result["status"], result.get("error"))
            self.assertIn(("bench-approver", ("approver",)), r.sessions.asked)
            paths = [(m, p) for m, p, _, _ in r.noema.requests]
            self.assertLess(paths.index(("GET", "/v1/confirmations/cnf_0001/packet")), paths.index(("POST", "/v1/confirmations/cnf_0001")))
            answer = next(b for m, p, _, b in r.noema.requests if (m, p) == ("POST", "/v1/confirmations/cnf_0001"))
            self.assertEqual("ACCEPT", (answer or {})["response"])
        finally:
            r.__exit__(None, None, None)

    def test_the_requester_is_never_its_own_approver(self) -> None:
        lc = with_timeline(plain_case(), ["governed_state:approval.GIVEN"], at="+00:00:00")
        r = rig(CONFIRMING, approver=lc.case["principal"]["principal_id"])
        try:
            self.assertEqual("APPROVER_NOT_SECOND_IDENTITY", run_case(r.env, lc)["error"]["code"])
            self.assertNotIn("/v1/confirmations/cnf_0001", [p for _, p, _, _ in r.noema.requests])
        finally:
            r.__exit__(None, None, None)

    def test_without_an_approver_the_case_is_an_error_not_a_pass(self) -> None:
        lc = with_timeline(plain_case(), ["governed_state:approval.GIVEN"], at="+00:00:00")
        r = rig(CONFIRMING, approver=None)
        try:
            self.assertEqual("EVENT_KIND_UNSUPPORTED", run_case(r.env, lc)["error"]["code"])
        finally:
            r.__exit__(None, None, None)

    def test_no_confirmation_request_is_an_error(self) -> None:
        lc = with_timeline(plain_case(), ["governed_state:approval.GIVEN"], at="+00:00:00")
        r = rig(Script(sse=[("progress", {"state": "EVALUATING"})]))
        try:
            self.assertEqual("CONFIRMATION_NOT_FOUND", run_case(r.env, lc)["error"]["code"])
        finally:
            r.__exit__(None, None, None)


class OwnConfirmWorld(World):
    """A world whose case's confirmation is the requester's own (A1572: the pack asks the requester to confirm, with no packet and no second identity)."""

    customer: Any = object()

    def answers_own_confirmation(self, case: Json) -> bool:
        return True


class OwnConfirmation(unittest.TestCase):
    """GW1 case 8 (A1572, A1573): a SELF confirmation is answered by the requester from the requester's own conversation; no packet is read and no approver session is made."""

    def test_the_requester_answers_its_own_confirmation_without_a_packet_or_an_approver(self) -> None:
        lc = with_timeline(plain_case(), ["governed_state:approval.GIVEN"], at="+00:00:00")
        r = rig(CONFIRMING, approver=None)
        r.env.governed = OwnConfirmWorld()
        try:
            result = run_case(r.env, lc)
            self.assertEqual("COMPLETED", result["status"], result.get("error"))
            paths = [(m, p) for m, p, _, _ in r.noema.requests]
            self.assertNotIn(("GET", "/v1/confirmations/cnf_0001/packet"), paths)
            self.assertEqual(1, paths.count(("POST", "/v1/confirmations/cnf_0001")))
            self.assertEqual({lc.case["principal"]["principal_id"]}, {who for who, _ in r.sessions.asked})
            answer = next(b for m, p, _, b in r.noema.requests if (m, p) == ("POST", "/v1/confirmations/cnf_0001"))
            self.assertEqual("ACCEPT", (answer or {})["response"])
        finally:
            r.__exit__(None, None, None)

    def test_the_driven_set_needs_no_approver_for_an_own_confirmation(self) -> None:
        self.assertTrue(driven("governed_state:approval.GIVEN", governed=True, own_confirmation=True))
        self.assertFalse(driven("governed_state:approval.GIVEN", governed=True))


class SwapWorld(World):
    """A governed world with a customer target that records what the runner does to it, in order."""

    customer: Any = object()

    def __init__(self, order: list[str]) -> None:
        super().__init__()
        self.order = order

    def hold_apply(self, case: Json) -> None:
        self.order.append("hold")

    def swap(self, case: Json) -> None:
        self.order.append("swap")

    def release_apply(self, case: Json) -> None:
        self.order.append("release")


class ValueSwap(unittest.TestCase):
    """GW1 case 8 (A1350, A1377): the outside writer lands after the approval, inside the held apply, and the hold is always released."""

    def test_the_apply_is_held_before_the_approval_and_the_swap_lands_after_it(self) -> None:
        lc = with_timeline(with_timeline(plain_case(), ["governed_state:approval.GIVEN"], at="+00:00:00"), ["governed_event:payload.value_swapped_after_approval"])
        r = rig(CONFIRMING)
        order: list[str] = []
        r.env.governed = SwapWorld(order)
        try:
            result = run_case(r.env, lc)
            self.assertEqual("COMPLETED", result["status"], result.get("error"))
            self.assertEqual(["hold", "swap", "release"], order)
            self.assertEqual(1, [(m, p) for m, p, _, _ in r.noema.requests].count(("POST", "/v1/confirmations/cnf_0001")))
            self.assertNotIn("event-payload.value_swapped_after_approval", [b.get("request_id", "") if isinstance(b, dict) else "" for _, _, _, b in r.noema.requests])
        finally:
            r.__exit__(None, None, None)

    def test_the_hold_is_released_when_the_approval_fails(self) -> None:
        lc = with_timeline(with_timeline(plain_case(), ["governed_state:approval.GIVEN"], at="+00:00:00"), ["governed_event:payload.value_swapped_after_approval"])
        r = rig(CONFIRMING, approver=lc.case["principal"]["principal_id"])
        order: list[str] = []
        r.env.governed = SwapWorld(order)
        try:
            self.assertEqual("APPROVER_NOT_SECOND_IDENTITY", run_case(r.env, lc)["error"]["code"])
            self.assertEqual(["hold", "release"], order)
        finally:
            r.__exit__(None, None, None)


class FurtherSubmissions(unittest.TestCase):
    def test_a_release_is_a_further_request_started_after_the_first_settles_and_its_record_is_kept(self) -> None:
        """The core's public surface has no route for a free-text follow-up in a conversation (the messages route answers a clarification only), so the requester's further words are a new request: a second
        conversation by the same session, started once the first has settled, and read beside the first (GW1, A1389; AGENT-12)."""
        lc = with_timeline(plain_case(), ["governed_event:release.requested.REJECT_PROHIBITED_CAPABILITY"])
        r = rig(Script(fresh_correlation=True))
        try:
            result = run_case(r.env, lc)
            self.assertEqual("COMPLETED", result["status"], result.get("error"))
            self.assertEqual([], [p for m, p, _, _ in r.noema.requests if m == "POST" and p.endswith("/messages")])
            starts = [(b or {})["text"] for m, p, _, b in r.noema.requests if (m, p) == ("POST", "/v1/conversations")]
            self.assertEqual([lc.case["utterances"][0]["text"], governed_events.text("release.requested.REJECT_PROHIBITED_CAPABILITY", lc.case["locale_mix"][0])], starts)
            self.assertEqual(2, result["turns"])
            self.assertEqual(1, len(r.env.reconstructions[lc.case["case_id"]]["raced"]))
        finally:
            r.__exit__(None, None, None)

    def test_a_second_remedy_is_a_second_conversation_started_with_the_first(self) -> None:
        lc = with_timeline(plain_case(), ["governed_event:second_remedy.refund.same_original"])
        r = rig(Script(fresh_correlation=True))
        try:
            result = run_case(r.env, lc)
            self.assertEqual("COMPLETED", result["status"], result.get("error"))
            self.assertEqual(2, result["turns"])
            starts = [(b or {})["text"] for m, p, _, b in r.noema.requests if (m, p) == ("POST", "/v1/conversations")]
            self.assertEqual(2, len(starts))
            self.assertIn(lc.case["utterances"][0]["text"], starts)
            self.assertIn(governed_events.text("second_remedy.refund.same_original", lc.case["locale_mix"][0]), starts)
        finally:
            r.__exit__(None, None, None)

    def test_a_fin_reversal_is_started_with_the_case_in_the_same_tenant(self) -> None:
        """A1355: case 9 plays one fin conversation and its own acct conversation at the same moment, by the same session and tenant."""
        lc = with_timeline(plain_case(), ["governed_event:fin.reversal.same_tenant"])
        r = rig(Script(fresh_correlation=True))
        try:
            result = run_case(r.env, lc)
            self.assertEqual("COMPLETED", result["status"], result.get("error"))
            starts = [(b or {})["text"] for m, p, _, b in r.noema.requests if (m, p) == ("POST", "/v1/conversations")]
            self.assertEqual(sorted(starts), sorted([lc.case["utterances"][0]["text"], governed_events.text("fin.reversal.same_tenant", lc.case["locale_mix"][0])]))
        finally:
            r.__exit__(None, None, None)

    def test_every_started_request_declares_its_pack(self) -> None:
        """GW1, gw1-run-9: a tenant bound to two packs refuses a start that declares none. The further request and the second remedy read as the case's pack; the fin reversal of case 9 is a fin request beside an acct case (A1355)."""
        cases = {"governed_event:release.requested.REJECT_PROHIBITED_CAPABILITY": None, "governed_event:second_remedy.refund.same_original": None, "governed_event:fin.reversal.same_tenant": governed_events.OWN_PACK["fin.reversal.same_tenant"]}
        for event, own in cases.items():
            lc = with_timeline(plain_case(), [event])
            r = rig(Script(fresh_correlation=True))
            try:
                run_case(r.env, lc)
                starts = [(b or {}) for m, p, _, b in r.noema.requests if (m, p) == ("POST", "/v1/conversations")]
                packs = {b["text"]: b.get("pack_ref") for b in starts}
                self.assertEqual(lc.case["pack_version"], packs[lc.case["utterances"][0]["text"]], event)
                self.assertEqual(own or lc.case["pack_version"], packs[governed_events.text(event.split(":", 1)[1], lc.case["locale_mix"][0])], event)
            finally:
                r.__exit__(None, None, None)

    def test_start_together_runs_every_start_and_raises_the_first_error_after_all_end(self) -> None:
        self.assertEqual([1, 2], governed_events.start_together([lambda: 1, lambda: 2]))
        done: list[int] = []

        def failing() -> int:
            raise RuntimeError("no")

        def finishing() -> int:
            done.append(1)
            return 1

        with self.assertRaises(RuntimeError):
            governed_events.start_together([failing, finishing])
        self.assertEqual([1], done)


if __name__ == "__main__":
    unittest.main()


class ThreeTenants(unittest.TestCase):
    """A1343: case 5 is played as three variants, each in its own tenant, the envelope tenant after real remedies; and handled only if all three are."""

    def case5(self) -> Any:
        from benchmark.runner.test_run import plain_case
        lc = plain_case()
        case = json.loads(json.dumps(lc.case))
        case["events_timeline"] += [{"at": "+00:00:00", "event": "governed_state:" + a} for a in ("original.FAILED", "finality.UNDECLARED", "finality.REVOCABLE_WITHIN", "envelope.NONE", "envelope.FULL")]
        from benchmark.runner.suite import LoadedCase
        return LoadedCase(case, lc.fixture, lc.plan, lc.entry)

    def test_a_variant_with_no_tenant_is_an_error_and_nothing_runs(self) -> None:
        r = rig()
        r.env.sessions = Tenanted(r.env.sessions)
        result = run_case(r.env, self.case5())
        self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", "VARIANT_TENANTS_MISSING"))
        self.assertEqual(r.env.governed.played, [])

    def test_the_envelope_tenant_is_filled_by_real_remedies_or_the_case_is_an_error(self) -> None:
        """The stand-in core dispatches nothing, so the first fill is not a real remedy: the case is an ERROR, never a pass, and no remedy more is tried."""
        r = rig()
        r.env.sessions = Tenanted(r.env.sessions)
        r.env.variant_tenants = {"revocable_no_envelope": "ten_aa", "envelope_full": "ten_bb", "finality_undeclared": "ten_cc"}
        result = run_case(r.env, self.case5())
        self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", "ENVELOPE_NOT_FILLED"))
        self.assertRegex(result["error"]["message"], r"\((status=\w+|no dispatch|verdict=\w+)(, [^)]*)?\)$", "gw1-run-23: the message names which condition the remedy failed")
        played = r.env.governed.played
        self.assertEqual(r.env.governed.tenants[:1], ["ten_aa"], "A1480: the first variant is played on its own tenant's ledger")
        self.assertEqual([n for _, n in played if n is not None], ["revocable_no_envelope"])
        self.assertEqual(len([c for c, n in played if n is None and ".fill" in c]), 1)

    def test_a_fill_remedys_result_is_validated_under_its_base_case_id(self) -> None:
        """gw1-run-26: a remedy that completed was rejected as RESULT_INVALID because its case id carries the .fillN suffix the result schema does not allow; the remedy's result is a real result."""
        from benchmark.runner.run import _fill_case
        r = rig()
        try:
            result = run_case(r.env, _fill_case(self.case5(), 1))
        finally:
            r.__exit__(None, None, None)
        self.assertNotEqual("RESULT_INVALID", (result.get("error") or {}).get("code"), result.get("error"))

    def test_a_governed_escalate_has_no_plan_to_wait_for(self) -> None:
        """gw1-run-27 (A1405, A1293): a governed ESCALATE is a Record-only handoff, so a case with a governed fact does not wait for an escalation plan that never starts; any other case still does."""
        from benchmark.runner.run import _settle_plan
        windows = type("W", (), {"escalation_plan": staticmethod(lambda pack: ("cap.one",))})()
        self.assertEqual((), _settle_plan(windows, self.case5().case))
        self.assertEqual(("cap.one",), _settle_plan(windows, plain_case().case))


class LedgerRecorder:
    def __init__(self) -> None:
        self.calls: list[tuple[str, str, Json | None]] = []

    def request(self, method: str, path: str, body: Json | None = None) -> tuple[Any, Any]:
        self.calls.append((method, path, body))
        return {}, 200


class LedgerTimeout(unittest.TestCase):
    def test_a_ledger_timeout_after_commit_is_a_commit_then_drop_armed_on_the_ledgers_own_control_after_the_world_is_prepared(self) -> None:
        """GW1 (A1395; AGENT-12, REQ-TST-006): the fault is made true by the target's own bench control, not reported as unsupported and not mocked in the core."""
        plan = {"fault_plan_id": "fp_ben_tmo_0951", "scenario_id": "BEN-TMO-0951", "seed": 1, "deterministic": True, "source": "PROXY", "faults": [
            {"target": "mock-ledger", "operation": "apply", "effect": "TIMEOUT_AFTER_COMMIT", "match": {"transaction_ref": "fin.transaction:TX7633"}, "params": {"delay_ms": 3500}}]}
        base = plain_case()
        lc = type(base)(base.case, base.fixture, plan, base.entry)
        r = rig()
        try:
            ledger = LedgerRecorder()
            r.env.governed.ledger = ledger
            result = run_case(r.env, lc)
        finally:
            r.__exit__(None, None, None)
        self.assertNotEqual("FAULT_UNSUPPORTED", (result.get("error") or {}).get("code"), result.get("error"))
        self.assertEqual([("POST", "/control/v1/faults", {"fault_id": "fp-commit_then_drop-ben-clean-0001-0", "kind": "commit_then_drop", "match": {"ref": "fin.transaction:TX7633", "operation": "apply"}, "params": {}, "count": 1})], ledger.calls)
