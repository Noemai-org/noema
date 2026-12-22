"""BEN-39 M3: the harness speaks mutual TLS to the MCP facade (REQ-SEC-001; PERD §36.1; SR's condition (1) on noema#1595 and the Architect's ruling of
22 Dec 2026 under A1743: the facade's own listener is mTLS only), and reads the facade's A1783 words.

The client certificate, its key and the CA the facade's certificate must chain to are named only as file paths, in the binding's closed `mcp` member
(no default; secrets only as file paths). With `--transport mcp` the member is required and the facade's URL must be https. A transport that carries a
client certificate refuses a plain-http URL. Standard library `ssl` only (AGENT-14).

The handshake tests need certificates; the standard library cannot make them, so a SYNTHETIC CA, server and client certificates are made at run time
with standard-library Go in a temporary directory (`test_mcp_facade._make_pki`), and those tests are skipped without a Go toolchain. Nothing here is a
real certificate or key, and none is committed. SYNTHETIC."""
import http.server
import io
import json
import re
import shutil
import ssl
import tempfile
import threading
import unittest
from collections.abc import Iterator
from contextlib import contextmanager, redirect_stderr, redirect_stdout
from pathlib import Path
from typing import Any

from benchmark.third_party_agent.scripted import __main__ as cli
from benchmark.third_party_agent.scripted import mcp, transport
from benchmark.third_party_agent.scripted.fixtures import bound
from benchmark.third_party_agent.scripted.test_mcp import CORE, FACADE, GO_TOOLS, VER, StandInFacade, reply_bytes
from benchmark.third_party_agent.scripted.test_mcp_facade import GO, _make_pki
from benchmark.third_party_agent.scripted.transport import Answer, HttpTransport
from benchmark.third_party_agent.scripted.world import BindingError

MCP_FILES = {"client_cert_file": "/run/mcp/client.pem", "client_key_file": "/run/mcp/client-key.pem", "ca_file": "/run/mcp/ca.pem"}


def _main(*args: str) -> tuple[int, str]:
    err, out = io.StringIO(), io.StringIO()
    with redirect_stderr(err), redirect_stdout(out):
        rc = cli.main(list(args))
    return rc, out.getvalue() + err.getvalue()


class TheBindingMember(unittest.TestCase):
    def test_the_mcp_member_names_three_files_and_is_closed(self) -> None:
        with bound(mcp=MCP_FILES) as (b, _s, _i, _r):
            self.assertEqual(b.mcp, MCP_FILES)
        with bound() as (b, _s, _i, _r):
            self.assertIsNone(b.mcp)  # absent: a plain-HTTP run needs none
        for bad in ({k: v for k, v in MCP_FILES.items() if k != "ca_file"}, {**MCP_FILES, "password": "x"}, {**MCP_FILES, "client_key_file": ""},
                    {**MCP_FILES, "ca_file": 7}, "client.pem"):
            with self.subTest(bad=bad), self.assertRaises(BindingError):
                with bound(mcp=bad):
                    pass


class TheCommandLine(unittest.TestCase):
    def test_mcp_needs_the_binding_member(self) -> None:
        with bound() as (_, _s, _i, root):
            rc, text = _main("--binding", str(root / "binding.json"), "--base-url", CORE, "--out", str(root / "out"), "--transport", "mcp",
                             "--mcp-url", "https://facade.invalid/mcp", "--mcp-protocol-version", VER)
        self.assertEqual(rc, 2)
        self.assertIn("binding.mcp", text)

    def test_mcp_needs_an_https_facade(self) -> None:
        with bound(mcp=MCP_FILES) as (_, _s, _i, root):
            rc, text = _main("--binding", str(root / "binding.json"), "--base-url", CORE, "--out", str(root / "out"), "--transport", "mcp",
                             "--mcp-url", "http://facade.invalid/mcp", "--mcp-protocol-version", VER)
        self.assertEqual(rc, 2)
        self.assertIn("https", text)

    def test_unreadable_tls_files_are_unusable_input(self) -> None:
        with bound(mcp=MCP_FILES) as (_, _s, _i, root):
            rc, text = _main("--binding", str(root / "binding.json"), "--base-url", CORE, "--out", str(root / "out"), "--transport", "mcp",
                             "--mcp-url", "https://facade.invalid/mcp", "--mcp-protocol-version", VER)
        self.assertEqual(rc, 2)
        self.assertIn("cannot be read", text)


class TheTransport(unittest.TestCase):
    def test_a_transport_with_a_client_certificate_refuses_plain_http(self) -> None:
        t = HttpTransport(2.0, ssl.create_default_context())
        with self.assertRaises(ValueError):
            t.send("POST", "http://127.0.0.1:9/mcp", [], b"{}")

    def test_the_tool_calls_go_to_the_facade_transport_and_the_rest_to_the_inner_one(self) -> None:
        inner = StandInFacade(lambda *a: (200, reply_bytes()))
        facade = StandInFacade(lambda *a: (200, reply_bytes()))
        t = mcp.McpTransport(CORE, FACADE, VER, inner, facade=facade)
        self.assertIsNone(t.handshake())
        t.send("POST", CORE + "/v1/proposals", [("Authorization", "Bearer x")], b"{}")
        t.send("GET", CORE + "/v1/reconstructions/cor_SYN1", [], b"")
        self.assertEqual((len(facade.calls), facade.plain), (1, []))
        self.assertEqual((inner.calls, inner.plain), ([], [("GET", CORE + "/v1/reconstructions/cor_SYN1")]))

    def test_a_missing_tls_file_is_named(self) -> None:
        d = Path(tempfile.mkdtemp())
        try:
            for role in ("client certificate", "client key", "CA"):
                files = {"client certificate": d / "c.pem", "client key": d / "k.pem", "CA": d / "ca.pem"}
                for other, path in files.items():
                    if other != role:
                        path.write_text("SYNTHETIC not a certificate", encoding="utf-8")
                    elif path.exists():
                        path.unlink()
                with self.subTest(role=role), self.assertRaises(ValueError) as caught:
                    transport.mtls_context(files["client certificate"], files["client key"], files["CA"])
                self.assertIn(role, str(caught.exception))
        finally:
            shutil.rmtree(d, ignore_errors=True)


class TheFacadeWords(unittest.TestCase):
    def test_the_a1783_words_are_the_facades_own_and_are_no_answer(self) -> None:
        """A1783: with the reply bound unset the facade forwards the call and passes no reply on. Its words are the Go source's, read, never edited, and
        the harness reads them as no answer (the state is not known), never a pass and never a refusal before forwarding."""
        src = GO_TOOLS.read_text(encoding="utf-8")
        found = re.findall(r'^\s*(?:const\s+)?replyUnbounded\s*=\s*(".*")\s*$', src, re.MULTILINE)
        self.assertEqual(len(found), 1)
        self.assertEqual(json.loads(found[0]), getattr(mcp, "REPLY_NOT_PASSED_ON", None))
        a = mcp.unwrap(Answer(200, json.dumps({"jsonrpc": "2.0", "id": 1, "result": {"content": [{"type": "text", "text": json.loads(found[0])}],
                                                                                       "isError": True}}).encode()))
        self.assertEqual((a.status, a.body, a.failure, a.facade_refusal), (None, b"", "FacadeReplyNotPassedOn", None))


@contextmanager
def _mtls_server(certs: Path) -> Iterator[tuple[str, list[str]]]:
    """A SYNTHETIC local listener over mutual TLS (the facade's listener as M2 serves it): its certificate, a client certificate of the CA required."""
    seen: list[str] = []

    class H(http.server.BaseHTTPRequestHandler):
        def do_POST(self) -> None:  # noqa: N802
            self.rfile.read(int(self.headers.get("Content-Length") or 0))
            seen.append(self.path)
            self.send_response(200)
            self.send_header("Content-Length", "2")
            self.end_headers()
            self.wfile.write(b"{}")

        def log_message(self, format: str, *args: Any) -> None:  # noqa: A002
            return

    srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.load_cert_chain(str(certs / "server.pem"), str(certs / "server-key.pem"))
    ctx.load_verify_locations(str(certs / "ca.pem"))
    ctx.verify_mode = ssl.CERT_REQUIRED
    srv.socket = ctx.wrap_socket(srv.socket, server_side=True)
    t = threading.Thread(target=srv.serve_forever, daemon=True)
    t.start()
    try:
        yield f"https://127.0.0.1:{srv.server_address[1]}/mcp", seen
    finally:
        srv.shutdown()
        srv.server_close()
        t.join()


@unittest.skipUnless(GO, "no Go toolchain to make the SYNTHETIC certificates (no Go in the benchmark job)")
class TheHandshake(unittest.TestCase):
    certs: Path

    @classmethod
    def setUpClass(cls) -> None:
        cls.certs = Path(tempfile.mkdtemp(prefix="ben39-m3-tls-"))
        _make_pki(cls.certs)

    @classmethod
    def tearDownClass(cls) -> None:
        shutil.rmtree(cls.certs, ignore_errors=True)

    def _context(self) -> ssl.SSLContext:
        ctx: ssl.SSLContext = transport.mtls_context(self.certs / "client.pem", self.certs / "client-key.pem", self.certs / "ca.pem")
        return ctx

    def test_the_context_is_mutual_tls_with_a_floor_and_the_given_ca_only(self) -> None:
        ctx = self._context()
        self.assertEqual((ctx.verify_mode, ctx.check_hostname, ctx.minimum_version), (ssl.CERT_REQUIRED, True, ssl.TLSVersion.TLSv1_2))
        self.assertEqual(len(ctx.get_ca_certs()), 1)  # the configured CA only, never the system's roots

    def test_a_client_with_the_certificate_reaches_the_facade(self) -> None:
        with _mtls_server(self.certs) as (url, seen):
            a = HttpTransport(5.0, self._context()).send("POST", url, [], b"{}")
        self.assertEqual((a.status, seen), (200, ["/mcp"]))

    def test_a_client_without_the_certificate_does_not(self) -> None:
        ctx = ssl.create_default_context(cafile=str(self.certs / "ca.pem"))
        with _mtls_server(self.certs) as (url, seen):
            a = HttpTransport(5.0, ctx).send("POST", url, [], b"{}")
        self.assertIsNone(a.status)
        self.assertEqual(seen, [])

    def test_a_facade_outside_the_ca_is_refused(self) -> None:
        other = Path(tempfile.mkdtemp(prefix="ben39-m3-tls-other-"))
        try:
            _make_pki(other)
            with _mtls_server(other) as (url, seen):
                a = HttpTransport(5.0, self._context()).send("POST", url, [], b"{}")
            self.assertEqual((a.status, a.failure, seen), (None, "connect_error", []))
        finally:
            shutil.rmtree(other, ignore_errors=True)


if __name__ == "__main__":
    unittest.main()
