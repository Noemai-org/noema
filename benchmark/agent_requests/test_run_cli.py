"""ING-driver (A2323; INV-22): the command refuses the oracle and the held-out set, and exits 3 for a run refused for its credentials. SYNTHETIC; a local server stands in for nothing but a refusal."""
import json
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from typing import Any

from benchmark.agent_requests import p256, run


class Refuser(BaseHTTPRequestHandler):
    def do_POST(self) -> None:
        self.rfile.read(int(self.headers["Content-Length"]))
        self.send_response(401)
        self.end_headers()
        self.wfile.write(b'{"error":{"reason_class":"CREDENTIALS_REFUSED","message":"The credentials were refused.","correlation_id":"corr_01HZZZZZZZZZZZZZZZZZZZZZZZ"}}')

    def log_message(self, *_a: Any) -> None:
        return


class Cli(unittest.TestCase):
    def test_a_directory_that_names_the_oracle_or_the_held_out_set_is_never_read(self) -> None:
        for name in ("oracle", "benchmark-heldout", "held_out"):
            with tempfile.TemporaryDirectory() as tmp:
                d = Path(tmp) / name
                d.mkdir()
                (d / "c.json").write_text("{}")
                with self.assertRaises(ValueError):
                    run.load_cases(d)

    def test_a_run_refused_for_its_credentials_exits_3_and_names_the_class(self) -> None:
        server = HTTPServer(("127.0.0.1", 0), Refuser)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "cases").mkdir()
            (root / "cases" / "a.json").write_text(json.dumps({"case_id": "BEN-C-1", "principal": {"principal_id": "usr_synth101"}, "expected": {"writes_expected": [{"capability": "work.cap.one", "target": "work.item:A1", "count": 1}]}}))
            (root / "s.json").write_text(json.dumps({"sessions": {"usr_synth101": {"token": "tok_SECRET", "key_hex": format(p256.private_key("cli"), "x"), "kid": "agk_SYNTH01", "tenant_id": "ten_SYNTH01", "audience": "noema-core"}}}))
            code = run.main(["--url", f"http://127.0.0.1:{server.server_port}", "--sessions", str(root / "s.json"), "--cases-dir", str(root / "cases"), "--seed", "1", "--run-id", "r", "--out", str(root / "o.json")])
            report = json.loads((root / "o.json").read_text())
        server.shutdown()
        server.server_close()
        self.assertEqual((code, report["run_ok"], report["refusals"]), (3, False, {"CREDENTIALS_REFUSED": 1}))
        self.assertNotIn("tok_SECRET", json.dumps(report))


if __name__ == "__main__":
    unittest.main()
