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


class QualifyTarget(Build):
    """DPT-03: the connector qualification is optional as a whole (all four settings or none), the target's own credentials come from file mounts, and a credential never reaches an answer."""

    def qenv(self) -> dict[str, str]:
        r = Path(self.d.name)
        (r / "read").write_text("read-secret\n")
        (r / "write").write_text("write-secret\n")
        return {**self.env, ws.ENV_RUNTIME: "http://ledger-runtime", ws.ENV_RUNTIME_READ_FILE: str(r / "read"), ws.ENV_RUNTIME_WRITE_FILE: str(r / "write"), ws.ENV_QUALIFY_HORIZON: "3600", ws.ENV_QUALIFY_DAYS: "30"}

    def test_with_none_of_the_settings_the_kit_is_not_connected(self) -> None:
        out = ws.build(self.env, self.door)({"request_id": "a" * 32, "deployment_id": "d", "environment": "sandbox", "kind": "qualify", "args": {"connector_id": "c", "command": "fin.cmd.reverse"}})
        self.assertEqual(out, {"error": "QUALIFY_NOT_CONNECTED"})

    def test_a_part_of_the_settings_stops_the_start(self) -> None:
        env = self.qenv()
        for name in (ws.ENV_RUNTIME, ws.ENV_RUNTIME_READ_FILE, ws.ENV_RUNTIME_WRITE_FILE, ws.ENV_QUALIFY_HORIZON, ws.ENV_QUALIFY_DAYS):
            with self.assertRaises(NoStack, msg=name):
                ws.build({k: v for k, v in env.items() if k != name}, self.door)
        for name, bad in ((ws.ENV_QUALIFY_HORIZON, "0"), (ws.ENV_QUALIFY_DAYS, "-1"), (ws.ENV_QUALIFY_DAYS, "soon"), (ws.ENV_RUNTIME_READ_FILE, "/nonexistent/x")):
            with self.assertRaises(NoStack, msg=name):
                ws.build({**env, name: bad}, self.door)

    def test_the_target_gets_its_own_credentials_by_role_and_never_the_synthetic_ones(self) -> None:
        import json as j
        import threading
        from http.server import BaseHTTPRequestHandler, HTTPServer

        seen: list[tuple[str, str]] = []

        class H(BaseHTTPRequestHandler):
            def log_message(self, *a: Any) -> None:
                pass

            def do_GET(self) -> None:  # noqa: N802
                seen.append((self.path, self.headers.get("Authorization", "")))
                out = j.dumps({"records": {}}).encode()
                self.send_response(200)
                self.send_header("Content-Length", str(len(out)))
                self.end_headers()
                self.wfile.write(out)
            do_POST = do_GET

        http = HTTPServer(("127.0.0.1", 0), H)
        threading.Thread(target=http.serve_forever, daemon=True).start()
        base = f"http://127.0.0.1:{http.server_address[1]}"
        try:
            t = ws.SandboxLiveTarget(base, base, "crash_midway", "run1", "fin.cmd.reverse", {"read": "read-secret", "write": "write-secret", "bench": "bench-secret"})
            from benchmark.connector_kit import live

            t._call(base, "GET", "/x", live.READ)
            t._call(base, "GET", "/y", live.WRITE)
            t._call(base, "GET", "/z", live.BENCH)
        finally:
            http.shutdown()
            http.server_close()
        self.assertEqual([a for _, a in seen], ["Bearer read-secret", "Bearer write-secret", "Bearer bench-secret"])
