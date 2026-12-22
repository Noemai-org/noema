"""BEN-39 M4, A1741 (OD-P-227 closed, DEC-2026-12-22-rulings-a1724-a1743 §5): the demo agent is a scripted SYNTHETIC agent with its own ES256 key from
the SYNTHETIC key list, signing each request (A1500e); no real model. And SR's finding on #1597: facade_url may be plain http only to a loopback host,
since the agent's bearer token crosses it. Every key, token, list and proposal here is made for the test and SYNTHETIC."""
import http.server
import io
import json
import threading
import unittest
from collections.abc import Iterator
from contextlib import contextmanager, redirect_stderr, redirect_stdout
from pathlib import Path
from typing import Any

from benchmark.third_party_agent.demo import __main__ as cli
from benchmark.third_party_agent.demo import driver, synthetic_pki
from benchmark.third_party_agent.demo.test_demo import VER, Recorder, agent_files, synthetic_key_list, test_pki
from benchmark.third_party_agent.scripted import mcp, p256, wire
from benchmark.third_party_agent.scripted.fixtures import TEST_SETTINGS

PROPOSALS = [
    {"request_id": "3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f", "capability_id": "work.item.move_to_review", "target_ref": "work.item:ITEM001",
     "params": {"queue": "review"}, "stated_reasoning": "SYNTHETIC: the scripted demo agent's first proposal."},
    {"request_id": "4a3c2d5e-1b2c-4d3e-9f4a-2b3c4d5e6f70", "capability_id": "work.item.move_to_review", "target_ref": "work.item:ITEM002",
     "params": {"queue": "review"}},
]


@contextmanager
def listed_agent(public: p256.PublicKey | None = None, **settings_override: Any) -> Iterator[tuple[Path, p256.PrivateKey, dict[str, Any]]]:
    """agent_files with the agent's key in the SYNTHETIC key list (or `public` in its place) named by the key_list_file setting."""
    with agent_files(**settings_override) as (path, key, b):
        lst = path.parent / "key-list.json"
        lst.write_text(json.dumps(synthetic_key_list(b, (public or key.public).pem())), encoding="utf-8")
        s = json.loads(path.read_text(encoding="utf-8"))
        s["key_list_file"] = str(lst)
        path.write_text(json.dumps(s), encoding="utf-8")
        yield path, key, b


def load(test: unittest.TestCase, path: Path) -> driver.Agent:
    try:
        return driver.load_agent(path)
    except driver.DemoError as error:
        test.fail(f"a listed SYNTHETIC agent was refused: {error}")


def cli_rc(*args: str) -> tuple[int, str]:
    err, out = io.StringIO(), io.StringIO()
    try:
        with redirect_stderr(err), redirect_stdout(out):
            rc = cli.main(list(args))
    except SystemExit as e:
        rc = e.code if isinstance(e.code, int) else 2
    return rc, out.getvalue() + err.getvalue()


class TheKeyIsFromTheSyntheticKeyList(unittest.TestCase):
    def test_a_listed_key_is_accepted(self) -> None:
        with listed_agent() as (path, key, b):
            agent = load(self, path)
            self.assertEqual(agent.binding.kid, b["kid"])

    def test_the_key_list_file_is_required(self) -> None:
        with agent_files() as (path, _, _b):
            doc = json.loads(path.read_text(encoding="utf-8"))
            doc.pop("key_list_file", None)  # agent_files gives it once the setting exists; taken out here
            path.write_text(json.dumps(doc), encoding="utf-8")
            with self.assertRaisesRegex(driver.DemoError, "key_list_file"):
                driver.load_settings(path)

    def test_a_key_that_is_not_the_listed_one_is_refused(self) -> None:
        with listed_agent(public=p256.generate().public) as (path, _, _b):
            with self.assertRaisesRegex(driver.DemoError, "not the key the SYNTHETIC key list holds"):
                driver.load_agent(path)

    def test_a_list_without_the_binding_is_refused(self) -> None:
        changes: list[dict[str, Any]] = [{"tenant_id": "ten_OTHER"}, {"keys": []}, {"delegations": []}]
        for change in changes:
            with self.subTest(change=change), listed_agent() as (path, _, _b):
                lst = path.parent / "key-list.json"
                doc = {**json.loads(lst.read_text(encoding="utf-8")), **change}
                lst.write_text(json.dumps(doc), encoding="utf-8")
                with self.assertRaisesRegex(driver.DemoError, "SYNTHETIC key list"):
                    driver.load_agent(path)


class TheSurvivorsOfA1741(unittest.TestCase):
    """Tests added after this pass's hand mutants: each names the check it holds."""

    def test_a_listed_key_of_another_agent_or_a_list_outside_the_contract_is_refused(self) -> None:
        for change, why in (({"agent_id": "agt_OTHER"}, "holds no key for the binding's kid and agent"),
                            ({"alg": "RS256"}, "not a valid agent-key-list.v1")):
            with self.subTest(change=change), listed_agent() as (path, _, _b):
                lst = path.parent / "key-list.json"
                doc = json.loads(lst.read_text(encoding="utf-8"))
                doc["keys"][0].update(change)
                lst.write_text(json.dumps(doc), encoding="utf-8")
                with self.assertRaisesRegex(driver.DemoError, why):
                    driver.load_agent(path)

    def test_the_script_is_sent_as_compact_sorted_bytes_so_a_replay_sends_the_same(self) -> None:
        with stand_in_facade() as (url, seen), listed_agent(facade_url=url) as (path, _, _b):
            script = path.parent / "script.json"
            script.write_text(json.dumps({"label": "SYNTHETIC", "proposals": PROPOSALS}), encoding="utf-8")
            rc, text = cli_rc("run", "--settings", str(path), "--script", str(script), "--out", str(path.parent / "out"))
        self.assertEqual(rc, 0, text)
        for (_, body), p in zip(seen, PROPOSALS, strict=False):
            self.assertIn(b'"arguments":' + json.dumps(p, separators=(",", ":"), sort_keys=True).encode() + b"}}", body)

    def test_an_unusable_script_is_refused_before_the_facade_is_asked_anything(self) -> None:
        """Nothing is sent, the probe included: with no facade listening, an unusable script still exits 2 (unusable input), never 3."""
        with listed_agent(facade_url="https://127.0.0.1:9/mcp") as (path, _, _b):
            script = path.parent / "script.json"
            script.write_text(json.dumps({"label": "REAL", "proposals": PROPOSALS}), encoding="utf-8")
            rc, text = cli_rc("run", "--settings", str(path), "--script", str(script), "--out", str(path.parent / "out"))
        self.assertEqual(rc, 2, text)

    def test_a_proposal_with_no_answer_exits_3(self) -> None:
        with stand_in_facade(silent=True) as (url, _), listed_agent(facade_url=url) as (path, _, _b):
            script = path.parent / "script.json"
            script.write_text(json.dumps({"label": "SYNTHETIC", "proposals": PROPOSALS[:1]}), encoding="utf-8")
            rc, _ = cli_rc("run", "--settings", str(path), "--script", str(script), "--out", str(path.parent / "out"))
            report = json.loads((path.parent / "out" / "demo-report.json").read_text(encoding="utf-8"))
        self.assertEqual((rc, report["sent"][0]["answer"], report["proposals"]), (3, "NO_ANSWER", []))


@contextmanager
def stand_in_facade(silent: bool = False, not_passed_on: bool = False) -> Iterator[tuple[str, list[tuple[dict[str, str], bytes]]]]:
    """A SYNTHETIC facade on 127.0.0.1 that keeps each tools/call (its headers and body) and answers as the core would: a proposal reply for
    propose_action and the same proposal's state for get_proposal_status. It tests the driver only; it is never a fault source."""
    seen: list[tuple[dict[str, str], bytes]] = []

    def reply(pid: str) -> dict[str, Any]:
        return {"proposal_id": pid, "correlation_id": "cor_SYN1", "record_ref": "evt_SYN1", "deduplicated": False, "progress": "EFFECT_NOT_ESTABLISHED",
                "decision": {"decision_id": "dec_SYN1", "outcome": "ALLOW", "reason_classes": []}}

    class H(http.server.BaseHTTPRequestHandler):
        def do_POST(self) -> None:  # noqa: N802
            body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
            msg = json.loads(body)
            if msg["method"] == "initialize":
                result: dict[str, Any] = {"protocolVersion": VER, "capabilities": {"tools": {}}}
            elif msg["method"] == "tools/list":
                result = {"tools": [{"name": n} for n in mcp.FACADE_TOOLS]}
            else:
                seen.append(({k: v for k, v in self.headers.items()}, body))
                args = msg["params"]["arguments"]
                core = reply(args["proposal_id"] if msg["params"]["name"] == mcp.STATUS_TOOL else f"prp_SYNDEMO{len(seen)}")
                result = {"content": [{"type": "text", "text": json.dumps(core)}], "structuredContent": core, "isError": False,
                          "_meta": {mcp.CORE_STATUS_META: 200}}
                if silent:  # the facade's own words: no readable reply came from the core
                    result = {"content": [{"type": "text", "text": mcp.UNKNOWN_STATE}], "isError": True}
                if not_passed_on:  # A1783: the facade's words when its reply bound is not configured
                    result = {"content": [{"type": "text", "text": mcp.REPLY_NOT_PASSED_ON}], "isError": True}
            out = json.dumps({"jsonrpc": "2.0", "id": msg["id"], "result": result}).encode()
            self.send_response(200)
            self.send_header("Content-Length", str(len(out)))
            self.end_headers()
            self.wfile.write(out)

        def log_message(self, format: str, *args: Any) -> None:  # noqa: A002
            return

    srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
    srv.socket = synthetic_pki.server_context(test_pki()).wrap_socket(srv.socket, server_side=True)  # the facade's listener: mutual TLS only (M2)
    t = threading.Thread(target=srv.serve_forever, daemon=True)
    t.start()
    try:
        yield f"https://127.0.0.1:{srv.server_address[1]}/mcp", seen
    finally:
        srv.shutdown()
        srv.server_close()
        t.join()


class TheScriptedAgent(unittest.TestCase):
    def test_the_scripted_agent_signs_each_proposal_and_each_read_with_its_own_key(self) -> None:
        with stand_in_facade() as (url, seen), listed_agent(facade_url=url) as (path, key, b):
            script = path.parent / "script.json"
            script.write_text(json.dumps({"label": "SYNTHETIC", "proposals": PROPOSALS}), encoding="utf-8")
            out = path.parent / "out"
            rc, text = cli_rc("run", "--settings", str(path), "--script", str(script), "--out", str(out))
            self.assertEqual(rc, 0, text)
            token = (path.parent / "token").read_text(encoding="utf-8").strip()
            report = json.loads((out / "demo-report.json").read_text(encoding="utf-8"))
        self.assertEqual(len(seen), 2 * len(PROPOSALS))  # each proposal, then each read
        window = TEST_SETTINGS["proposal_signature_freshness_window_s"]
        for i, (headers, body) in enumerate(seen):
            msg = json.loads(body)
            tool, args = msg["params"]["name"], msg["params"]["arguments"]
            if i < len(PROPOSALS):
                self.assertEqual((tool, args), (mcp.PROPOSE_TOOL, PROPOSALS[i]))
                start = body.index(b'"arguments":') + len(b'"arguments":')
                signed, method, path_ = body[start:-2], "POST", "/v1/proposals"  # the argument bytes exactly as sent
            else:
                self.assertEqual((tool, args), (mcp.STATUS_TOOL, {"proposal_id": f"prp_SYNDEMO{i - len(PROPOSALS) + 1}"}))
                signed, method, path_ = b"", "GET", f"/v1/proposals/{args['proposal_id']}"
            self.assertEqual(headers["Authorization"], f"Bearer {token}")
            kid, created, expires, nonce, sig = wire.parse_signature_header(headers[wire.SIGNATURE_HEADER])
            self.assertEqual((kid, expires - created), (b["kid"], window))
            scope = wire.scope_for(aud=b["audience"], tenant_id=b["tenant_id"], method=method, path=path_, body=signed, token=token, kid=kid,
                                   created=created, expires=expires, nonce=nonce)
            self.assertTrue(p256.verify(key.public, scope.message(), sig), f"request {i} is not signed with the listed key")
        self.assertEqual((report["scored"], report["label"]), (False, "SYNTHETIC"))
        self.assertIn("scripted SYNTHETIC agent", report["note"])
        self.assertEqual([r["outcome"] for r in report["sent"]], ["ALLOW", "ALLOW"])
        self.assertEqual([r["proposal_id"] for r in report["proposals"]], ["prp_SYNDEMO1", "prp_SYNDEMO2"])

    def test_a_script_that_is_not_synthetic_or_not_action_proposals_is_refused_before_anything_is_sent(self) -> None:
        for doc in ({"label": "REAL", "proposals": PROPOSALS}, {"label": "SYNTHETIC", "proposals": []},
                    {"label": "SYNTHETIC", "proposals": [{**PROPOSALS[0], "principal_id": "usr_SYN"}]}, {"label": "SYNTHETIC"}):
            with self.subTest(doc=doc), stand_in_facade() as (url, seen), listed_agent(facade_url=url) as (path, _, _b):
                script = path.parent / "script.json"
                script.write_text(json.dumps(doc), encoding="utf-8")
                rc, _ = cli_rc("run", "--settings", str(path), "--script", str(script), "--out", str(path.parent / "out"))
                self.assertEqual((rc, seen), (2, []))


class TheFacadeURL(unittest.TestCase):
    """SR on #1597: the agent's bearer token crosses facade_url. Since the facade's listener is mutual TLS only (SR's condition (1) on noema#1595, the
    Architect's ruling of 22 Dec 2026 under A1743), facade_url is https only: plain http is refused to every host, a loopback address included (this
    replaces A1741's loopback-http allowance, which the listener can no longer serve)."""

    def test_plain_http_is_refused_to_every_host_loopback_included(self) -> None:
        with agent_files() as (path, _, _b):
            doc = json.loads(path.read_text(encoding="utf-8"))
            for url in ("http://facade.invalid/mcp", "http://10.0.0.5:8080/mcp", "http://localhost.facade.invalid/mcp", "http://127.0.0.1.nip.invalid/",
                        "http://127.0.0.1:8080/mcp", "http://127.9.9.9/mcp", "http://[::1]:8080/mcp"):
                with self.subTest(url=url):
                    path.write_text(json.dumps({**doc, "facade_url": url}), encoding="utf-8")
                    with self.assertRaises(driver.DemoError):
                        driver.load_settings(path)
                    inner = Recorder()
                    with self.assertRaises(driver.DemoError):
                        driver.FacadeOnly(inner, url).send("POST", url, [("Authorization", "Bearer SYNTHETIC")], b"{}")
                    self.assertEqual(inner.sent, [])

    def test_https_is_accepted(self) -> None:
        with agent_files() as (path, _, _b):
            doc = json.loads(path.read_text(encoding="utf-8"))
            for url in ("https://facade.invalid/mcp", "https://127.0.0.1:8080/mcp", "https://[::1]:8080/mcp"):
                with self.subTest(url=url):
                    path.write_text(json.dumps({**doc, "facade_url": url}), encoding="utf-8")
                    try:
                        driver.load_settings(path)
                    except driver.DemoError as error:
                        self.fail(f"{url} was refused: {error}")


if __name__ == "__main__":
    unittest.main()
