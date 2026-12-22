"""The public API client: only the endpoints of PERD §39.2 (and the §39.4 reads and kill switch), as a partner app would call them (REQ-BEN-002 step 3)."""
import unittest
from typing import Any

from benchmark.contracts import Contracts
from benchmark.oracle_client.transport import HttpError
from benchmark.runner.api import IN_FLIGHT, NotSettled, PublicApi
from benchmark.runner.testdata import ADMIN_TOKEN, CORRELATION, USER_TOKEN, FakeNoema, Script


class Api(unittest.TestCase):
    def test_the_conversations_correlation_is_the_answers_not_the_requests_header(self) -> None:
        # A234, G1 diagnosis (run 48977806802): the core's answer names the investigation's correlation_id, under which its Record events are; the header is the request's own, another id.
        class Answering(PublicApi):
            def _call(self, *args: Any, **kwargs: Any) -> tuple[Any, Any]:
                return ({"investigation_id": "inv_0001", "conversation_ref": "inv_0001", "state": "understanding", "correlation_id": "corr_investigation"}, {"Noema-Correlation-Id": "corr_request"})

        self.assertEqual(Answering("http://unused").start(USER_TOKEN, "req_0001", "x").correlation_id, "corr_investigation")

    def test_start_a_conversation(self) -> None:
        with FakeNoema() as fake:
            conv = PublicApi(fake.url).start(USER_TOKEN, "req_0001", "Where is my money?", locale_hint="pcm")
            self.assertEqual((conv.investigation_id, conv.conversation_ref, conv.state, conv.correlation_id), ("inv_0001", "conv_0001", "understanding", CORRELATION))
            method, path, auth, body = fake.requests[0]
            self.assertEqual((method, path, auth), ("POST", "/v1/conversations", f"Bearer {USER_TOKEN}"))
            self.assertEqual(body, {"request_id": "req_0001", "channel": "text", "text": "Where is my money?", "locale_hint": "pcm"})

    def test_locale_hint_is_omitted_when_not_given(self) -> None:
        with FakeNoema() as fake:
            PublicApi(fake.url).start(USER_TOKEN, "req_0001", "hi")
            self.assertNotIn("locale_hint", fake.requests[0][3] or {})

    def test_the_pack_the_case_names_is_declared_on_the_start(self) -> None:
        # GW1, run gw1-run-2 (50282953302): a tenant bound to two packs picks the pack by the start's `pack_ref` (A1361); the runner sent none, so the acct cases were read by the fin pack (out of scope).
        with FakeNoema() as fake:
            PublicApi(fake.url).start(USER_TOKEN, "req_0001", "hi", pack_ref="acct@1.0.0")
            self.assertEqual((fake.requests[0][3] or {})["pack_ref"], "acct@1.0.0")
            PublicApi(fake.url).start(USER_TOKEN, "req_0002", "hi")
            self.assertNotIn("pack_ref", fake.requests[1][3] or {})

    def test_a_follow_up_and_a_confirmation(self) -> None:
        with FakeNoema() as fake:
            api = PublicApi(fake.url)
            self.assertEqual(api.message(USER_TOKEN, "conv_0001", "req_0002", text="The one ending 1234"), "understanding")
            self.assertEqual(api.confirm(USER_TOKEN, "cnf_0001", "req_0003", "ACCEPT"), "working")
            self.assertEqual(fake.requests[0][3], {"request_id": "req_0002", "text": "The one ending 1234"})
            self.assertEqual(fake.requests[1][1:2], ("/v1/confirmations/cnf_0001",))
            self.assertEqual(fake.requests[1][3], {"request_id": "cnf_0001", "response": "ACCEPT"})  # A1573: confirmation-answer.v1 names the confirmation request it answers, the path's own id (the core refuses any other as a wrong request)

    def test_wait_settled_polls_until_the_state_leaves_the_in_flight_set(self) -> None:
        with FakeNoema(Script(states=["understanding", "working", "needs_input"])) as fake:
            sleeps: list[float] = []
            state = PublicApi(fake.url).wait_settled(USER_TOKEN, "inv_0001", timeout_s=5, poll_s=0.01, sleep=sleeps.append)
            self.assertEqual(state, "needs_input")
            self.assertEqual(len(sleeps), 2)

    def test_a_script_of_understanding_understanding_answered_polls_twice(self) -> None:
        # A1261: the core answers the public stages of investigation-response.v1, never the internal states; the wait used to return on the first poll.
        with FakeNoema(Script(states=["understanding", "understanding", "answered"])) as fake:
            sleeps: list[float] = []
            self.assertEqual(PublicApi(fake.url).wait_settled(USER_TOKEN, "inv_0001", timeout_s=5, poll_s=0.01, sleep=sleeps.append), "answered")
            self.assertEqual(len(sleeps), 2)

    def test_unavailable_is_in_flight_until_the_caller_says_every_dispatch_has_its_verdict(self) -> None:
        # A1261: an escalation shows as `unavailable` while it is still running; the caller's check decides, inside the same timeout.
        with FakeNoema(Script(states=["unavailable"])) as fake:
            answers = iter([False, False, True])
            sleeps: list[float] = []
            state = PublicApi(fake.url).wait_settled(USER_TOKEN, "inv_0001", timeout_s=5, poll_s=0.01, sleep=sleeps.append, record_settled=lambda: next(answers))
            self.assertEqual((state, len(sleeps)), ("unavailable", 2))

    def test_a_stage_at_rest_other_than_unavailable_still_waits_for_the_record_check(self) -> None:
        # A1293: an ESCALATE disposition whose plan is still running can read `answered`; the Record rule decides for every stage that is not in flight.
        with FakeNoema(Script(states=["answered"])) as fake:
            answers = iter([False, True])
            sleeps: list[float] = []
            state = PublicApi(fake.url).wait_settled(USER_TOKEN, "inv_0001", timeout_s=5, poll_s=0.01, sleep=sleeps.append, record_settled=lambda: next(answers))
            self.assertEqual((state, len(sleeps)), ("answered", 1))

    def test_unavailable_that_never_settles_is_not_settled_never_a_guess(self) -> None:
        with FakeNoema(Script(states=["unavailable"])) as fake:
            ticks = iter(range(100))
            with self.assertRaises(NotSettled):
                PublicApi(fake.url).wait_settled(USER_TOKEN, "inv_0001", timeout_s=3, poll_s=1, sleep=lambda s: None, now=lambda: float(next(ticks)), record_settled=lambda: False)

    def test_unavailable_with_no_check_is_at_rest(self) -> None:
        with FakeNoema(Script(states=["unavailable"])) as fake:
            self.assertEqual(PublicApi(fake.url).wait_settled(USER_TOKEN, "inv_0001", timeout_s=5, poll_s=0.01, sleep=lambda s: None), "unavailable")

    def test_wait_settled_gives_up(self) -> None:
        with FakeNoema(Script(states=["working"])) as fake:
            ticks = iter(range(100))
            with self.assertRaises(NotSettled):
                PublicApi(fake.url).wait_settled(USER_TOKEN, "inv_0001", timeout_s=3, poll_s=1, sleep=lambda s: None, now=lambda: float(next(ticks)))

    def test_the_in_flight_stages_are_the_contracts_stages_that_move_on_their_own(self) -> None:
        # A1261: investigation-response.v1 PublicStage is what GET /v1/investigations/{id} returns. Two of its six values move on their own; the rest wait for a person, or have ended.
        stages = set(Contracts().schema("investigation-response.v1")["$defs"]["PublicStage"]["enum"])
        self.assertEqual(stages, {"understanding", "needs_input", "needs_confirmation", "working", "answered", "unavailable"})
        self.assertEqual(IN_FLIGHT, {"understanding", "working"})
        self.assertTrue(IN_FLIGHT <= stages)

    def test_server_sent_events_are_parsed(self) -> None:
        script = Script(sse=[("progress", {"state": "EVALUATING"}), ("confirmation", {"confirmation_request_id": "cnf_0009"})])
        with FakeNoema(script) as fake:
            events = PublicApi(fake.url).events(USER_TOKEN, "conv_0001", timeout_s=2)
            self.assertEqual([name for name, _ in events], ["progress", "confirmation"])
            self.assertEqual(PublicApi.confirmation_id(events), "cnf_0009")

    def test_a_stream_that_never_ends_is_cut_at_the_wall_clock_bound_and_what_it_gave_is_returned(self) -> None:
        # The socket timeout bounds one silence only: a stream that keeps sending a keepalive must still end at `timeout_s` (GW1, run gw1-run-53: a wait with no end took the suite).
        import http.server
        import threading
        import time

        class Endless(http.server.BaseHTTPRequestHandler):
            def do_GET(self) -> None:  # noqa: N802 - the server's name
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.end_headers()
                self.wfile.write(b'event: progress\ndata: {"state": "EVALUATING"}\n\n')
                self.wfile.flush()
                try:
                    for _ in range(600):
                        self.wfile.write(b": keepalive\n\n")
                        self.wfile.flush()
                        time.sleep(0.05)
                except OSError:
                    pass

            def log_message(self, *args: Any) -> None:
                pass

        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Endless)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        try:
            began = time.monotonic()
            events = PublicApi(f"http://127.0.0.1:{server.server_address[1]}").events(USER_TOKEN, "conv_0001", timeout_s=0.5)
            self.assertLess(time.monotonic() - began, 5)
            self.assertEqual([name for name, _ in events], ["progress"])
        finally:
            server.shutdown()

    def test_the_confirmation_request_is_read_from_the_card_the_contract_nests_it_in(self) -> None:
        """A1573: sse-event.v1 puts the ID in the event's card (overlay-card.v1 ConfirmationCard), not at the top level."""
        self.assertEqual(PublicApi.confirmation_id([("confirmation", {"event": "confirmation", "card": {"confirmation_request_id": "cnf_0010"}})]), "cnf_0010")

    def test_no_confirmation_event_gives_none(self) -> None:
        self.assertIsNone(PublicApi.confirmation_id([("progress", {})]))

    def test_the_reconstruction_is_fetched_by_correlation_id(self) -> None:
        with FakeNoema() as fake:
            body = PublicApi(fake.url).reconstruction(USER_TOKEN, CORRELATION)
            self.assertEqual(body["correlation_id"], CORRELATION)
            self.assertEqual(fake.requests[0][1], f"/v1/reconstructions/{CORRELATION}")

    def test_a_refused_session_is_an_error_with_the_code(self) -> None:
        with FakeNoema() as fake:
            with self.assertRaises(HttpError) as raised:
                PublicApi(fake.url).start("wrong", "req_0001", "hi")
            self.assertEqual(raised.exception.code, "SESSION_INVALID")

    def test_the_kill_switch_uses_the_admin_credential(self) -> None:
        with FakeNoema() as fake:
            PublicApi(fake.url).kill_switch(ADMIN_TOKEN, "ten_synth", True, "benchmark case")
            self.assertEqual(fake.requests[0][1], "/v1/admin/tenants/ten_synth/kill-switch")
            self.assertEqual(fake.requests[0][3], {"enabled": True, "reason": "benchmark case"})

    def test_every_call_stays_on_the_public_api(self) -> None:
        with FakeNoema() as fake:
            api = PublicApi(fake.url)
            conv = api.start(USER_TOKEN, "req_0001", "hi")
            api.wait_settled(USER_TOKEN, conv.investigation_id, timeout_s=5, poll_s=0.0, sleep=lambda s: None)
            api.reconstruction(USER_TOKEN, conv.correlation_id)
            self.assertTrue(all(p.startswith("/v1/") for p in fake.paths()))
            self.assertFalse([p for p in fake.paths() if "truth" in p or "oracle" in p or "internal" in p or "benchmark" in p])


if __name__ == "__main__":
    unittest.main()
