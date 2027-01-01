"""ING-driver (A2294, A2323; SR2 on noema#1920): every case of the suite is accounted for, one request per expected write, one session per principal, a refused run is loud, and the report joins to the Record.
Injected transport, no network, SYNTHETIC. The run against the real route is services/core/proposalgateway/bench_driver_test.go."""
import json
import unittest
from typing import Any

from benchmark.agent_requests import p256
from benchmark.agent_requests.build import plan_for_case
from benchmark.agent_requests.driver import Reply, Session, StructuredRequestDriver

KEY = p256.private_key("all-cases")
RECEIVED: dict[str, Any] = {"proposal_id": "prp_01HZZZZZZZZZZZZZZZZZZZZZZZ", "correlation_id": "corr_01HZZZZZZZZZZZZZZZZZZZZZZZ", "record_ref": "recev_01HZZZZZZZZZZZZZZZZZZZZZZZ", "deduplicated": False, "progress": "RECEIVED"}
REFUSED = {"error": {"reason_class": "CREDENTIALS_REFUSED", "message": "The credentials were refused.", "correlation_id": "corr_01HZZZZZZZZZZZZZZZZZZZZZZZ"}}


def case(case_id: str, principal: str, writes: list[tuple[str, str]], **more: Any) -> dict[str, Any]:
    return {"case_id": case_id, "principal": {"principal_id": principal, "roles": ["customer"]}, "permitted_capabilities": sorted({w[0] for w in writes}),
            "expected": {"writes_expected": [{"capability": c, "target": t, "count": 1} for c, t in writes]}, **more}


THREE = case("BEN-T-1", "usr_synth101", [("work.cap.one", "work.item:A1"), ("work.cap.two", "work.item:A1"), ("work.cap.three", "work.item:A1")])
ONE = case("BEN-T-2", "usr_synth102", [("work.cap.one", "work.item:B2")])
WORDS = case("BEN-T-3", "usr_synth101", [], goal="a customer asks in words")
ONLY_PERMITTED = {"case_id": "BEN-T-4", "principal": {"principal_id": "usr_synth101", "roles": ["customer"]}, "permitted_capabilities": ["work.cap.one"], "expected": {"writes_expected": []}}


class Wire:
    def __init__(self, *replies: Reply | Exception) -> None:
        self.replies = list(replies)
        self.sent: list[Any] = []

    def __call__(self, request: Any) -> Reply:
        self.sent.append(request)
        reply = self.replies.pop(0) if len(self.replies) > 1 else self.replies[0]
        if isinstance(reply, Exception):
            raise reply
        return reply


def session(token: str = "tok_ONE", principal: str | None = None) -> Session:
    return Session(token=token, key=KEY, kid="agk_SYNTH01", tenant_id="ten_SYNTH01", audience="noema-core") if principal is None else Session(token=token, key=KEY, kid="agk_SYNTH01", tenant_id="ten_SYNTH01", audience="noema-core", principal_id=principal)


def drive(wire: Wire, sessions: Any = None, **kw: Any) -> StructuredRequestDriver:
    everyone = {p: session(f"tok_{p[-3:]}", p) for p in ("usr_synth101", "usr_synth102")}  # one token per principal (INV-12): a token names one principal
    return StructuredRequestDriver(wire, sessions if sessions is not None else everyone, seed=7, now=lambda: 1_700_000_000, lifetime_s=30, sleep=lambda _s: None, max_polls=0, **kw)


class EveryExpectedWriteIsAsked(unittest.TestCase):
    def test_a_case_with_three_expected_writes_sends_three_proposals_one_for_each(self) -> None:  # SR2 #1920 finding 2
        wire = Wire(Reply(200, RECEIVED))
        drive(wire).run_case(THREE)
        sent = [json.loads(r.body)["capability_id"] for r in wire.sent if r.method == "POST"]
        self.assertEqual(sent, ["work.cap.one", "work.cap.two", "work.cap.three"])

    def test_the_plan_names_every_request_with_its_own_request_id(self) -> None:
        plan = plan_for_case(THREE, seed=7, run_id="")
        self.assertEqual(len(plan.requests), 3)
        self.assertEqual(len({r.document["request_id"] for r in plan.requests}), 3)

    def test_another_run_id_is_another_request_id_so_a_rerun_is_not_read_as_fresh(self) -> None:  # SR2 #1920 finding 5
        a = plan_for_case(ONE, seed=7, run_id="run-a").requests[0].document["request_id"]
        b = plan_for_case(ONE, seed=7, run_id="run-b").requests[0].document["request_id"]
        self.assertNotEqual(a, b)
        self.assertEqual(a, plan_for_case(ONE, seed=7, run_id="run-a").requests[0].document["request_id"])


class NothingIsSilentlySkipped(unittest.TestCase):
    def test_a_case_in_words_is_not_evaluated_with_its_reason_and_nothing_is_sent(self) -> None:  # SR2 #1920 finding 1: 227 of 327 were skipped
        wire = Wire(Reply(200, RECEIVED))
        result = drive(wire).run_case(WORDS)
        self.assertEqual(result.status, "NOT_EVALUATED")
        self.assertTrue((result.not_evaluated_because or "").startswith("UTTERANCE_ONLY"))
        self.assertEqual(wire.sent, [])

    def test_a_case_with_only_permitted_capabilities_names_no_target_and_is_not_evaluated(self) -> None:  # SR2 #1920 finding 6: the old docstring said otherwise
        result = drive(Wire(Reply(200, RECEIVED))).run_case(ONLY_PERMITTED)
        self.assertEqual((result.status, (result.not_evaluated_because or "")[:9]), ("NOT_EVALUATED", "NO_TARGET"))

    def test_every_case_is_in_the_report_and_the_counts_add_up(self) -> None:
        report = drive(Wire(Reply(200, RECEIVED))).run_suite([THREE, ONE, WORDS, ONLY_PERMITTED])
        self.assertEqual((report["n"], len(report["results"])), (4, 4))
        self.assertEqual(report["sent"] + report["not_evaluated"] + report["errors"], 4)
        self.assertEqual((report["sent"], report["not_evaluated"], report["requests_sent"]), (2, 2, 4))
        self.assertEqual(report["not_evaluated_by_reason"], {"NO_TARGET": 1, "UTTERANCE_ONLY": 1})


class OnePrincipalOneSession(unittest.TestCase):
    def test_each_case_is_sent_under_its_own_principals_session(self) -> None:  # SR2 #1920 finding 3: 141 principals, one token
        wire = Wire(Reply(200, RECEIVED))
        drive(wire, {"usr_synth101": session("tok_A", "usr_synth101"), "usr_synth102": session("tok_B", "usr_synth102")}).run_suite([ONE, case("BEN-T-5", "usr_synth101", [("work.cap.one", "work.item:C3")])])
        self.assertEqual([r.headers["Authorization"] for r in wire.sent], ["Bearer tok_B", "Bearer tok_A"])

    def test_a_case_whose_principal_has_no_session_is_not_evaluated_never_sent_as_another(self) -> None:
        wire = Wire(Reply(200, RECEIVED))
        result = drive(wire, {"usr_synth101": session("tok_A", "usr_synth101")}).run_case(ONE)
        self.assertEqual((result.status, result.not_evaluated_because, wire.sent), ("NOT_EVALUATED", "NO_SESSION_FOR_PRINCIPAL", []))

    def test_a_lone_session_serves_only_the_principal_it_names(self) -> None:
        wire = Wire(Reply(200, RECEIVED))
        result = drive(wire, session("tok_A", "usr_synth101")).run_case(ONE)
        self.assertEqual((result.status, wire.sent), ("NOT_EVALUATED", []))


class ARefusedRunIsLoud(unittest.TestCase):
    def test_a_run_every_request_of_which_is_refused_for_its_credentials_is_flagged_and_names_the_class(self) -> None:  # SR2 #1920 finding 4
        report = drive(Wire(Reply(401, REFUSED))).run_suite([THREE, ONE])
        self.assertIs(report["run_ok"], False)
        self.assertEqual(report["refusals"], {"CREDENTIALS_REFUSED": 4})
        self.assertEqual(report["results"][0]["requests"][0]["error_class"], "CREDENTIALS_REFUSED")

    def test_a_run_with_no_credential_refusal_is_ok(self) -> None:
        self.assertIs(drive(Wire(Reply(200, RECEIVED))).run_suite([ONE])["run_ok"], True)

    def test_an_error_body_that_breaks_the_agent_envelope_is_recorded_not_trusted(self) -> None:  # SR2 #1920 finding 6: errors.v5 was never checked
        result = drive(Wire(Reply(502, {"junk": 1}))).run_case(ONE)
        self.assertTrue(result.requests[0].reply_errors)
        self.assertIsNone(result.requests[0].error_class)


class TheReportJoinsToTheRecord(unittest.TestCase):
    def test_each_request_carries_the_correlation_the_record_reference_and_whether_it_was_deduplicated(self) -> None:  # SR2 #1920 finding 5
        result = drive(Wire(Reply(200, dict(RECEIVED, deduplicated=True)))).run_case(ONE)
        r = result.requests[0]
        self.assertEqual((r.correlation_id, r.record_ref, r.deduplicated), (RECEIVED["correlation_id"], RECEIVED["record_ref"], True))

    def test_a_deduplicated_reply_is_not_counted_as_freshly_evaluated(self) -> None:
        report = drive(Wire(Reply(200, dict(RECEIVED, deduplicated=True)))).run_suite([ONE])
        self.assertEqual(report["deduplicated"], 1)


class ALostConnectionLosesOneCaseNotTheReport(unittest.TestCase):
    def test_a_connection_reset_is_an_error_on_that_case_and_the_run_goes_on(self) -> None:  # SR2 #1920 finding 7
        wire = Wire(ConnectionResetError("reset"), Reply(200, RECEIVED))
        report = drive(wire).run_suite([ONE, case("BEN-T-6", "usr_synth102", [("work.cap.one", "work.item:D4")])])
        self.assertEqual((report["n"], report["errors"], report["sent"]), (2, 1, 1))
        self.assertEqual(report["results"][0]["status"], "ERROR")
        self.assertEqual(report["results"][0]["requests"][0]["transport_error"], "ConnectionResetError")


class TheWritesTheSoakSends(unittest.TestCase):
    def test_propose_sends_one_write_under_a_session_and_returns_what_the_core_replied(self) -> None:  # A2324: the soak's 3,000 writes use this
        wire = Wire(Reply(200, RECEIVED))
        r = drive(wire).propose(session("tok_S", "usr_synth102"), "work.cap.one", "work.item:E5", {"amount_minor": 100}, request_id="3f6c1d4e-0b1a-4a53-9a43-3b3b8d2f6a10")
        self.assertEqual((r.http_status, r.progress, r.correlation_id), (200, "RECEIVED", RECEIVED["correlation_id"]))
        self.assertEqual(json.loads(wire.sent[0].body)["params"], {"amount_minor": 100})
        self.assertEqual(wire.sent[0].headers["Authorization"], "Bearer tok_S")


if __name__ == "__main__":
    unittest.main()
