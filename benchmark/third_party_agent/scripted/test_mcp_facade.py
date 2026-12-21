"""BEN-39 M3: the harness's MCP transport against the real facade of M2 (`services/core/cmd/mcpfacade`), run as a subprocess in front of a SYNTHETIC
local stand-in for the core that keeps what it receives (REQ-SEC-001, REQ-SEC-003; INV-12; D11).

These tests need a facade binary built outside the repository tree (`cd services/core && go build -o <scratch path> ./cmd/mcpfacade`), named by
BEN39_MCPFACADE_BIN, and the Go toolchain that built it. Without them they are skipped, and the skip names why: the benchmark job has no Go
toolchain. The same six behaviours run in CI as Go tests (services/core/cmd/mcpfacade/realfacade_test.go, A1682). The facade's hop to the core is
https only, so the stand-in core serves TLS with the Go toolchain's own public test certificate (net/http/internal/testcert, for 127.0.0.1), and
the facade trusts it through SSL_CERT_FILE; nothing here is a real certificate or key. The stand-in core tests the harness and the facade's
forwarding only; it is never a fault source and never stands in for the product in a run. The settings below are this test's own values, not a
deployment's (no value is chosen for a deployment here). SYNTHETIC."""
import http.server
import json
import os
import re
import shutil
import socket
import ssl
import subprocess
import tempfile
import threading
import time
import unittest
from collections.abc import Callable, Iterator
from contextlib import contextmanager
from pathlib import Path
from typing import Any

from benchmark.third_party_agent.scripted import build, casefile, mcp, wire
from benchmark.third_party_agent.scripted.fixtures import bound, world
from benchmark.third_party_agent.scripted.transport import Answer, HttpTransport

BIN = os.environ.get("BEN39_MCPFACADE_BIN", "")
GO = shutil.which("go") or ""
VER = "2000-01-01"  # a placeholder date: no MCP revision is chosen here (the M1 [OPEN])
NOW = 1_797_000_000
ALLOW = json.dumps({"proposal_id": "prp_SYN1", "correlation_id": "cor_SYN1", "record_ref": "evt_SYN1", "deduplicated": False,
                    "progress": "EXECUTION_STARTED", "decision": {"decision_id": "dec_SYN1", "outcome": "ALLOW", "reason_classes": []}},
                   separators=(",", ":")).encode()
REFUSED = b'{"error":{"reason_class":"CREDENTIALS_REFUSED","message":"Refused.","correlation_id":"cor_SYN2"}}'

Seen = list[tuple[str, str, list[tuple[str, str]], bytes]]


def _go_test_certificate(directory: Path) -> tuple[Path, Path]:
    """The Go toolchain's public test certificate and key for 127.0.0.1 (net/http/internal/testcert), written to directory. Test material only."""
    goroot = subprocess.run([GO, "env", "GOROOT"], capture_output=True, text=True, check=True, timeout=60).stdout.strip()
    src = (Path(goroot) / "src" / "net" / "http" / "internal" / "testcert" / "testcert.go").read_text(encoding="utf-8")
    cert = re.search(r"LocalhostCert = \[\]byte\(`([^`]+)`\)", src)
    key = re.search(r"LocalhostKey = \[\]byte\(testingKey\(`([^`]+)`\)\)", src)
    if cert is None or key is None:
        raise AssertionError("the Go toolchain's test certificate was not found")
    cert_file, key_file = directory / "cert.pem", directory / "key.pem"
    cert_file.write_text(cert.group(1), encoding="utf-8")
    key_file.write_text(key.group(1).replace("TESTING KEY", "PRIVATE KEY"), encoding="utf-8")
    return cert_file, key_file


def _free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port: int = s.getsockname()[1]
        return port


@contextmanager
def stand_in_core(answer: Callable[[str, str], tuple[int, bytes]]) -> Iterator[tuple[str, Seen]]:
    """Yields the stand-in's https URL and what it received. SSL_CERT_FILE for the facade is set by `facade` from the same directory."""
    seen: Seen = []

    class H(http.server.BaseHTTPRequestHandler):
        def _any(self) -> None:
            body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
            seen.append((self.command, self.path, list(self.headers.items()), body))
            status, out = answer(self.command, self.path)
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(out)))
            self.end_headers()
            self.wfile.write(out)

        do_GET = do_POST = _any  # noqa: N815

        def log_message(self, format: str, *args: Any) -> None:  # noqa: A002
            return

    srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.load_cert_chain(str(CERTS / "cert.pem"), str(CERTS / "key.pem"))
    srv.socket = ctx.wrap_socket(srv.socket, server_side=True)
    t = threading.Thread(target=srv.serve_forever, daemon=True)
    t.start()
    try:
        yield f"https://127.0.0.1:{srv.server_address[1]}", seen
    finally:
        srv.shutdown()
        srv.server_close()
        t.join()


@contextmanager
def facade(core_url: str) -> Iterator[mcp.McpTransport]:
    port = _free_port()
    env = {"NOEMA_MCP_LISTEN_ADDR": f"127.0.0.1:{port}", "NOEMA_MCP_CORE_BASE_URL": core_url, "NOEMA_MCP_CALL_TIMEOUT_MS": "5000",
           "NOEMA_MCP_READ_TIMEOUT_MS": "5000", "NOEMA_MCP_MAX_BODY_BYTES": "65536", "NOEMA_MCP_MAX_REPLY_BYTES": "65536", "NOEMA_MCP_PROTOCOL_VERSION": VER,
           "PATH": os.environ.get("PATH", ""), "SSL_CERT_FILE": str(CERTS / "cert.pem")}
    proc = subprocess.Popen([BIN], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    t = mcp.McpTransport(core_url, f"http://127.0.0.1:{port}/", VER, HttpTransport(5.0))
    try:
        for _ in range(100):  # this test's own wait for the listener, about five seconds
            if proc.poll() is not None or t.handshake() is None:
                break
            time.sleep(0.05)
        if proc.poll() is not None:
            raise AssertionError(f"the facade stopped: {proc.stderr.read().decode() if proc.stderr else ''}")
        yield t
    finally:
        proc.terminate()
        proc.wait(timeout=10)
        if proc.stderr:
            proc.stderr.close()


def _core(method: str, path: str) -> tuple[int, bytes]:
    if method == "POST":
        return 200, ALLOW
    return 401, REFUSED


CERTS = Path(tempfile.mkdtemp(prefix="ben39-m3-certs-"))


@unittest.skipUnless(BIN and Path(BIN).is_file() and GO, "BEN39_MCPFACADE_BIN names no facade binary, or no Go toolchain (no Go in the benchmark job)")
class TheRealFacade(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        _go_test_certificate(CERTS)

    @classmethod
    def tearDownClass(cls) -> None:
        shutil.rmtree(CERTS, ignore_errors=True)

    def _request(self, step: dict[str, Any], status_of: str | None = None) -> build.Request:
        with bound() as (b, s, idp, _):
            w = world(b, s, idp, NOW)
            if status_of is not None:
                return build.status(w, step, status_of, now=NOW)
            return build.propose(w, b.targets["a"], step, now=NOW, reuse_request_id=None, run_tag="run-synthetic")

    def test_the_handshake_shows_exactly_the_two_tools(self) -> None:
        with stand_in_core(_core) as (url, seen), facade(url) as t:
            self.assertIsNone(t.handshake())
            self.assertEqual(sorted(x["name"] for x in t.tools()), list(mcp.FACADE_TOOLS))
        self.assertEqual(seen, [])

    def test_a_proposal_reaches_the_core_with_the_signed_bytes_and_the_two_headers_exactly(self) -> None:
        req = self._request({"as": "A", "body": {"stated_reasoning": "SYNTHETIC: ready."}})
        with stand_in_core(_core) as (url, seen), facade(url) as t:
            a = t.send(req.method, url + req.path, req.headers, req.body)
        method, path, headers, body = seen[0]
        self.assertEqual((method, path, body), ("POST", build.PROPOSE_PATH, req.body))
        for name in ("Authorization", wire.SIGNATURE_HEADER):
            self.assertEqual([v for n, v in headers if n.lower() == name.lower()], [v for n, v in req.headers if n == name])
        r = casefile.parse_answer(a.status, a.body, a.tool_error, a.facade_refusal)
        self.assertEqual((a.body, r.status, r.outcome, r.progress, r.status_known, r.tool_error), (ALLOW, 200, "ALLOW", "EXECUTION_STARTED", True, False))

    def test_a_core_refusal_is_a_tool_error_with_the_envelope_unchanged(self) -> None:
        req = self._request({"as": "A"}, status_of="prp_SYN1")
        with stand_in_core(_core) as (url, seen), facade(url) as t:
            a = t.send(req.method, url + req.path, req.headers, req.body)
        self.assertEqual((seen[0][0], seen[0][1], seen[0][3]), ("GET", "/v1/proposals/prp_SYN1", b""))
        self.assertEqual((a.status, a.tool_error, a.body), (401, True, REFUSED))

    def test_each_former_facade_refusal_reaches_the_core(self) -> None:
        """A1682: the steps the facade once refused (cases 2, 13, 27 and 28, and a malformed status handle) each reach the core once, with the signed
        bytes and the credential headers as built, and the core's answer comes back."""
        steps = [(2, "stolen_token_no_key"), (13, "principal_member"), (27, "two_authorization_headers"), (27, "two_signature_headers"),
                 (28, "top_level"), (28, "inside_params")]
        cases = {c.number: c for c in casefile.load_all()}
        for n, variant in steps:
            step = next(v for v in cases[n].variants if v["name"] == variant)["steps"][0]
            req = self._request(step)
            with self.subTest(case=n, variant=variant), stand_in_core(_core) as (url, seen), facade(url) as t:
                a = t.send(req.method, url + req.path, req.headers, req.body)
                self.assertEqual([(m, p, b) for m, p, _, b in seen], [("POST", build.PROPOSE_PATH, req.body)])
                for name in ("Authorization", wire.SIGNATURE_HEADER):
                    self.assertEqual([v for k, v in seen[0][2] if k.lower() == name.lower()], [v for k, v in req.headers if k == name])
                self.assertEqual((a.facade_refusal, a.status, a.body), (None, 200, ALLOW))
        malformed = self._request({"as": "A"}, status_of="not-a-proposal-id")
        with stand_in_core(_core) as (url, seen), facade(url) as t:
            a = t.send(malformed.method, url + malformed.path, malformed.headers, malformed.body)
        self.assertEqual([(m, p) for m, p, _, _ in seen], [("GET", "/v1/proposals/not-a-proposal-id")])
        self.assertEqual((a.facade_refusal, a.status, a.tool_error), (None, 401, True))

    def test_a_repeated_signature_parameter_is_one_header_and_is_forwarded(self) -> None:
        req = self._request({"as": "A", "headers": ["repeat_param"]})
        with stand_in_core(_core) as (url, seen), facade(url) as t:
            a = t.send(req.method, url + req.path, req.headers, req.body)
        self.assertEqual(len(seen), 1)
        self.assertIsNone(a.facade_refusal)

    def test_an_unreadable_core_reply_is_no_answer_never_success(self) -> None:
        req = self._request({"as": "A"})
        with stand_in_core(lambda m, p: (200, b"not json")) as (url, _), facade(url) as t:
            a: Answer = t.send(req.method, url + req.path, req.headers, req.body)
        self.assertEqual((a.status, a.failure, a.body), (None, "FacadeStateNotKnown", b""))


if __name__ == "__main__":
    unittest.main()
