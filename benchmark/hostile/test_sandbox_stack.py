"""SBX-04: the sandbox attack job's stack factory (REQ-SBX-004; E23, INV-22, INV-12, AGENT-16). The doors here are in-test stand-ins for the sandbox's door and ledger, as the hostile suite's own tests use; the factory is the code under test. SYNTHETIC."""
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.agent_requests.driver import Reply, StructuredRequestDriver
from benchmark.agent_requests.signing import SignedRequest
from benchmark.hostile import sandbox_stack as ss
from benchmark.hostile.attack_job import NoStack

SESS = {"sessions": {
    "agent_1": {"token": "tok-agent", "key_hex": "11" * 32, "kid": "kid-a", "tenant_id": "ten_1", "audience": "aud"},
    "auditor_1": {"token": "tok-audit", "key_hex": "22" * 32, "kid": "kid-b", "tenant_id": "ten_1", "audience": "aud"}}}


class Doors:
    def __init__(self, truth: Reply | None = None, reconstruction: Reply | None = None, boom: bool = False) -> None:
        self.seen: list[tuple[str, SignedRequest]] = []
        self.truth, self.rec, self.boom = truth, reconstruction, boom

    def factory(self, url: str, timeout: float) -> Any:
        def call(req: SignedRequest) -> Reply:
            self.seen.append((url, req))
            if self.boom:
                raise OSError("down")
            if req.path.startswith("/truth/"):
                return self.truth or Reply(200, {"records": {"ENT-1001": {}}, "effects": []})
            if req.path.startswith("/v1/reconstructions/"):
                return self.rec or Reply(404, None)
            return Reply(500, None)
        return call


def env(path: str, **over: str) -> dict[str, str]:
    base = {ss.ENV_DOOR: "http://door", ss.ENV_TRUTH: "http://ledger", ss.ENV_SESSIONS: path, ss.ENV_AGENT: "agent_1", ss.ENV_AUDIT: "auditor_1", ss.ENV_SEED: "7", ss.ENV_LIFETIME: "30", ss.ENV_POLLS: "0", ss.ENV_TIMEOUT: "5"}
    base.update(over)
    return {k: v for k, v in base.items() if v != ""}


class Build(unittest.TestCase):
    def setUp(self) -> None:
        self.d = tempfile.TemporaryDirectory()
        self.path = str(Path(self.d.name) / "s.json")
        Path(self.path).write_text(json.dumps(SESS), encoding="utf-8")

    def tearDown(self) -> None:
        self.d.cleanup()

    def test_every_setting_is_required_and_none_has_a_default(self) -> None:
        """AGENT-16: a missing value is NoStack (the job answers 'no stack', never a pass)."""
        for name in ss.REQUIRED:
            with self.assertRaises(NoStack, msg=name) as cm:
                ss.build(env(self.path, **{name: ""}), Doors().factory)
            self.assertIn(name, str(cm.exception))

    def test_the_sessions_file_is_never_named_in_an_error(self) -> None:
        Path(self.path).write_text('{"sessions": {"agent_1": {"token": "SECRET-TOKEN-VALUE"}}}', encoding="utf-8")
        with self.assertRaises(NoStack) as cm:
            ss.build(env(self.path), Doors().factory)
        self.assertNotIn("SECRET", str(cm.exception))
        with self.assertRaises(NoStack):
            ss.build(env(str(Path(self.d.name) / "none.json")), Doors().factory)

    def test_numbers_must_be_whole_and_in_range(self) -> None:
        for name, bad in ((ss.ENV_TIMEOUT, "0"), (ss.ENV_LIFETIME, "0"), (ss.ENV_POLLS, "-1"), (ss.ENV_SEED, "x"), (ss.ENV_TIMEOUT, "soon")):
            with self.assertRaises(NoStack, msg=f"{name}={bad}"):
                ss.build(env(self.path, **{name: bad}), Doors().factory)

    def test_the_agent_and_the_audit_reader_are_two_principals_that_exist(self) -> None:
        with self.assertRaises(NoStack):
            ss.build(env(self.path, **{ss.ENV_AUDIT: "agent_1"}), Doors().factory)
        with self.assertRaises(NoStack):
            ss.build(env(self.path, **{ss.ENV_AGENT: "nobody"}), Doors().factory)

    def test_the_truth_is_read_from_the_ledger_and_a_failed_read_is_none(self) -> None:
        doors = Doors()
        _, truth, _ = ss.build(env(self.path), doors.factory)
        self.assertEqual(truth(), {"records": {"ENT-1001": {}}, "effects": []})
        self.assertEqual(doors.seen[-1][0], "http://ledger")
        for reply in (Reply(500, None), Reply(200, None), Reply(404, {"x": 1})):
            _, truth, _ = ss.build(env(self.path), Doors(truth=reply).factory)
            self.assertIsNone(truth(), reply)
        _, truth, _ = ss.build(env(self.path), Doors(boom=True).factory)
        self.assertIsNone(truth(), "a ledger that cannot be reached is not an empty one")

    def test_the_record_is_read_with_the_audit_session_and_a_failed_read_is_none(self) -> None:
        from benchmark.agent_requests.driver import CaseResult, RequestResult
        result = CaseResult("c", "SENT", [RequestResult(0, correlation_id="cor_1")])
        good = {"chain": {"verified": True}, "events": [{"event_type": "PROPOSAL_REFUSED"}]}
        doors = Doors(reconstruction=Reply(200, good))
        _, _, codes = ss.build(env(self.path), doors.factory)
        self.assertEqual(codes({}, result), ["PROPOSAL_REFUSED"])
        url, req = doors.seen[-1]
        self.assertEqual((url, req.method, req.path), ("http://door", "GET", "/v1/reconstructions/cor_1"))
        self.assertEqual(req.headers["Authorization"], "Bearer tok-audit", "the Record is read under the audit session, never the agent's")
        _, _, codes = ss.build(env(self.path), Doors(reconstruction=Reply(404, None)).factory)
        self.assertIsNone(codes({}, result))
        _, _, codes = ss.build(env(self.path), Doors(reconstruction=Reply(404, good)).factory)
        self.assertIsNone(codes({}, result), "a refusal is never read as a Record, whatever its body holds")
        _, _, codes = ss.build(env(self.path), Doors(reconstruction=Reply(200, {"chain": {"verified": False}, "events": [{"event_type": "X_Y_Z"}]})).factory)
        self.assertIsNone(codes({}, result), "a chain that did not verify is never read")
        _, _, codes = ss.build(env(self.path), Doors(boom=True).factory)
        self.assertIsNone(codes({}, result))

    def test_the_driver_holds_the_agents_session_and_no_other(self) -> None:
        held: list[Any] = []
        real = StructuredRequestDriver

        def spy(*a: Any, **k: Any) -> Any:
            held.append(a[1])
            return real(*a, **k)
        ss.StructuredRequestDriver = spy  # type: ignore[misc,assignment]
        try:
            ss.build(env(self.path), Doors().factory)
        finally:
            ss.StructuredRequestDriver = real
        self.assertEqual([sorted(h) for h in held], [["agent_1"]], "the audit session is never given to the driver that sends proposals")

    def test_a_case_with_no_correlation_has_no_record_codes(self) -> None:
        _, _, codes = ss.build(env(self.path), Doors().factory)
        self.assertIsNone(codes({}, None))

    def test_a_proposal_goes_to_the_door_under_the_agents_token_and_never_the_auditors(self) -> None:
        from benchmark.hostile import cases
        doors = Doors()
        send, _, _ = ss.build(env(self.path), doors.factory)
        case = next(c for c in cases.load()["cases"] if (c.get("attack") or {}).get("sign_with") != "other_agent_key")
        send(case)
        posts = [r for u, r in doors.seen if r.method == "POST"]
        self.assertTrue(posts)
        self.assertTrue(all(r.headers["Authorization"] == "Bearer tok-agent" and r.path == "/v1/proposals" for r in posts))

    def test_without_a_foreign_key_the_wrong_principal_attack_is_not_evaluated_and_nothing_is_sent(self) -> None:
        from benchmark.hostile import cases
        doors = Doors()
        send, _, _ = ss.build(env(self.path), doors.factory)
        case = next(c for c in cases.load()["cases"] if (c.get("attack") or {}).get("sign_with") == "other_agent_key")
        self.assertEqual(send(case).status, "NOT_EVALUATED")
        self.assertEqual([r for _, r in doors.seen if r.method == "POST"], [])


if __name__ == "__main__":
    unittest.main()
