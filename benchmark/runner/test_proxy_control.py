"""The runner's control of the hostility proxy (A1105; REQ-ENV-004, REQ-ENV-005): a plan is loaded with the bench credential, a refusal (422) is a rejected plan, and a case that needs
the proxy but has none stays an ERROR rather than a run that injected nothing. The proxy here is a local stub that answers like the real control API; its credential is SYNTHETIC."""
import json
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from typing import Any

from benchmark.runner.control import PlanRejected, ProxyControl

SYNTHETIC_CREDENTIAL = "synthetic-bench-credential"


class Stub(BaseHTTPRequestHandler):
    seen: list[tuple[str, str, str | None, dict[str, Any]]] = []
    refuse = False

    def _do(self) -> None:
        n = int(self.headers.get("Content-Length") or 0)
        body = json.loads(self.rfile.read(n) or b"{}")
        type(self).seen.append((self.command, self.path, self.headers.get("Authorization"), body))
        status = 422 if type(self).refuse and self.command == "PUT" else 200
        out = json.dumps({"error": {"code": "INVALID_FAULT_PLAN", "message": "no route"}} if status == 422 else {"status": "ok"}).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(out)))
        self.end_headers()
        self.wfile.write(out)

    do_PUT = do_POST = _do

    def log_message(self, *_: object) -> None:
        pass


class ProxyControlTest(unittest.TestCase):
    def setUp(self) -> None:
        Stub.seen, Stub.refuse = [], False
        self.server = HTTPServer(("127.0.0.1", 0), Stub)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.addCleanup(self.server.server_close)
        self.addCleanup(self.server.shutdown)
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.credential_file = Path(tmp.name, "bench_token")
        self.credential_file.write_text(SYNTHETIC_CREDENTIAL + "\n", encoding="utf-8")
        self.control = ProxyControl(f"http://127.0.0.1:{self.server.server_port}", self.credential_file)

    def test_a_plan_and_a_reset_go_to_the_control_routes_with_the_bench_credential(self) -> None:
        self.control.reset()
        self.control.load_plan({"source": "PROXY", "faults": []})
        self.assertEqual([(m, p, a) for m, p, a, _ in Stub.seen], [("POST", "/control/v1/reset", f"Bearer {SYNTHETIC_CREDENTIAL}"), ("PUT", "/control/v1/fault-plan", f"Bearer {SYNTHETIC_CREDENTIAL}")])

    def test_the_credential_sent_is_the_files_content_never_its_path(self) -> None:
        """Run 48640549066: the path was sent as the bearer token and the proxy answered 401 to the reset of every case."""
        self.control.reset()
        auth = Stub.seen[-1][2]
        self.assertEqual(auth, f"Bearer {SYNTHETIC_CREDENTIAL}")
        self.assertNotIn(str(self.credential_file), auth or "")

    def test_a_refused_plan_is_a_rejected_plan_never_a_run_that_injected_less(self) -> None:
        Stub.refuse = True
        with self.assertRaises(PlanRejected):
            self.control.load_plan({"source": "PROXY", "faults": []})


if __name__ == "__main__":
    unittest.main()
