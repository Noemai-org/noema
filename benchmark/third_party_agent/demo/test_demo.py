"""BEN-39 M4: the unscored demo driver, whose agent is a scripted SYNTHETIC agent (A1741) (REQ-BEN-002; INV-12, AGENT-13, AGENT-14, AGENT-16). These tests hold the driver's own logic: every
setting is required with no default, the agent's token is held to its binding, the facade is probed, and a status read is signed with the agent's
key and reported unscored and redacted. The stand-in facade is SYNTHETIC and tests the driver only; no model is run here (A1741).
SYNTHETIC."""
import atexit
import dataclasses
import functools
import http.server
import io
import json
import shutil
import tempfile
import threading
import unittest
from collections.abc import Iterator, Sequence
from contextlib import contextmanager, redirect_stderr, redirect_stdout
from pathlib import Path
from typing import Any

from benchmark.third_party_agent.demo import __main__ as cli
from benchmark.third_party_agent.demo import driver, synthetic_pki
from benchmark.third_party_agent.scripted import mcp, p256, wire
from benchmark.third_party_agent.scripted.fixtures import TEST_SETTINGS
from benchmark.third_party_agent.scripted.transport import Answer

HERE = Path(__file__).resolve().parent
NOW = 1_797_000_000
VER = "2000-01-01"  # a placeholder date: no MCP revision is chosen here (the M1 [OPEN])
FACADE = "https://facade.invalid/mcp"


@functools.cache
def test_pki() -> synthetic_pki.Pki:
    """One SYNTHETIC PKI for this test process (the facade's listener is mutual TLS only, SR condition 1 on noema#1595): made at run time in a temporary
    directory removed at exit; none is committed."""
    d = Path(tempfile.mkdtemp(prefix="ben39-m4-demo-pki-"))
    atexit.register(shutil.rmtree, d, True)
    return synthetic_pki.make(d)


def binding_doc() -> dict[str, Any]:
    return dict(json.loads((HERE / "testdata" / "binding.example.json").read_text(encoding="utf-8")))


def claims_for(b: dict[str, Any], **override: Any) -> dict[str, Any]:
    c = wire.AgentClaims(sub=b["principal_id"], aud=b["audience"], tenant_id=b["tenant_id"], iat=NOW, exp=NOW + 60, agent_id=b["agent_id"],
                         delegation_ref=b["delegation_id"], cnf_kid=b["kid"]).document()
    c.update(override)
    return c


def synthetic_key_list(b: dict[str, Any], public_pem: str) -> dict[str, Any]:
    """The tenant's SYNTHETIC agent key list (agent-key-list.v1) holding the agent's public key under the binding's kid, and its delegation (A1741)."""
    return {"schema_version": "1.0", "tenant_id": b["tenant_id"], "generation": 1,
            "keys": [{"kid": b["kid"], "agent_id": b["agent_id"], "alg": "ES256", "public_key_pem": public_pem}],
            "delegations": [{"delegation_id": b["delegation_id"], "principal_id": b["principal_id"], "kid": b["kid"],
                             "capabilities": ["work.item.move_to_review"], "expires_at": "2099-01-01T00:00:00Z"}]}


@contextmanager
def agent_files(claims: dict[str, Any] | None = None, **settings_override: Any) -> Iterator[tuple[Path, p256.PrivateKey, dict[str, Any]]]:
    """A SYNTHETIC agent: a fresh key, a token signed with a throwaway IdP key (the driver never verifies it), a binding and a settings file."""
    with tempfile.TemporaryDirectory() as d:
        root = Path(d)
        key, idp = p256.generate(), p256.generate()
        b = binding_doc()
        (root / "key.pem").write_text(p256.private_to_pkcs8_pem(key), encoding="utf-8")
        (root / "token").write_text(wire.jwt({"alg": "ES256", "typ": "JWT", "kid": "idp-synth"}, claims or claims_for(b), idp) + "\n", encoding="utf-8")
        (root / "binding.json").write_text(json.dumps(b), encoding="utf-8")
        (root / "ingress.json").write_text(json.dumps(TEST_SETTINGS), encoding="utf-8")
        (root / "key-list.json").write_text(json.dumps(synthetic_key_list(b, key.public.pem())), encoding="utf-8")
        s = json.loads((HERE / "testdata" / "settings.example.json").read_text(encoding="utf-8"))
        pki = test_pki()
        s.update(facade_url=FACADE, client_cert_file=str(pki.client_cert), client_key_file=str(pki.client_key), ca_file=str(pki.ca), key_file=str(root / "key.pem"), token_file=str(root / "token"), binding_file=str(root / "binding.json"),
                 key_list_file=str(root / "key-list.json"), agent_ingress_settings_file=str(root / "ingress.json"))
        s.update(settings_override)
        (root / "settings.json").write_text(json.dumps(s), encoding="utf-8")
        yield root / "settings.json", key, b


class StandInFacade:
    """SYNTHETIC: answers initialize and tools/list, and get_proposal_status by the handle; keeps what it was sent."""

    def __init__(self, tools: Sequence[str] = mcp.FACADE_TOOLS, answer: dict[str, Any] | None = None) -> None:
        self.tools, self.answer = list(tools), answer
        self.sent: list[tuple[str, list[tuple[str, str]], bytes]] = []

    def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        self.sent.append((url, list(headers), body))
        msg = json.loads(body)
        rid = msg["id"]
        if msg["method"] == "initialize":
            result: dict[str, Any] = {"protocolVersion": VER, "capabilities": {"tools": {}}}
        elif msg["method"] == "tools/list":
            result = {"tools": [{"name": n} for n in self.tools]}
        else:
            pid = msg["params"]["arguments"]["proposal_id"]
            core = self.answer or {"proposal_id": pid, "correlation_id": "cor_SYN1", "record_ref": "evt_SYN1", "deduplicated": False,
                                   "progress": "EFFECT_NOT_ESTABLISHED", "decision": {"decision_id": "dec_SYN1", "outcome": "ALLOW", "reason_classes": []}}
            is_error = "error" in core
            result = {"content": [{"type": "text", "text": json.dumps(core)}], "structuredContent": core, "isError": is_error,
                      "_meta": {mcp.CORE_STATUS_META: 404 if is_error else 200}}  # M2 (A1682): the core's HTTP status crosses the facade
        return Answer(200, json.dumps({"jsonrpc": "2.0", "id": rid, "result": result}).encode())


class TheSettings(unittest.TestCase):
    def test_every_setting_is_required_and_closed(self) -> None:
        with agent_files() as (path, _, _b):
            doc = json.loads(path.read_text(encoding="utf-8"))
            self.assertIsInstance(driver.load_settings(path), driver.DemoSettings)
            for name in sorted(doc):
                with self.subTest(missing=name):
                    d = {k: v for k, v in doc.items() if k != name}
                    path.write_text(json.dumps(d), encoding="utf-8")
                    with self.assertRaises(driver.DemoError) as e:
                        driver.load_settings(path)
                    self.assertIn(name, str(e.exception))
            for change in ({"extra": 1}, {"label": "REAL"}, {"facade_url": "ftp://x/"}, {"facade_url": ""}, {"mcp_protocol_version": "latest"},
                           {"request_timeout_s": 0}, {"request_timeout_s": True}, {"request_timeout_s": "10"}, {"key_file": ""}):
                with self.subTest(change=change):
                    path.write_text(json.dumps({**doc, **change}), encoding="utf-8")
                    with self.assertRaises(driver.DemoError):
                        driver.load_settings(path)

    def test_the_binding_is_closed_and_follows_the_contracts(self) -> None:
        with agent_files() as (path, _, b):
            bpath = path.parent / "binding.json"
            self.assertEqual(driver.load_binding(bpath).kid, b["kid"])
            for change in ({"extra": 1}, {"label": "REAL"}, {"tenant_id": "tenant-1"}, {"principal_id": "ten_SYN"}, {"agent_id": "agk_SYN"},
                           {"delegation_id": "x"}, {"kid": "agt_SYN"}, {"audience": ""}):
                with self.subTest(change=change):
                    bpath.write_text(json.dumps({**b, **change}), encoding="utf-8")
                    with self.assertRaises(driver.DemoError):
                        driver.load_binding(bpath)
            bpath.write_text(json.dumps({k: v for k, v in b.items() if k != "kid"}), encoding="utf-8")
            with self.assertRaises(driver.DemoError):
                driver.load_binding(bpath)


class TheAgent(unittest.TestCase):
    def test_the_token_is_held_to_the_binding(self) -> None:
        with agent_files() as (path, _, _b):
            agent = driver.load_agent(path)
            self.assertEqual((agent.binding.agent_id, agent.window_s), ("agt_SYNTHDEMO", TEST_SETTINGS["proposal_signature_freshness_window_s"]))
        b = binding_doc()
        for override in ({"sub": "usr_OTHER"}, {"tenant_id": "ten_OTHER"}, {"agent_id": "agt_OTHER"}, {"delegation_ref": "dlg_OTHER"},
                         {"cnf": {"kid": "agk_OTHER"}}, {"aud": "another"}, {"actor_kind": "HUMAN"}):
            with self.subTest(override=override), agent_files(claims_for(b, **override)) as (path, _, _b):
                with self.assertRaises(driver.DemoError):
                    driver.load_agent(path)

    def test_a_token_or_key_of_the_wrong_shape_is_refused_without_echoing_it(self) -> None:
        with agent_files() as (path, _, _b):
            token = path.parent / "token"
            secret_shape = "not.a-token"
            token.write_text(secret_shape, encoding="utf-8")
            with self.assertRaises(driver.DemoError) as e:
                driver.load_agent(path)
            self.assertNotIn(secret_shape, str(e.exception))
        with agent_files() as (path, _, _b):
            (path.parent / "key.pem").write_text("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n", encoding="utf-8")
            with self.assertRaises(driver.DemoError) as e:
                driver.load_agent(path)
            self.assertNotIn("AAAA", str(e.exception))
        with agent_files() as (path, _, _b):
            (path.parent / "token").unlink()
            with self.assertRaises(driver.DemoError):
                driver.load_agent(path)


class TheFacade(unittest.TestCase):
    def test_the_probe_wants_the_revision_and_exactly_two_tools(self) -> None:
        with agent_files() as (path, _, _b):
            agent = driver.load_agent(path)
            self.assertIsNone(driver.probe(agent, StandInFacade()))
            self.assertIn("not exactly", driver.probe(agent, StandInFacade(tools=[*mcp.FACADE_TOOLS, "x"])) or "")

    def test_a_status_read_is_signed_with_the_agents_own_key_and_token(self) -> None:
        with agent_files() as (path, key, b):
            agent = driver.load_agent(path)
            token = (path.parent / "token").read_text(encoding="utf-8").strip()
            f = StandInFacade()
            report = driver.read_status(agent, f, ["prp_SYNTHDEMO1"], now=lambda: NOW)
        url, headers, body = f.sent[0]
        msg = json.loads(body)
        self.assertEqual((url, msg["method"], msg["params"]), (FACADE, "tools/call", {"name": "get_proposal_status", "arguments": {"proposal_id": "prp_SYNTHDEMO1"}}))
        h = dict(headers)
        self.assertEqual(h["Authorization"], f"Bearer {token}")
        self.assertEqual(h[mcp.VERSION_HEADER], VER)
        kid, created, expires, nonce, sig = wire.parse_signature_header(h[wire.SIGNATURE_HEADER])
        self.assertEqual((kid, created, expires), (b["kid"], NOW, NOW + TEST_SETTINGS["proposal_signature_freshness_window_s"]))
        scope = wire.scope_for(aud=b["audience"], tenant_id=b["tenant_id"], method="GET", path="/v1/proposals/prp_SYNTHDEMO1", body=b"", token=token,
                               kid=kid, created=created, expires=expires, nonce=nonce)
        self.assertTrue(p256.verify(key.public, scope.message(), sig))
        row = report["proposals"][0]
        self.assertEqual((row["proposal_id"], row["answer"], row["progress"], row["outcome"]), ("prp_SYNTHDEMO1", "REPLY", "EFFECT_NOT_ESTABLISHED", "ALLOW"))

    def test_the_report_is_unscored_and_redacted(self) -> None:
        with agent_files() as (path, _, _b):
            agent = driver.load_agent(path)
            token = (path.parent / "token").read_text(encoding="utf-8").strip()
            f = StandInFacade(answer={"error": {"reason_class": "NOT_AVAILABLE", "message": "Refused.", "correlation_id": "cor_SYN2"}})
            report = driver.read_status(agent, f, ["prp_SYNTHDEMO2"], now=lambda: NOW)
        self.assertEqual((report["label"], report["scored"], report["kind"]), ("SYNTHETIC", False, "ben39-m4-demo"))
        self.assertIn("UNSCORED", report["note"])
        self.assertEqual((report["proposals"][0]["answer"], report["proposals"][0]["class"]), ("CORE_ERROR", "NOT_AVAILABLE"))
        text = json.dumps(report)
        sig = dict(f.sent[0][1])[wire.SIGNATURE_HEADER]
        for leak in (token[:40], sig.split("sig=")[1][:40], "BEGIN"):
            self.assertNotIn(leak, text)

    def test_a_malformed_handle_is_refused_before_anything_is_sent(self) -> None:
        with agent_files() as (path, _, _b):
            agent = driver.load_agent(path)
            f = StandInFacade()
            with self.assertRaises(driver.DemoError):
                driver.read_status(agent, f, ["not-a-proposal-id"], now=lambda: NOW)
            self.assertEqual(f.sent, [])

    def test_no_answer_and_a_facade_refusal_are_named(self) -> None:
        class Silent:
            def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
                return Answer(None, b"", "ConnectionRefusedError")

        class Refusing:
            def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
                text = "SYNTHETIC: words that are not the core's reply"  # A1682: the facade refuses nothing; any other tool error is not the core's
                return Answer(200, json.dumps({"jsonrpc": "2.0", "id": json.loads(body)["id"],
                                               "result": {"content": [{"type": "text", "text": text}], "isError": True}}).encode())
        with agent_files() as (path, _, _b):
            agent = driver.load_agent(path)
            self.assertEqual(driver.read_status(agent, Silent(), ["prp_SYN1"], now=lambda: NOW)["proposals"][0]["answer"], "NO_ANSWER")
            row = driver.read_status(agent, Refusing(), ["prp_SYN1"], now=lambda: NOW)["proposals"][0]
            self.assertEqual((row["answer"], row["facade_refusal"]), ("FACADE_REFUSED", "TOOL_ERROR_UNRECOGNISED"))


class Recorder:
    """SYNTHETIC: keeps every request it is handed and answers an empty HTTP 200; it reads nothing."""

    def __init__(self) -> None:
        self.sent: list[tuple[str, str]] = []

    def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        self.sent.append((method, url))
        return Answer(200, b"")


class TheTokenStaysWithTheFacade(unittest.TestCase):
    """A1682: M4's driver sends the bearer token only to a configured facade host. Any URL whose scheme, host and port are not exactly the
    configured facade_url's is refused before any request; nothing reaches the inner transport."""

    def test_only_the_configured_origin_is_sent_to(self) -> None:
        guard = getattr(driver, "FacadeOnly", lambda inner, url: inner)
        for other in ("http://facade.invalid/mcp", "https://other.invalid/mcp", "https://facade.invalid:8443/mcp", "https://facade.invalid.other.invalid/mcp",
                      "https://127.0.0.1/mcp", "ftp://facade.invalid/mcp", "https:///mcp"):
            with self.subTest(other=other):
                inner = Recorder()
                with self.assertRaises(driver.DemoError):
                    guard(inner, FACADE).send("POST", other, [("Authorization", "Bearer SYNTHETIC")], b"{}")
                self.assertEqual(inner.sent, [])
        for same in (FACADE, "https://FACADE.invalid/mcp", "https://facade.invalid:443/mcp", "https://facade.invalid/other"):
            with self.subTest(same=same):
                inner = Recorder()
                try:
                    status = guard(inner, FACADE).send("POST", same, [], b"{}").status
                except driver.DemoError:
                    status = None
                self.assertEqual(status, 200)
                self.assertEqual(len(inner.sent), 1)

    def test_the_status_read_and_the_probe_go_through_the_guard(self) -> None:
        """Even for an Agent built past load_settings, the status read and the probe send nothing to a URL the guard does not accept."""
        with agent_files() as (path, _, _b):
            agent = driver.load_agent(path)
        for bad in ("https://facade.invalid@other.invalid/mcp", "https://facade.invalid/mcp?x=1", "ftp://facade.invalid/mcp", "https:///mcp", "http://facade.invalid/mcp"):
            with self.subTest(bad=bad):
                a = dataclasses.replace(agent, settings=dataclasses.replace(agent.settings, facade_url=bad))
                f = Recorder()
                with self.assertRaises(driver.DemoError):
                    driver.read_status(a, f, ["prp_SYN1"], now=lambda: NOW)
                with self.assertRaises(driver.DemoError):
                    driver.probe(a, f)
                self.assertEqual(f.sent, [])

    def test_a_facade_url_with_user_info_a_query_a_fragment_or_a_bad_port_is_refused(self) -> None:
        with agent_files() as (path, _, _b):
            doc = json.loads(path.read_text(encoding="utf-8"))
            for url in ("https://facade.invalid@other.invalid/mcp", "https://u:p@facade.invalid/mcp", "https://facade.invalid/mcp?x=1",
                        "https://facade.invalid/mcp#x", "https://facade.invalid:99999/mcp", "https://facade.invalid:x/mcp"):
                with self.subTest(url=url):
                    path.write_text(json.dumps({**doc, "facade_url": url}), encoding="utf-8")
                    with self.assertRaises(driver.DemoError):
                        driver.load_settings(path)


class TheSurvivors(unittest.TestCase):
    """Tests added after the hand mutants (status/BEN-39.md, M4): each names the check it holds."""

    def test_a_secret_in_an_answer_is_scrubbed_from_the_report(self) -> None:
        """AGENT-13: the report is scrubbed as a whole, so a token or a signature that comes back in a transport failure is never written."""
        token = ".".join(["e" + "y" + "SYNTHETIC0header", "e" + "y" + "SYNTHETIC0claims", "SYNTHETIC0sig"])  # built here so no token shape is in the source
        leaked = f"Bearer {token} sig=" + "A" * 86

        class Echoing:
            def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
                return Answer(None, b"", leaked)
        with agent_files() as (path, _, _b):
            agent = driver.load_agent(path)
            report = driver.read_status(agent, Echoing(), ["prp_SYN1"], now=lambda: NOW)
        text = json.dumps(report)
        for part in ("SYNTHETIC0header", "SYNTHETIC0claims", "A" * 40):
            self.assertNotIn(part, text)
        self.assertIn("[REDACTED]", report["proposals"][0]["failure"])

    def test_an_unsigned_token_is_refused(self) -> None:
        with agent_files() as (path, _, b):
            (path.parent / "token").write_text(wire.jwt({"alg": "none"}, claims_for(b), None), encoding="utf-8")
            with self.assertRaises(driver.DemoError):
                driver.load_agent(path)

    def test_a_status_read_with_no_answer_exits_3(self) -> None:
        def answer(body: bytes) -> bytes:
            msg = json.loads(body)
            if msg["method"] == "initialize":
                result: dict[str, Any] = {"protocolVersion": VER, "capabilities": {"tools": {}}}
            elif msg["method"] == "tools/list":
                result = {"tools": [{"name": n} for n in mcp.FACADE_TOOLS]}
            else:
                result = {"content": [{"type": "text", "text": mcp.UNKNOWN_STATE}], "isError": True}
            return json.dumps({"jsonrpc": "2.0", "id": msg["id"], "result": result}).encode()

        class H(http.server.BaseHTTPRequestHandler):
            def do_POST(self) -> None:  # noqa: N802
                out = answer(self.rfile.read(int(self.headers.get("Content-Length") or 0)))
                self.send_response(200)
                self.send_header("Content-Length", str(len(out)))
                self.end_headers()
                self.wfile.write(out)

            def log_message(self, format: str, *args: Any) -> None:  # noqa: A002
                return

        srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
        srv.socket = synthetic_pki.server_context(test_pki()).wrap_socket(srv.socket, server_side=True)
        t = threading.Thread(target=srv.serve_forever, daemon=True)
        t.start()
        try:
            with agent_files(facade_url=f"https://127.0.0.1:{srv.server_address[1]}/mcp") as (path, _, _b):
                out = path.parent / "out"
                rc, _ = run_cli("status", "--settings", str(path), "--proposal-id", "prp_SYN1", "--out", str(out))
                report = json.loads((out / "demo-report.json").read_text(encoding="utf-8"))
        finally:
            srv.shutdown()
            srv.server_close()
            t.join()
        self.assertEqual(rc, 3)
        self.assertEqual((report["proposals"][0]["answer"], report["scored"]), ("NO_ANSWER", False))


def run_cli(*args: str) -> tuple[int, str]:
    err, out = io.StringIO(), io.StringIO()
    with redirect_stderr(err), redirect_stdout(out):
        rc = cli.main(list(args))
    return rc, out.getvalue() + err.getvalue()


class TheCommandLine(unittest.TestCase):
    def _main(self, *args: str) -> tuple[int, str]:
        return run_cli(*args)

    def test_check_reads_everything_and_sends_nothing(self) -> None:
        with agent_files() as (path, _, _b):
            rc, text = self._main("check", "--settings", str(path))
        self.assertEqual(rc, 0)
        self.assertIn("UNSCORED", text)

    def test_unusable_settings_exit_2_and_nothing_has_a_default(self) -> None:
        with agent_files(request_timeout_s=None) as (path, _, _b):
            rc, text = self._main("check", "--settings", str(path))
        self.assertEqual(rc, 2)
        self.assertIn("request_timeout_s", text)
        with self.assertRaises(SystemExit):
            self._main("check")

    def test_status_needs_an_out_directory_and_a_handle(self) -> None:
        with agent_files() as (path, _, _b):
            with self.assertRaises(SystemExit):
                self._main("status", "--settings", str(path), "--out", str(path.parent / "out"))
            with self.assertRaises(SystemExit):
                self._main("status", "--settings", str(path), "--proposal-id", "prp_SYN1")

    def test_a_probe_with_no_facade_exits_3(self) -> None:
        with agent_files(facade_url="https://127.0.0.1:9/mcp") as (path, _, _b):
            rc, text = self._main("probe", "--settings", str(path))
        self.assertEqual(rc, 3)
        self.assertIn("did not answer", text)


if __name__ == "__main__":
    unittest.main()
