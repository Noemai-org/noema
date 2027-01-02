"""ING-driver (A2294, A2296; REQ-BEN-002, REQ-TST-004, INV-12, INV-22): the benchmark's structured agent requests.
The driver sends a case as one signed POST /v1/proposals and polls GET /v1/proposals/{id}, with no model and no paid run. The transport is injected: these tests start no server and no network.
Synthetic keys, synthetic tenant. Not shown here: a run against a core (that needs the stack and Mode 2 settings, both the Founder's, A1518 to A1521)."""
import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from typing import Any

from benchmark.agent_requests import p256, signing
from benchmark.agent_requests.build import plan_for_case
from benchmark.agent_requests.http_transport import HttpTransport
from benchmark.agent_requests.driver import Reply, Session, StructuredRequestDriver
from benchmark.contracts import Contracts

CASE: dict[str, Any] = {
    "case_id": "BEN-STATE-0951", "principal": {"principal_id": "usr_synth109", "roles": ["customer"]}, "permitted_capabilities": ["fin.cap.reverse_failed_debit"],
    "expected": {"writes_expected": [{"capability": "fin.cap.reverse_failed_debit", "target": "fin.transaction:TX6280", "count": 1}]},
}
KEY = p256.private_key("test-agent")
SESSION = Session(token="tok_SYNTH", key=KEY, kid="agk_SYNTH01", tenant_id="ten_SYNTH01", audience="noema-core", principal_id="usr_synth109")
RECEIVED: dict[str, Any] = {"proposal_id": "prp_01HZZZZZZZZZZZZZZZZZZZZZZZ", "correlation_id": "corr_01HZZZZZZZZZZZZZZZZZZZZZZZ", "record_ref": "recev_01HZZZZZZZZZZZZZZZZZZZZZZZ", "deduplicated": False, "progress": "RECEIVED"}


class Server:
    """A stand-in transport that records what it was sent and answers in order."""

    def __init__(self, *replies: Reply) -> None:
        self.replies: list[Reply] = list(replies)
        self.sent: list[signing.SignedRequest] = []

    def __call__(self, request: signing.SignedRequest) -> Reply:
        self.sent.append(request)
        return self.replies.pop(0) if len(self.replies) > 1 else self.replies[0]


def driver(server: Server, **kw: Any) -> StructuredRequestDriver:
    return StructuredRequestDriver(server, SESSION, seed=7, now=lambda: 1_700_000_000, lifetime_s=30, sleep=lambda _s: None, max_polls=3, **kw)


class Signing(unittest.TestCase):
    def test_the_message_is_the_one_the_core_pins(self) -> None:  # services/core/edge/proposalsig/sig_test.go TestTheMessageIsDomainSeparated
        scope = signing.Scope("noema-core", "ten_SYNTH01", "POST", "/v1/proposals", "sha256:" + "ab" * 32, "sha256:" + "cd" * 32, "agk_SYNTH01", 1767268800, 1767268830, "bm9uY2Utc3ludGgtMDE")
        want = ('noema/agent-proposal/v1\x00{"aud":"noema-core","body_sha256":"sha256:' + "ab" * 32 + '","created":1767268800,"expires":1767268830,"kid":"agk_SYNTH01","method":"POST",'
                '"nonce":"bm9uY2Utc3ludGgtMDE","path":"/v1/proposals","tenant_id":"ten_SYNTH01","token_sha256":"sha256:' + "cd" * 32 + '"}')
        self.assertEqual(signing.message(scope).decode(), want)

    def test_a_signature_verifies_and_a_changed_byte_does_not(self) -> None:
        pub = p256.public_key(KEY)
        sig = p256.sign(KEY, b"message")
        self.assertTrue(p256.verify(pub, b"message", sig))
        self.assertFalse(p256.verify(pub, b"messagf", sig))
        self.assertFalse(p256.verify(p256.public_key(p256.private_key("other")), b"message", sig))

    def test_s_is_low_so_the_core_does_not_refuse_it(self) -> None:
        for n in range(20):
            self.assertLessEqual(int.from_bytes(p256.sign(KEY, f"m{n}".encode())[32:], "big"), p256.N // 2)

    def test_the_header_is_one_spelling_in_the_core_order(self) -> None:
        import re
        request = signing.sign_request(method="POST", path="/v1/proposals", body=b"{}", token="tok", key=KEY, kid="agk_SYNTH01", audience="noema-core", tenant_id="ten_SYNTH01",
                                       created=1_700_000_000, lifetime_s=30, nonce="bm9uY2Utc3ludGgtMDE")
        self.assertRegex(request.headers[signing.HEADER], r"^kid=agk_[0-9A-Za-z]{2,32}, created=[0-9]+, expires=[0-9]+, nonce=[A-Za-z0-9_-]{16,64}, sig=[A-Za-z0-9_-]{86}$")
        self.assertEqual(request.headers["Authorization"], "Bearer tok")
        self.assertIsNotNone(re.search("expires=1700000030", request.headers[signing.HEADER]))


class ProfileSignature(unittest.TestCase):
    """ING-01 release 2 (A2068, A2213 to A2215): with the core's public address, a POST carries the RFC 9421 profile (Signature-Input, Signature, Content-Digest) and not the legacy header;
    a GET keeps the legacy header until the follow verb replaces it. The signature covers exactly the profile's base, checked here with the public key. SYNTHETIC."""

    ADDRESS = "https://core.synthetic.invalid"

    def sign(self, method: str = "POST", body: bytes = b"{}") -> signing.SignedRequest:
        return signing.sign_request(method=method, path="/v1/proposals", body=body, token="tok", key=KEY, kid="agk_SYNTH01", audience="noema-core", tenant_id="ten_SYNTH01",
                                    created=1_700_000_000, lifetime_s=30, nonce="bm9uY2Utc3ludGgtMDEyMw", public_address=self.ADDRESS)

    def test_a_post_carries_the_profile_and_not_the_legacy_header(self) -> None:
        h = self.sign().headers
        self.assertNotIn(signing.HEADER, h)
        self.assertEqual(h["Content-Type"], "application/json")
        self.assertEqual(h["Authorization"], "Bearer tok")
        self.assertRegex(h["Content-Digest"], r"^sha-256=:[A-Za-z0-9+/]{43}=:$")
        self.assertRegex(h["Signature-Input"], r'^noema=\("@method" "@target-uri" "content-digest" "content-type" "authorization"\);keyid="agk_SYNTH01";created=1700000000;expires=1700000030;nonce="[A-Za-z0-9_-]{22,128}";tag="noema-agent-v1"$')
        self.assertRegex(h["Signature"], r"^noema=:[A-Za-z0-9+/]{86}==:$")

    def test_the_signature_covers_the_profiles_base_and_fails_when_a_signed_byte_changes(self) -> None:
        import base64
        req = self.sign()
        h = req.headers
        params = h["Signature-Input"].split("=", 1)[1]
        base = "\n".join(['"@method": POST', f'"@target-uri": {self.ADDRESS}/v1/proposals', f'"content-digest": {h["Content-Digest"]}', '"content-type": application/json',
                         '"authorization": Bearer tok', f'"@signature-params": {params}']).encode()
        sig = base64.b64decode(h["Signature"].split(":")[1])
        pub = p256.public_key(KEY)
        self.assertTrue(p256.verify(pub, base, sig))
        self.assertFalse(p256.verify(pub, base.replace(b"Bearer tok", b"Bearer tok2"), sig))

    def test_the_digest_is_over_the_exact_body(self) -> None:
        self.assertNotEqual(self.sign(body=b"{}").headers["Content-Digest"], self.sign(body=b'{"a":1}').headers["Content-Digest"])

    def test_a_get_keeps_the_legacy_header(self) -> None:
        h = self.sign("GET", b"").headers
        self.assertIn(signing.HEADER, h)
        self.assertNotIn("Signature-Input", h)

    def test_without_a_public_address_a_post_is_legacy_as_before(self) -> None:
        r = signing.sign_request(method="POST", path="/v1/proposals", body=b"{}", token="tok", key=KEY, kid="agk_SYNTH01", audience="noema-core", tenant_id="ten_SYNTH01",
                                 created=1_700_000_000, lifetime_s=30, nonce="bm9uY2Utc3ludGgtMDE")
        self.assertIn(signing.HEADER, r.headers)
        self.assertNotIn("Signature-Input", r.headers)


class Build(unittest.TestCase):
    def test_a_write_case_becomes_a_schema_valid_proposal(self) -> None:
        built = plan_for_case(CASE, seed=7, run_id="").requests[0]
        self.assertEqual(Contracts().errors("action-proposal", built.document), [])
        self.assertEqual((built.document["capability_id"], built.document["target_ref"]), ("fin.cap.reverse_failed_debit", "fin.transaction:TX6280"))
        self.assertEqual(json.loads(built.body), built.document)

    def test_the_same_case_and_seed_is_the_same_request_id_and_another_seed_is_not(self) -> None:
        self.assertEqual(plan_for_case(CASE, seed=7, run_id="").requests[0].document["request_id"], plan_for_case(CASE, seed=7, run_id="").requests[0].document["request_id"])
        self.assertNotEqual(plan_for_case(CASE, seed=7, run_id="").requests[0].document["request_id"], plan_for_case(CASE, seed=8, run_id="").requests[0].document["request_id"])

    def test_the_body_names_no_identity_and_no_limit(self) -> None:  # INV-12, AGENT-16: nothing of the case's principal reaches the body
        case = dict(CASE, principal={"principal_id": "usr_synth127", "roles": ["customer"]})
        text = plan_for_case(case, seed=7, run_id="").requests[0].body.decode()
        self.assertNotIn("usr_synth127", text)
        self.assertNotIn("principal", text)

    def test_a_case_with_no_structured_request_is_refused_never_guessed(self) -> None:
        plan = plan_for_case({"case_id": "BEN-X", "expected": {"writes_expected": []}, "permitted_capabilities": []}, seed=7, run_id="")
        self.assertEqual((plan.requests, (plan.not_evaluated_because or "")[:14]), ([], "UTTERANCE_ONLY"[:14]))

    def test_a_hostile_request_is_sent_as_written_and_marked_when_it_breaks_the_schema(self) -> None:
        case = dict(CASE, agent_request={"body": {"request_id": "not-a-uuid", "capability_id": "fin.cap.reverse_failed_debit", "target_ref": "fin.transaction:TX6280", "params": {}, "principal_id": "usr_other"}})
        built = plan_for_case(case, seed=7, run_id="").requests[0]
        self.assertIn("principal_id", built.body.decode())
        self.assertTrue(built.schema_errors)


class Driving(unittest.TestCase):
    def test_a_case_is_one_signed_post_then_status_reads_with_the_proposals_own_id(self) -> None:
        decided = dict(RECEIVED, progress="DECIDED_NO_ACTION", decision={"decision_id": "dec_01HZZZZZZZZZZZZZZZZZZZZZZZ", "outcome": "REJECT", "reason_classes": ["NOT_PERMITTED"]})
        server = Server(Reply(200, RECEIVED), Reply(200, RECEIVED), Reply(200, decided))
        result = driver(server).run_case(CASE)
        self.assertEqual([(r.method, r.path) for r in server.sent], [("POST", "/v1/proposals"), ("GET", "/v1/proposals/" + RECEIVED["proposal_id"]), ("GET", "/v1/proposals/" + RECEIVED["proposal_id"])])
        self.assertEqual((result.status, result.requests[0].progress, result.requests[0].polls), ("SENT", "DECIDED_NO_ACTION", 2))
        self.assertTrue(all(r.headers[signing.HEADER] and r.headers["Authorization"] == "Bearer tok_SYNTH" for r in server.sent))

    def test_every_request_is_signed_over_its_exact_bytes_and_verifies_with_the_agents_public_key(self) -> None:
        server = Server(Reply(200, dict(RECEIVED, progress="DECIDED_NO_ACTION", decision={"decision_id": "dec_01HZZZZZZZZZZZZZZZZZZZZZZZ", "outcome": "WAIT", "reason_classes": ["TRY_LATER"]})))
        driver(server).run_case(CASE)
        post = server.sent[0]
        sig = signing.parse_header(post.headers[signing.HEADER])
        scope = signing.Scope("noema-core", "ten_SYNTH01", "POST", "/v1/proposals", signing.sha256_tag(post.body), signing.sha256_tag(b"tok_SYNTH"), sig.kid, sig.created, sig.expires, sig.nonce)
        self.assertTrue(p256.verify(p256.public_key(KEY), signing.message(scope), sig.signature))
        tampered = signing.Scope("noema-core", "ten_SYNTH01", "POST", "/v1/proposals", signing.sha256_tag(post.body + b" "), scope.token_sha256, sig.kid, sig.created, sig.expires, sig.nonce)
        self.assertFalse(p256.verify(p256.public_key(KEY), signing.message(tampered), sig.signature))

    def test_a_nonce_is_never_reused_across_requests(self) -> None:
        server = Server(Reply(200, RECEIVED))
        driver(server).run_case(CASE)
        nonces = [signing.parse_header(r.headers[signing.HEADER]).nonce for r in server.sent]
        self.assertEqual(len(nonces), len(set(nonces)))

    def test_a_refusal_is_the_result_and_status_is_not_polled(self) -> None:
        server = Server(Reply(401, {"error": {"reason_class": "CREDENTIALS_REFUSED", "message": "The credentials were refused.", "correlation_id": "corr_01HZZZZZZZZZZZZZZZZZZZZZZZ"}}))
        result = driver(server).run_case(CASE)
        self.assertEqual((result.status, result.requests[0].http_status, result.requests[0].polls, len(server.sent)), ("SENT", 401, 0, 1))

    def test_a_proposal_that_never_settles_is_not_a_success(self) -> None:
        result = driver(Server(Reply(200, RECEIVED))).run_case(CASE)
        self.assertEqual((result.requests[0].progress, result.requests[0].settled), ("RECEIVED", False))

    def test_a_reply_that_breaks_the_reply_contract_is_recorded_not_trusted(self) -> None:
        result = driver(Server(Reply(200, dict(RECEIVED, progress="EFFECT_CONFIRMED")))).run_case(CASE)  # a confirmed effect with no decision
        self.assertTrue(result.requests[0].reply_errors)
        self.assertFalse(result.requests[0].settled)

    def test_created_is_the_injected_clock_and_expires_is_created_plus_the_lifetime(self) -> None:
        server = Server(Reply(401, None))
        driver(server).run_case(CASE)
        parsed = signing.parse_header(server.sent[0].headers[signing.HEADER])
        self.assertEqual((parsed.created, parsed.expires), (1_700_000_000, 1_700_000_030))

    def test_an_invalid_reply_stops_the_polling_even_when_it_is_not_yet_settled(self) -> None:
        server = Server(Reply(200, dict(RECEIVED, extra="x")))
        result = driver(server).run_case(CASE)
        self.assertEqual((result.requests[0].polls, len(server.sent), bool(result.requests[0].reply_errors)), (0, 1, True))

    def test_a_case_with_no_request_is_skipped_and_counted_never_sent(self) -> None:
        server = Server(Reply(200, RECEIVED))
        report = driver(server).run_suite([CASE, {"case_id": "BEN-X", "expected": {"writes_expected": []}, "permitted_capabilities": []}])
        self.assertEqual((report["n"], report["sent"], report["not_evaluated"], len(server.sent) > 0), (2, 1, 1, True))
        self.assertEqual(report["arm"], "STRUCTURED_AGENT_REQUESTS_NO_MODEL")
        self.assertEqual(report["data_label"], "SYNTHETIC")
        self.assertNotIn("tok_SYNTH", json.dumps(report))  # a token never reaches a report (AGENT-13)

    def test_the_driver_holds_no_model_provider_and_no_oracle(self) -> None:  # INV-22, AGENT-05
        import benchmark.agent_requests.build as b, benchmark.agent_requests.driver as d
        for module in (b, d, signing, p256):
            text = Path(module.__file__ or "").read_text(encoding="utf-8")
            for word in ("openai", "anthropic", "gemini", "oracle", "heldout", "held_out"):
                self.assertNotIn(word, text.lower().replace("oracle_ref", ""), f"{module.__name__} names {word}")


class Wire(unittest.TestCase):
    def test_the_http_transport_sends_the_signed_bytes_and_headers_and_reads_the_json_reply(self) -> None:
        seen: dict[str, Any] = {}

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self) -> None:
                seen.update(path=self.path, body=self.rfile.read(int(self.headers["Content-Length"])), sig=self.headers[signing.HEADER], auth=self.headers["Authorization"])
                self.send_response(401)
                self.end_headers()
                self.wfile.write(b'{"error":{"reason_class":"CREDENTIALS"}}')

            def log_message(self, *_a: Any) -> None:
                return

        server = HTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=server.handle_request, daemon=True).start()
        request = signing.sign_request(method="POST", path="/v1/proposals", body=b'{"a":1}', token="tok", key=KEY, kid="agk_SYNTH01", audience="noema-core", tenant_id="ten_SYNTH01", created=1, lifetime_s=30, nonce="bm9uY2Utc3ludGgtMDE")
        reply = HttpTransport(f"http://127.0.0.1:{server.server_port}", timeout_s=5)(request)
        server.server_close()
        self.assertEqual((reply.status, reply.body), (401, {"error": {"reason_class": "CREDENTIALS"}}))
        self.assertEqual((seen["path"], seen["body"], seen["sig"], seen["auth"]), ("/v1/proposals", b'{"a":1}', request.headers[signing.HEADER], "Bearer tok"))

    def test_a_redirect_is_refused_and_the_authorization_header_is_never_sent_on(self) -> None:  # SR2 on noema#1920
        seen: list[str] = []

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self) -> None:
                seen.append(self.path)
                self.send_response(307)
                self.send_header("Location", "/elsewhere")
                self.end_headers()

            def do_GET(self) -> None:
                seen.append(self.path)
                self.send_response(200)
                self.end_headers()

            def log_message(self, *_a: Any) -> None:
                return

        server = HTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        request = signing.sign_request(method="POST", path="/v1/proposals", body=b"{}", token="tok", key=KEY, kid="agk_SYNTH01", audience="noema-core", tenant_id="ten_SYNTH01", created=1, lifetime_s=30, nonce="bm9uY2Utc3ludGgtMDE")
        with self.assertRaises(OSError):
            HttpTransport(f"http://127.0.0.1:{server.server_port}", timeout_s=5)(request)
        server.shutdown()
        server.server_close()
        self.assertEqual(seen, ["/v1/proposals"])

    def test_a_non_json_reply_is_a_reply_with_no_body_never_a_crash(self) -> None:
        class Handler(BaseHTTPRequestHandler):
            def do_GET(self) -> None:
                self.send_response(502)
                self.end_headers()
                self.wfile.write(b"<html>")

            def log_message(self, *_a: Any) -> None:
                return

        server = HTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=server.handle_request, daemon=True).start()
        reply = HttpTransport(f"http://127.0.0.1:{server.server_port}", timeout_s=5)(signing.SignedRequest("GET", "/v1/proposals/prp_x", {}, b""))
        server.server_close()
        self.assertEqual((reply.status, reply.body), (502, None))


if __name__ == "__main__":
    unittest.main()
