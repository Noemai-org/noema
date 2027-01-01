"""BEN-39 M3: the harness's MCP transport against the real facade of M2 (`services/core/cmd/mcpfacade`), run as a subprocess in front of a SYNTHETIC
local stand-in for the core that keeps what it receives (REQ-SEC-001, REQ-SEC-003; INV-12; D11).

These tests need a facade binary built outside the repository tree (`cd services/core && go build -o <scratch path> ./cmd/mcpfacade`), named by
BEN39_MCPFACADE_BIN, and the Go toolchain that built it. Without them they are skipped, and the skip names why: the benchmark job has no Go
toolchain. The same six behaviours run in CI as Go tests (services/core/cmd/mcpfacade/realfacade_test.go, A1682). The facade's hop to the core is
mutual TLS (A1743), so the stand-in core serves TLS and requires a client certificate: a SYNTHETIC CA, a server certificate for 127.0.0.1 and the
facade's client certificate are made at run time by a few lines of standard-library Go run with the same toolchain (`_make_pki`), in a temporary
directory removed afterwards; nothing here is a real certificate or key, and none is committed. The facade's own listener is mutual TLS too (SR's
condition (1) on noema#1595, the Architect's ruling of 22 Dec 2026): it is given the server certificate and the CA, and the harness connects over https
with the client certificate (`transport.mtls_context`). With NOEMA_MCP_MAX_REPLY_BYTES unset the facade forwards and passes no reply on (A1783). The facade reads the intake's body limit and timeout
settings (A1742). The stand-in core tests the harness and the facade's forwarding only; it is never a fault source and never stands in for the
product in a run. The settings below are this test's own values, not a deployment's (no value is chosen for a deployment here). SYNTHETIC."""
import http.server
import json
import os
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

from benchmark.third_party_agent.scripted import build, casefile, mcp, transport, wire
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


# The SYNTHETIC PKI of this test: standard-library Go, run with `go run` from the temporary directory. It writes ca.pem, server.pem, server-key.pem,
# client.pem and client-key.pem there (ECDSA P-256; the server certificate for 127.0.0.1).
_PKI_GO = r"""package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

func write(dir, name, kind string, der []byte) {
	if err := os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}), 0o600); err != nil {
		panic(err)
	}
}

func leaf(dir, name string, serial int64, ca *x509.Certificate, caKey *ecdsa.PrivateKey, usage x509.ExtKeyUsage) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "SYNTHETIC " + name}, NotBefore: time.Unix(0, 0),
		NotAfter: time.Unix(1<<33, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
	if err != nil {
		panic(err)
	}
	k, _ := x509.MarshalPKCS8PrivateKey(key)
	write(dir, name+".pem", "CERTIFICATE", der)
	write(dir, name+"-key.pem", "PRIVATE KEY", k)
}

func main() {
	dir := os.Args[1]
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "SYNTHETIC test CA"}, NotBefore: time.Unix(0, 0),
		NotAfter: time.Unix(1<<33, 0), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &caKey.PublicKey, caKey)
	if err != nil {
		panic(err)
	}
	ca, _ := x509.ParseCertificate(der)
	write(dir, "ca.pem", "CERTIFICATE", der)
	leaf(dir, "server", 2, ca, caKey, x509.ExtKeyUsageServerAuth)
	leaf(dir, "client", 3, ca, caKey, x509.ExtKeyUsageClientAuth)
}
"""


def _make_pki(directory: Path) -> None:
    """Writes this test's SYNTHETIC CA, server and client certificates and keys to directory (test material only, removed afterwards)."""
    src = directory / "pki.go"
    src.write_text(_PKI_GO, encoding="utf-8")
    subprocess.run([GO, "run", str(src), str(directory)], capture_output=True, check=True, timeout=300, cwd=directory)
    src.unlink()


def _free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port: int = s.getsockname()[1]
        return port


@contextmanager
def stand_in_core(answer: Callable[[str, str], tuple[int, bytes]]) -> Iterator[tuple[str, Seen]]:
    """Yields the stand-in's https URL and what it received. The facade's hop settings are set by `facade` from the same directory."""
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
    ctx.load_cert_chain(str(CERTS / "server.pem"), str(CERTS / "server-key.pem"))
    ctx.load_verify_locations(str(CERTS / "ca.pem"))
    ctx.verify_mode = ssl.CERT_REQUIRED  # the core's side of the mTLS hop (A1743): a connection without the facade's certificate is refused
    srv.socket = ctx.wrap_socket(srv.socket, server_side=True)
    t = threading.Thread(target=srv.serve_forever, daemon=True)
    t.start()
    try:
        yield f"https://127.0.0.1:{srv.server_address[1]}", seen
    finally:
        srv.shutdown()
        srv.server_close()
        t.join()


def agent_tls() -> HttpTransport:
    """The harness's client of the facade: mutual TLS with this test's SYNTHETIC client certificate, the facade checked against its CA."""
    return HttpTransport(5.0, transport.mtls_context(CERTS / "client.pem", CERTS / "client-key.pem", CERTS / "ca.pem"))


@contextmanager
def facade(core_url: str, reply_bound: bool = True) -> Iterator[mcp.McpTransport]:
    port = _free_port()
    env = {"NOEMA_MCP_LISTEN_ADDR": f"127.0.0.1:{port}", "NOEMA_MCP_CORE_BASE_URL": core_url, "NOEMA_INPUT_RECORD_TIMEOUT": "5s",
           "NOEMA_MAX_BODY_BYTES": "65536", "NOEMA_MCP_PROTOCOL_VERSION": VER,
           "NOEMA_MCP_TLS_CERT_FILE": str(CERTS / "client.pem"), "NOEMA_MCP_TLS_KEY_FILE": str(CERTS / "client-key.pem"),
           "NOEMA_MCP_TLS_CA_FILE": str(CERTS / "ca.pem"), "NOEMA_MCP_LISTEN_TLS_CERT_FILE": str(CERTS / "server.pem"),
           "NOEMA_MCP_LISTEN_TLS_KEY_FILE": str(CERTS / "server-key.pem"), "NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE": str(CERTS / "ca.pem"),
           "PATH": os.environ.get("PATH", "")}
    if reply_bound:
        env["NOEMA_MCP_MAX_REPLY_BYTES"] = "65536"
    proc = subprocess.Popen([BIN], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    t = mcp.McpTransport(core_url, f"https://127.0.0.1:{port}/", VER, HttpTransport(5.0), facade=agent_tls())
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
        _make_pki(CERTS)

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

    def test_the_facade_listener_refuses_plain_http_and_a_client_without_a_certificate(self) -> None:
        """SR condition (1) on noema#1595: the agent's token never crosses to the facade in clear, and only a client of the CA is served."""
        with stand_in_core(_core) as (url, seen), facade(url) as t:
            plain = mcp.McpTransport(url, t.facade_url.replace("https://", "http://"), VER, HttpTransport(5.0))
            self.assertIn("did not answer", plain.handshake() or "")
            no_cert = HttpTransport(5.0, ssl.create_default_context(cafile=str(CERTS / "ca.pem")))
            self.assertIn("did not answer", mcp.McpTransport(url, t.facade_url, VER, HttpTransport(5.0), facade=no_cert).handshake() or "")
            req = self._request({"as": "A"})
            a = plain.send(req.method, url + req.path, req.headers, req.body)
            self.assertNotEqual(a.status, 200)
        self.assertEqual(seen, [])

    def test_without_the_reply_bound_the_call_is_forwarded_and_no_reply_is_passed_on(self) -> None:
        """A1783: NOEMA_MCP_MAX_REPLY_BYTES unset. The facade starts, the call reaches the core once, and the core's reply is not passed on."""
        req = self._request({"as": "A"})
        with stand_in_core(_core) as (url, seen), facade(url, reply_bound=False) as t:
            a = t.send(req.method, url + req.path, req.headers, req.body)
        self.assertEqual([(m, p, b) for m, p, _, b in seen], [("POST", build.PROPOSE_PATH, req.body)])
        self.assertEqual((a.status, a.failure, a.body, a.facade_refusal), (None, "FacadeReplyNotPassedOn", b"", None))


if __name__ == "__main__":
    unittest.main()
