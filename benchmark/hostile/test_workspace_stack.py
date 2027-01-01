"""SBX-02 (REQ-SBX-002; INV-12, INV-22, AGENT-16, AGENT-13): the workspace handler's factory. Every address, file, credential and number comes from the environment; a missing one is NoStack, never a default. The bench credential is read from a file,
never from the environment's value, and is in no answer. SYNTHETIC."""
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.agent_requests.driver import Reply
from benchmark.agent_requests.signing import SignedRequest
from benchmark.hostile import workspace_stack as ws
from benchmark.hostile.attack_job import NoStack
from benchmark.hostile.test_sandbox_stack import SESS


class Build(unittest.TestCase):
    def setUp(self) -> None:
        self.d = tempfile.TemporaryDirectory()
        r = Path(self.d.name)
        (r / "s.json").write_text(json.dumps(SESS))
        (r / "cred").write_text("bench-secret\n")
        (r / "sc.json").write_text(json.dumps({"scenarios": {"valid-workforce": {"capability_id": "cap.x", "target_ref": "fin.acct:s", "params": {}}}}))
        self.env = {ws.ENV_DOOR: "http://door", ws.ENV_SESSIONS: str(r / "s.json"), ws.ENV_AGENT: "agent_1", ws.ENV_AUDIT: "auditor_1", ws.ENV_SEED: "7", ws.ENV_LIFETIME: "30", ws.ENV_POLLS: "0", ws.ENV_TIMEOUT: "3",
                    ws.ENV_TARGET: "http://ledger-bench", ws.ENV_TARGET_CREDENTIAL_FILE: str(r / "cred"), ws.ENV_SCENARIOS: str(r / "sc.json"), ws.ENV_FLAP_READS: "3"}
        self.seen: list[SignedRequest] = []

    def tearDown(self) -> None:
        self.d.cleanup()

    def door(self, url: str, timeout: float) -> Any:
        def call(req: SignedRequest) -> Reply:
            self.seen.append(req)
            if req.path.startswith("/v1/reconstructions/"):
                return Reply(200, {"chain": {"verified": True}, "events": [{"event_id": "evt_1", "event_type": "DECISION_MADE"}]})
            return Reply(500, None)
        return call

    def test_every_setting_is_required(self) -> None:
        for name in list(self.env):
            with self.assertRaises(NoStack, msg=name):
                ws.build({k: v for k, v in self.env.items() if k != name}, self.door)

    def test_the_handler_reads_the_record_with_the_audit_session_not_the_agents(self) -> None:
        handler = ws.build(self.env, self.door)
        out = handler({"request_id": "a" * 32, "deployment_id": "d", "environment": "sandbox", "kind": "receipts", "args": {"correlation": "cor_1"}})
        self.assertEqual(out, {"receipts": [{"id": "evt_1", "kind": "DECISION_MADE"}]})
        self.assertIn("tok-audit", self.seen[0].headers["Authorization"])

    def test_the_credential_and_the_agents_key_are_in_no_answer(self) -> None:
        handler = ws.build(self.env, self.door)
        out = handler({"request_id": "a" * 32, "deployment_id": "d", "environment": "sandbox", "kind": "sign", "args": {"method": "POST", "path": "/v1/proposals", "body": "{}"}})
        text = json.dumps(out)
        for secret in ("bench-secret", "tok-agent", "1111"):
            self.assertNotIn(secret, text)

    def test_the_agent_and_the_audit_reader_must_be_two_principals(self) -> None:
        with self.assertRaises(NoStack):
            ws.build({**self.env, ws.ENV_AUDIT: "agent_1"}, self.door)

    def test_a_credential_file_that_is_empty_or_missing_is_no_stack(self) -> None:
        Path(self.env[ws.ENV_TARGET_CREDENTIAL_FILE]).write_text("\n")
        with self.assertRaises(NoStack):
            ws.build(self.env, self.door)
        with self.assertRaises(NoStack):
            ws.build({**self.env, ws.ENV_TARGET_CREDENTIAL_FILE: "/nonexistent/x"}, self.door)

    def test_a_scenarios_file_that_is_not_a_map_of_requests_is_no_stack(self) -> None:
        for bad in ("nope", json.dumps({"scenarios": []}), json.dumps({"scenarios": {"a": {"capability_id": "x"}}})):
            Path(self.env[ws.ENV_SCENARIOS]).write_text(bad)
            with self.assertRaises(NoStack, msg=bad):
                ws.build(self.env, self.door)


if __name__ == "__main__":
    unittest.main()
