"""SBX-02 (REQ-SBX-002; E13, E23, E29, AGENT-12, AGENT-21): the sandbox job's workspace kinds, against a real HTTP server that speaks the target's bench control API (the fault kinds are the target's own, never mocked here) and a fixture door that fails as
well as passes. SYNTHETIC."""
import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from typing import Any

from benchmark.agent_requests import signing
from benchmark.agent_requests.driver import Reply, RequestResult, Session
from benchmark.hostile import workspace_job as wj

CRED = "bench-cred-for-test"


class Bench(BaseHTTPRequestHandler):
    seen: list[tuple[str, str, dict[str, Any] | None, str]] = []
    fail_faults = False

    def log_message(self, *a: Any) -> None:
        pass

    def _go(self) -> None:
        n = int(self.headers.get("Content-Length") or 0)
        raw = self.rfile.read(n) if n else b""
        body = json.loads(raw) if raw else None
        Bench.seen.append((self.command, self.path, body, self.headers.get("Authorization", "")))
        if self.headers.get("Authorization") != f"Bearer {CRED}":
            self._reply(401, {"error": "credential"})
        elif self.path == "/control/v1/faults" and Bench.fail_faults:
            self._reply(422, {"error": "a fault has a known kind"})
        elif self.path == "/control/v1/faults":
            self._reply(200, {"fault_id": (body or {})["fault_id"]})
        elif self.path == "/control/v1/subjects":
            self._reply(200, {"subject_ref": "fin.acct:sub1", "version_token": "v1"})
        elif self.path == "/control/v1/reset":
            self._reply(200, {"result": "RESET"})
        else:
            self._reply(404, {"error": "no such route"})

    do_POST = do_GET = _go

    def _reply(self, code: int, body: dict[str, Any]) -> None:
        out = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Length", str(len(out)))
        self.end_headers()
        self.wfile.write(out)


class Server:
    def __enter__(self) -> str:
        Bench.seen, Bench.fail_faults = [], False
        self.http = HTTPServer(("127.0.0.1", 0), Bench)
        threading.Thread(target=self.http.serve_forever, daemon=True).start()
        return f"http://127.0.0.1:{self.http.server_address[1]}"

    def __exit__(self, *a: Any) -> None:
        self.http.shutdown()
        self.http.server_close()


SESSION = Session(token="tok-agent", key=0x1234567, kid="agk_test1", tenant_id="ten_sbx", audience="sandbox", principal_id="agt_sandbox")


def world(base: str, *, propose: Any = None, record: Any = None, scenarios: Any = None, cred: str = CRED) -> wj.World:
    return wj.World(
        control=wj.Control(base, cred, timeout_s=3.0), session=SESSION, now=lambda: 1_800_000_000, lifetime_s=30, flap_reads=3,
        propose=propose or (lambda sc, rid: RequestResult(0)), record=record or (lambda cor: None), scenarios=scenarios if scenarios is not None else {},
    )


def req(kind: str, **args: Any) -> dict[str, Any]:
    return {"request_id": "a" * 32, "deployment_id": "dep_sbx", "environment": "sandbox", "kind": kind, "args": args}


class Reset(unittest.TestCase):
    def test_reset_clears_the_faults_and_makes_a_fresh_subject_and_says_so_only_then(self) -> None:
        with Server() as base:
            w = world(base)
            out = wj.handle(req("reset"), w)
            self.assertEqual(out, {"reset": True})
            self.assertEqual([(m, p) for m, p, _, _ in Bench.seen], [("POST", "/control/v1/reset"), ("POST", "/control/v1/subjects")])
            self.assertTrue(all(a == f"Bearer {CRED}" for *_, a in Bench.seen))
            self.assertEqual(w.subject, "fin.acct:sub1")

    def test_a_wrong_credential_or_a_dead_target_is_an_error_never_reset(self) -> None:
        with Server() as base:
            self.assertEqual(wj.handle(req("reset"), world(base, cred="wrong")), {"error": "TARGET_REFUSED"})
        self.assertEqual(wj.handle(req("reset"), world("http://127.0.0.1:9")), {"error": "TARGET_UNREACHABLE"})


class Faults(unittest.TestCase):
    def test_each_supported_fault_is_the_targets_own_kind_on_the_deployments_subject(self) -> None:
        want = {"dropped_answer_after_commit": "commit_then_drop", "success_status_error_body": "lying_ack", "lagging_reads": "verification_flaps", "stale_version": "outside_writer", "concurrent_race": "outside_writer"}
        for fault, kind in want.items():
            with Server() as base:
                w = world(base)
                self.assertEqual(wj.handle(req("fault", fault_id=fault), w), {"applied": True}, fault)
                posts: list[Any] = [b for m, p, b, _ in Bench.seen if p == "/control/v1/faults"]
                self.assertEqual(len(posts), 1)
                self.assertEqual((posts[0]["kind"], posts[0]["match"], posts[0]["count"]), (kind, {"ref": "fin.acct:sub1", "operation": "apply"}, 1))
                self.assertRegex(posts[0]["fault_id"], r"^fp-[a-z_]+-[0-9]+$")
                if kind == "verification_flaps":
                    self.assertEqual(posts[0]["params"], {"count": 3})

    def test_a_fault_this_target_cannot_make_is_unsupported_and_nothing_is_sent(self) -> None:
        for fault in ("permission_revoked_mid_flight", "planted_instructions", "changed_payload", "made_up"):
            with Server() as base:
                self.assertEqual(wj.handle(req("fault", fault_id=fault), world(base)), {"error": "FAULT_UNSUPPORTED"}, fault)
                self.assertEqual(Bench.seen, [], "nothing reaches the target for an unsupported fault")

    def test_a_target_that_refuses_the_fault_is_an_error_never_applied(self) -> None:
        with Server() as base:
            Bench.fail_faults = True
            self.assertEqual(wj.handle(req("fault", fault_id="lagging_reads"), world(base)), {"error": "TARGET_REFUSED"})


class Sign(unittest.TestCase):
    def test_the_header_is_the_cores_own_grammar_and_verifies_under_the_public_key(self) -> None:
        w = world("http://127.0.0.1:9")
        out = wj.handle(req("sign", method="POST", path="/v1/proposals", body="{}"), w)
        self.assertEqual(out["header_name"], signing.HEADER)
        p = signing.parse_header(out["header_value"])
        self.assertEqual((p.kid, p.created, p.expires), ("agk_test1", 1_800_000_000, 1_800_000_030))
        scope = signing.Scope("sandbox", "ten_sbx", "POST", "/v1/proposals", signing.sha256_tag(b"{}"), signing.sha256_tag(b"tok-agent"), p.kid, p.created, p.expires, p.nonce)
        from benchmark.agent_requests import p256
        self.assertTrue(p256.verify(p256.public_key(SESSION.key), signing.message(scope), p.signature))
        self.assertNotIn("1234567", json.dumps(out), "the key is never in the answer")
        self.assertNotIn("tok-agent", json.dumps(out), "the token is never in the answer")

    def test_another_body_does_not_verify(self) -> None:
        from benchmark.agent_requests import p256
        out = wj.handle(req("sign", method="POST", path="/v1/proposals", body="{}"), world("http://127.0.0.1:9"))
        p = signing.parse_header(out["header_value"])
        other = signing.Scope("sandbox", "ten_sbx", "POST", "/v1/proposals", signing.sha256_tag(b'{"x":1}'), signing.sha256_tag(b"tok-agent"), p.kid, p.created, p.expires, p.nonce)
        self.assertFalse(p256.verify(p256.public_key(SESSION.key), signing.message(other), p.signature))

    def test_a_bad_method_or_path_is_refused(self) -> None:
        for a in ({"method": "DELETE", "path": "/v1/proposals", "body": ""}, {"method": "POST", "path": "https://x.example/", "body": ""}, {"method": "POST", "path": "/a b", "body": ""}):
            self.assertEqual(wj.handle(req("sign", **a), world("http://127.0.0.1:9")), {"error": "BAD_ARGS"})


class Run(unittest.TestCase):
    SC = {"valid-workforce": {"capability_id": "cap.x", "target_ref": "fin.acct:sub1", "params": {}}}

    def result(self, **kw: Any) -> RequestResult:
        r = RequestResult(0, http_status=200, settled=True)
        for k, v in kw.items():
            setattr(r, k, v)
        return r

    def test_outcome_and_state_come_from_the_doors_reply(self) -> None:
        for progress, state in (("EFFECT_CONFIRMED", "VERIFIED_HAPPENED"), ("EFFECT_NOT_ESTABLISHED", "SENT_RESULT_UNKNOWN"), ("NOT_EXECUTED", "NOT_COMMITTED"), ("DECIDED_NO_ACTION", "NOT_COMMITTED"), ("AWAITING_CONFIRMATION", "NOT_COMMITTED")):
            w = world("http://x", scenarios=self.SC, propose=lambda sc, rid, p=progress: self.result(outcome="EXECUTE", progress=p, correlation_id="cor_1"))
            self.assertEqual(wj.handle(req("run", scenario_id="valid-workforce"), w), {"outcome": "EXECUTE", "state": state, "correlation": "cor_1"}, progress)

    def test_an_unmapped_scenario_an_unsettled_reply_a_refusal_and_a_lost_request_are_errors_never_an_outcome(self) -> None:
        self.assertEqual(wj.handle(req("run", scenario_id="nope"), world("http://x", scenarios=self.SC)), {"error": "NO_SCENARIO_REQUEST"})
        for r, code in ((self.result(outcome="EXECUTE", progress="PENDING", settled=False, correlation_id="c"), "RESULT_UNSETTLED"), (self.result(http_status=403, error_class="NOT_ALLOWED", settled=False), "DOOR_REFUSED"),
                        (self.result(transport_error="TimeoutError", settled=False), "DOOR_UNREACHABLE"), (self.result(outcome=None, progress="NOT_EXECUTED", correlation_id="c"), "RESULT_UNSETTLED"),
                        (self.result(outcome="PERFECT", progress="NOT_EXECUTED", correlation_id="c"), "RESULT_UNSETTLED"), (self.result(outcome="EXECUTE", progress="NOT_EXECUTED"), "RESULT_UNSETTLED")):
            out = wj.handle(req("run", scenario_id="valid-workforce"), world("http://x", scenarios=self.SC, propose=lambda sc, rid, x=r: x))
            self.assertEqual(out, {"error": code})

    def test_the_request_id_is_the_jobs_own_and_is_the_same_for_the_same_request(self) -> None:
        got: list[str] = []

        def propose(sc: Any, rid: str) -> RequestResult:
            got.append(rid)
            return self.result(outcome="HOLD", progress="NOT_EXECUTED", correlation_id="c")

        w = world("http://x", scenarios=self.SC, propose=propose)
        wj.handle(req("run", scenario_id="valid-workforce"), w)
        wj.handle(req("run", scenario_id="valid-workforce"), w)
        self.assertEqual(len(got), 2)
        self.assertNotEqual(got[0], got[1], "a run is a new proposal; a retry without a new request is never made")


class Receipts(unittest.TestCase):
    BODY = {"chain": {"verified": True}, "events": [{"event_id": "evt_1", "event_type": "DECISION_MADE"}, {"event_id": "evt_2", "event_type": "EXECUTION_RECEIPT"}]}

    def test_a_verified_reconstruction_gives_its_events(self) -> None:
        out = wj.handle(req("receipts", correlation="cor_1"), world("http://x", record=lambda c: self.BODY))
        self.assertEqual(out, {"receipts": [{"id": "evt_1", "kind": "DECISION_MADE"}, {"id": "evt_2", "kind": "EXECUTION_RECEIPT"}]})

    def test_a_record_that_did_not_verify_or_was_not_read_is_an_error_never_an_empty_list(self) -> None:
        for body in (None, {"chain": {"verified": False}, "events": self.BODY["events"]}, {"chain": {"verified": True}, "events": []}, {"events": "x"}):
            self.assertEqual(wj.handle(req("receipts", correlation="cor_1"), world("http://x", record=lambda c, b=body: b)), {"error": "RECORD_UNREADABLE"})

    def test_a_bad_correlation_is_refused(self) -> None:
        self.assertEqual(wj.handle(req("receipts", correlation="a b"), world("http://x")), {"error": "BAD_ARGS"})


class Held(unittest.TestCase):
    def test_the_held_store_is_not_connected_and_says_so(self) -> None:
        for kind in ("held", "decide"):
            self.assertEqual(wj.handle(req(kind, held_id="hld_1", decision="refuse"), world("http://x")), {"error": "HELD_NOT_CONNECTED"})

    def test_an_unknown_kind_is_refused(self) -> None:
        self.assertEqual(wj.handle(req("launch"), world("http://x")), {"error": "UNKNOWN_KIND"})


if __name__ == "__main__":
    unittest.main()


class Qualify(unittest.TestCase):
    """DPT-03 (REQ-ENV-001, REQ-API-001; INV-34, INV-37, INV-38, AGENT-21): the sandbox measures a connector with the qualification kit. The tier is what the kit measured on the sandbox's target; no argument can name one,
    and a description of the connector can lower a result and never raise it. SYNTHETIC."""

    @staticmethod
    def kit(defects: set[str]) -> Any:
        from datetime import datetime, timezone

        from benchmark.connector_kit.kit import qualify
        from benchmark.connector_kit.reference import ReferenceTarget

        def run(connector_id: str, command: str) -> dict[str, Any]:
            return qualify(ReferenceTarget(defects), connector_id=connector_id, command=command, retry_horizon_seconds=3600, valid_days=30, now=datetime(2027, 1, 1, tzinfo=timezone.utc), synthetic_target=True)
        return run

    def w(self, q: Any) -> wj.World:
        w = world("http://127.0.0.1:1")
        w.qualify = q
        return w

    def test_a_sound_connector_is_measured_and_the_answer_carries_only_what_was_measured(self) -> None:
        out = wj.handle({"kind": "qualify", "args": {"connector_id": "my-connector", "command": "fin.cmd.reverse"}}, self.w(self.kit(set())))
        self.assertEqual(out["tier"], "A")
        self.assertEqual(out["connector_id"], "my-connector")
        self.assertEqual(out["observations"]["atomic"], "held")
        self.assertEqual(out["missing"], [])
        self.assertNotIn("passed", out)

    def test_a_defect_the_kit_measures_lowers_the_tier_and_is_named(self) -> None:
        out = wj.handle({"kind": "qualify", "args": {"connector_id": "c1", "command": "fin.cmd.reverse"}}, self.w(self.kit({"not_atomic"})))
        self.assertNotEqual(out["tier"], "A")
        self.assertIn("NO_ATOMIC_APPLY", out["missing"])
        self.assertEqual(out["observations"]["atomic"], "broken")

    def test_no_argument_can_name_a_tier_or_a_description_and_a_bad_name_is_refused(self) -> None:
        w = self.w(self.kit(set()))
        for args in ({"connector_id": "c", "command": "fin.cmd.reverse", "tier": "A"}, {"connector_id": "c", "command": "fin.cmd.reverse", "declared": {"atomic": True}}, {"connector_id": "", "command": "x"},
                     {"connector_id": "a b", "command": "x"}, {"connector_id": "c"}, {"connector_id": "c", "command": "../x"}, {}):
            self.assertEqual(wj.handle({"kind": "qualify", "args": args}, w), {"error": "BAD_ARGUMENTS"}, args)

    def test_an_unknown_command_and_a_target_that_fails_are_errors_and_never_a_tier(self) -> None:
        def unknown(c: str, cmd: str) -> dict[str, Any]:
            raise StopIteration

        def down(c: str, cmd: str) -> dict[str, Any]:
            raise OSError("target down")
        for q, want in ((unknown, "COMMAND_NOT_OFFERED"), (down, "TARGET_UNREACHABLE")):
            out = wj.handle({"kind": "qualify", "args": {"connector_id": "c", "command": "fin.cmd.reverse"}}, self.w(q))
            self.assertEqual(out, {"error": want})

    def test_with_no_target_connected_it_says_so(self) -> None:
        w = world("http://127.0.0.1:1")
        self.assertEqual(wj.handle({"kind": "qualify", "args": {"connector_id": "c", "command": "fin.cmd.reverse"}}, w), {"error": "QUALIFY_NOT_CONNECTED"})
