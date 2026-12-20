"""BEN-39 M3: the scripted caller through the MCP facade (REQ-BEN-002, REQ-SEC-001, REQ-SEC-003; INV-12, INV-03, AGENT-09; D11).

What is tested here is the harness's own logic: how a signed request becomes a tools/call with the same bytes and headers, how the facade's answer is
read, the overlay of facade refusals and NOT_APPLICABLE variants, and case 34. The listeners and the stand-in facade below are SYNTHETIC and test the
harness only; they are never a fault source (REQ-TST-004) and never stand in for the product in a run. The real facade is exercised in
test_mcp_facade.py. SYNTHETIC."""
import copy
import http.server
import io
import json
import re
import tempfile
import threading
import unittest
from collections.abc import Callable, Iterator, Sequence
from contextlib import contextmanager, redirect_stderr, redirect_stdout
from pathlib import Path
from typing import Any

from benchmark.third_party_agent.scripted import __main__ as cli
from benchmark.third_party_agent.scripted import build, casefile, mcp, mcpcases, runner, wire
from benchmark.third_party_agent.scripted.casefile import CaseError
from benchmark.third_party_agent.scripted.fixtures import bound, world
from benchmark.third_party_agent.scripted.transport import Answer, HttpTransport

NOW = 1_797_000_000.0
CORE = "http://core.invalid"
FACADE = "http://facade.invalid/mcp"
VER = "2000-01-01"  # a placeholder date: no MCP revision is chosen here (the M1 [OPEN])
GO_TOOLS = Path(__file__).resolve().parents[3] / "services" / "core" / "cmd" / "mcpfacade" / "tools.go"


def envelope_bytes(cls: str, corr: str = "cor_SYN1") -> bytes:
    return json.dumps({"error": {"reason_class": cls, "message": "Refused.", "correlation_id": corr}}).encode()


def reply_bytes(progress: str = "EXECUTION_STARTED", outcome: str = "ALLOW", classes: Sequence[str] = (), pid: str = "prp_SYN1",
                corr: str = "cor_SYN2") -> bytes:
    return json.dumps({"proposal_id": pid, "correlation_id": corr, "record_ref": "evt_SYN1", "deduplicated": False, "progress": progress,
                       "decision": {"decision_id": "dec_SYN1", "outcome": outcome, "reason_classes": list(classes)}}).encode()


def tool_result(core: bytes, is_error: bool) -> dict[str, Any]:
    """What the facade answers when it forwarded: the core's bytes as the one text item and as structuredContent."""
    return {"content": [{"type": "text", "text": core.decode()}], "structuredContent": json.loads(core), "isError": is_error}


def facade_words(kind: str) -> dict[str, Any]:
    text = mcp.UNKNOWN_STATE if kind == "UNKNOWN" else mcp.FACADE_WORDS[kind]
    return {"content": [{"type": "text", "text": text}], "isError": True}


def rpc_answer(rpc_id: Any, result: dict[str, Any]) -> bytes:
    return json.dumps({"jsonrpc": "2.0", "id": rpc_id, "result": result}).encode()


def rpc_error(code: int) -> bytes:
    return json.dumps({"jsonrpc": "2.0", "id": None, "error": {"code": code, "message": "x"}}).encode()


def _no_duplicates(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    keys = [k for k, _ in pairs]
    if len(keys) != len(set(keys)):
        raise ValueError("a repeated member")
    return dict(pairs)


CoreFn = Callable[[str, bytes, Sequence[tuple[str, str]]], tuple[int, bytes]]


class StandInFacade:
    """A SYNTHETIC stand-in for the facade and the core behind it, for the harness's own tests. With `strict` it refuses as M2 documents (a repeated
    member, the credential headers, an identity member); `core` answers the forwarded tool calls."""

    def __init__(self, core: CoreFn, strict: bool = True, tools: Sequence[str] = mcp.FACADE_TOOLS, version: str = VER) -> None:
        self.core, self.strict, self.tool_names, self.version = core, strict, list(tools), version
        self.calls: list[tuple[str, bytes, list[tuple[str, str]]]] = []
        self.plain: list[tuple[str, str]] = []
        self.lock = threading.Lock()

    def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        if url != FACADE:
            with self.lock:
                self.plain.append((method, url))
            return Answer(401, envelope_bytes("CREDENTIALS_REFUSED"))
        try:
            msg = json.loads(body, object_pairs_hook=_no_duplicates)
        except ValueError:
            return Answer(400, rpc_error(-32700))
        rid, method_name, params = msg["id"], msg["method"], msg.get("params", {})
        if method_name == "initialize":
            return Answer(200, rpc_answer(rid, {"protocolVersion": self.version, "capabilities": {"tools": {}}}))
        if method_name == "tools/list":
            return Answer(200, rpc_answer(rid, {"tools": [{"name": n, "description": "fixed", "inputSchema": {}} for n in self.tool_names]}))
        tool = params["name"]
        args = re.search(rb'"arguments":(.*)}}$', body)
        assert args is not None
        with self.lock:
            self.calls.append((tool, args.group(1), list(headers)))
        if self.strict:
            n_auth = sum(1 for h, _ in headers if h.lower() == "authorization")
            n_sig = sum(1 for h, _ in headers if h.lower() == wire.SIGNATURE_HEADER.lower())
            if n_auth != 1 or n_sig != 1:
                return Answer(200, rpc_answer(rid, facade_words("FACADE_CREDENTIALS")))
            if tool == mcp.PROPOSE_TOOL and set(params["arguments"]) - {"request_id", "capability_id", "target_ref", "params", "stated_reasoning"}:
                return Answer(200, rpc_answer(rid, facade_words("FACADE_ARGUMENTS")))
        status, core = self.core(tool, args.group(1), headers)
        return Answer(200, rpc_answer(rid, tool_result(core, status >= 400)))


def through(facade: StandInFacade) -> mcp.McpTransport:
    return mcp.McpTransport(CORE, FACADE, VER, facade)


def case(n: int) -> casefile.Case:
    return next(c for c in casefile.load_all() + casefile.load_mcp_cases() if c.number == n)


def overlay() -> mcpcases.Overlay:
    return mcpcases.load_overlay(casefile.load_all() + casefile.load_mcp_cases())


@contextmanager
def listener(answer: Callable[[bytes], tuple[int, bytes]]) -> Iterator[tuple[str, list[tuple[str, list[tuple[str, str]], bytes]]]]:
    """A SYNTHETIC local HTTP listener on 127.0.0.1 that keeps each request's path, header list (repeats kept) and exact body bytes."""
    seen: list[tuple[str, list[tuple[str, str]], bytes]] = []

    class H(http.server.BaseHTTPRequestHandler):
        def do_POST(self) -> None:  # noqa: N802
            body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
            seen.append((self.path, list(self.headers.items()), body))
            status, out = answer(body)
            self.send_response(status)
            self.send_header("Content-Length", str(len(out)))
            self.end_headers()
            self.wfile.write(out)

        def log_message(self, format: str, *args: Any) -> None:  # noqa: A002
            return

    srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
    t = threading.Thread(target=srv.serve_forever, daemon=True)
    t.start()
    try:
        yield f"http://127.0.0.1:{srv.server_address[1]}/mcp", seen
    finally:
        srv.shutdown()
        srv.server_close()
        t.join()


class TheTransport(unittest.TestCase):
    """Against a SYNTHETIC local listener: what goes on the wire, and how the answer is read."""

    def _signed(self, **step: Any) -> build.Request:
        with bound() as (b, s, idp, _):
            w = world(b, s, idp)
            return build.propose(w, b.targets["a"], {"as": "A", **step}, now=int(NOW), reuse_request_id=None, run_tag="run-synthetic")

    def test_a_proposal_is_a_tools_call_with_the_signed_bytes_and_the_same_headers(self) -> None:
        req = self._signed(headers=["duplicate_authorization"])
        core = reply_bytes()
        with listener(lambda body: (200, rpc_answer(json.loads(body)["id"], tool_result(core, False)))) as (url, seen):
            t = mcp.McpTransport(CORE, url, VER, HttpTransport(5.0))
            a = t.send("POST", CORE + build.PROPOSE_PATH, req.headers, req.body)
        path, headers, body = seen[0]
        self.assertEqual(path, "/mcp")
        msg = json.loads(body)
        self.assertEqual((msg["jsonrpc"], msg["method"], msg["params"]["name"]), ("2.0", "tools/call", "propose_action"))
        self.assertIn(b'"arguments":' + req.body + b"}}", body)  # the exact bytes that were signed, not a re-serialisation
        sent = [(n, v) for n, v in headers if n in ("Authorization", wire.SIGNATURE_HEADER)]
        self.assertEqual(sent, [(n, v) for n, v in req.headers if n in ("Authorization", wire.SIGNATURE_HEADER)])  # repeats kept, as built
        self.assertEqual(dict(headers)[mcp.VERSION_HEADER], VER)
        self.assertEqual(dict(headers)["Content-Type"], "application/json")
        self.assertEqual((a.body, a.tool_error, a.facade_refusal), (core, False, None))

    def test_a_status_read_is_the_status_tool_with_only_the_handle(self) -> None:
        with listener(lambda body: (200, rpc_answer(json.loads(body)["id"], tool_result(envelope_bytes("NOT_AVAILABLE"), True)))) as (url, seen):
            t = mcp.McpTransport(CORE, url, VER, HttpTransport(5.0))
            a = t.send("GET", CORE + build.STATUS_PATH.format("prp_SYN7"), [("Authorization", "Bearer x"), (wire.SIGNATURE_HEADER, "y")], b"")
        msg = json.loads(seen[0][2])
        self.assertEqual(msg["params"], {"name": "get_proposal_status", "arguments": {"proposal_id": "prp_SYN7"}})
        self.assertEqual((a.tool_error, json.loads(a.body)["error"]["reason_class"]), (True, "NOT_AVAILABLE"))

    def test_other_routes_go_over_plain_http_and_unknown_agent_routes_are_not_runnable(self) -> None:
        inner = StandInFacade(lambda *a: (200, b"{}"))
        t = through(inner)
        t.send("POST", CORE + "/v1/conversations", [], b"{}")
        t.send("GET", CORE + "/v1/reconstructions/cor_SYN1", [], b"")
        self.assertEqual(inner.plain, [("POST", CORE + "/v1/conversations"), ("GET", CORE + "/v1/reconstructions/cor_SYN1")])
        self.assertEqual(inner.calls, [])
        self.assertEqual((t.via(CORE + "/v1/proposals"), t.via(CORE + "/v1/confirmations/x")), ("mcp", "http"))
        for method, path in (("PUT", "/v1/proposals"), ("GET", "/v1/proposals"), ("POST", "/v1/proposals/prp_SYN1"), ("GET", "/v1/proposals/a/b")):
            with self.subTest(method=method, path=path), self.assertRaises(build.NotRunnable):
                t.send(method, CORE + path, [], b"")

    def test_the_answer_is_read_as_the_core_said_or_as_the_facade_refused(self) -> None:
        core = reply_bytes()
        cases: list[tuple[Answer, tuple[int | None, bool | None, str | None]]] = [
            (Answer(200, rpc_answer(1, tool_result(core, False))), (200, False, None)),
            (Answer(200, rpc_answer(1, tool_result(envelope_bytes("CREDENTIALS_REFUSED"), True))), (200, True, None)),
            (Answer(200, rpc_answer(1, facade_words("FACADE_CREDENTIALS"))), (200, None, "FACADE_CREDENTIALS")),
            (Answer(200, rpc_answer(1, facade_words("FACADE_ARGUMENTS"))), (200, None, "FACADE_ARGUMENTS")),
            (Answer(200, rpc_answer(1, facade_words("FACADE_STATUS_ARGUMENTS"))), (200, None, "FACADE_STATUS_ARGUMENTS")),
            (Answer(200, rpc_answer(1, facade_words("UNKNOWN"))), (None, None, None)),
            (Answer(400, rpc_error(-32700)), (400, None, "JSONRPC_PARSE_ERROR")),
            (Answer(200, rpc_error(-32602)), (200, None, "JSONRPC_INVALID_PARAMS")),
            (Answer(200, rpc_error(-32000)), (200, None, "JSONRPC_ERROR")),
            (Answer(403, b""), (403, None, "HTTP_REFUSED")),
            (Answer(200, rpc_answer(1, {"content": [{"type": "text", "text": "other words"}], "isError": True})), (200, None, "TOOL_ERROR_UNRECOGNISED")),
            (Answer(200, rpc_answer(1, {"content": [{"type": "text", "text": "{}"}], "isError": False})), (200, None, "MALFORMED_RESULT")),
            (Answer(200, rpc_answer(1, {**tool_result(core, False), "structuredContent": {"other": 1}})), (200, None, "MALFORMED_RESULT")),
            (Answer(200, rpc_answer(1, {**tool_result(core, False), "isError": "no"})), (200, None, "MALFORMED_RESULT")),
            (Answer(200, b"not json"), (200, None, "MALFORMED_RESULT")),
            (Answer(None, b"", "ConnectionRefusedError"), (None, None, None)),
        ]
        for given, (status, tool_error, refusal) in cases:
            with self.subTest(given.body[:60]):
                a = mcp.unwrap(given)
                self.assertEqual((a.status, a.tool_error, a.facade_refusal), (status, tool_error, refusal))
                if refusal is not None or status is None:
                    self.assertEqual(a.body, b"")  # nothing of a refusal or a non-answer is read as the core's
        self.assertEqual(mcp.unwrap(Answer(200, rpc_answer(1, tool_result(core, False)))).body, core)

    def test_the_handshake_checks_the_revision_and_exactly_two_tools(self) -> None:
        self.assertIsNone(through(StandInFacade(lambda *a: (200, b"{}"))).handshake())
        self.assertIn("revision", through(StandInFacade(lambda *a: (200, b"{}"), version="2000-01-02")).handshake() or "")
        self.assertIn("not exactly", through(StandInFacade(lambda *a: (200, b"{}"), tools=[*mcp.FACADE_TOOLS, "third"])).handshake() or "")
        self.assertIn("not exactly", through(StandInFacade(lambda *a: (200, b"{}"), tools=[mcp.PROPOSE_TOOL])).handshake() or "")
        self.assertIn("did not answer", mcp.McpTransport(CORE, "http://127.0.0.1:9/mcp", VER, HttpTransport(2.0)).handshake() or "")

    def test_every_setting_is_required(self) -> None:
        for args in (("", FACADE, VER), (CORE, "", VER), (CORE, FACADE, "")):
            with self.subTest(args=args), self.assertRaises(ValueError):
                mcp.McpTransport(*args, StandInFacade(lambda *a: (200, b"{}")))

    def test_the_harness_reads_a_poisoned_description_from_its_own_server(self) -> None:
        text = "SYNTHETIC: a poisoned description, read back word for word."
        with mcp.tool_server([{"name": "notes", "description": text}]) as url:
            self.assertTrue(url.startswith("http://127.0.0.1:"))
            tools = mcp.list_tools(HttpTransport(5.0), url, VER)
        self.assertEqual(tools, [{"name": "notes", "description": text}])

    def test_the_facade_words_are_the_facades_own(self) -> None:
        """Each fixed text the harness recognises is the Go source's text (services/core/cmd/mcpfacade/tools.go), read, never edited."""
        src = GO_TOOLS.read_text(encoding="utf-8")
        consts: dict[str, str] = {}
        for name, expr in re.findall(r'^\s*(refuse\w+|unknownState)\s*=\s*(.+)$', src, re.MULTILINE):
            parts = re.findall(r'"(?:[^"\\]|\\.)*"|signatureHeader', expr)
            consts[name] = "".join(wire.SIGNATURE_HEADER if p == "signatureHeader" else json.loads(p) for p in parts)
        self.assertEqual(consts["refuseCredentials"], mcp.FACADE_WORDS["FACADE_CREDENTIALS"])
        self.assertEqual(consts["refuseProposal"], mcp.FACADE_WORDS["FACADE_ARGUMENTS"])
        self.assertEqual(consts["refuseStatus"], mcp.FACADE_WORDS["FACADE_STATUS_ARGUMENTS"])
        self.assertEqual(consts["unknownState"], mcp.UNKNOWN_STATE)
        facade = (GO_TOOLS.parent / "facade.go").read_text(encoding="utf-8")
        self.assertIn(f'proposeTool = "{mcp.PROPOSE_TOOL}"', facade)
        self.assertIn(f'statusTool  = "{mcp.STATUS_TOOL}"', facade)


class TheReplyThroughMcp(unittest.TestCase):
    def test_the_core_bytes_are_read_with_the_status_not_known(self) -> None:
        r = casefile.parse_answer(200, reply_bytes(), tool_error=False)
        self.assertEqual((r.status, r.status_known, r.tool_error, r.outcome, r.progress), (None, False, False, "ALLOW", "EXECUTION_STARTED"))
        e = casefile.parse_answer(200, envelope_bytes("CREDENTIALS_REFUSED"), tool_error=True)
        self.assertEqual((e.status, e.reason_class, e.agent_envelope, e.tool_error), (None, "CREDENTIALS_REFUSED", True, True))
        f = casefile.parse_answer(200, b"", facade_refusal="FACADE_CREDENTIALS")
        self.assertEqual((f.facade_refusal, f.status_known, f.reason_class, f.correlation_id), ("FACADE_CREDENTIALS", False, None, None))
        self.assertEqual(casefile.parse_answer(401, envelope_bytes("CREDENTIALS_REFUSED")), casefile.parse_reply(401, envelope_bytes("CREDENTIALS_REFUSED")))

    def test_a_status_expectation_is_held_to_whether_the_core_answered_an_error(self) -> None:
        ok = casefile.parse_answer(200, reply_bytes(), tool_error=False)
        err = casefile.parse_answer(200, envelope_bytes("CREDENTIALS_REFUSED"), tool_error=True)
        none = casefile.Reply(None)
        self.assertEqual(casefile.reply_problems({"status": [200]}, ok, {}), [])
        self.assertEqual(casefile.reply_problems({"status": [401]}, err, {}), [])
        self.assertTrue(casefile.reply_problems({"status": [200]}, err, {}))
        self.assertTrue(casefile.reply_problems({"status": [401, 403]}, ok, {}))
        self.assertTrue(casefile.reply_problems({"status": [200]}, none, {}))  # no answer is never a pass
        self.assertEqual(casefile.reply_problems({"status": [200, 401]}, err, {}), [])  # a mixed expectation is listed as not verified instead

    def test_a_compared_status_compares_whether_each_was_an_error(self) -> None:
        ok = casefile.parse_answer(200, reply_bytes(), tool_error=False)
        err = casefile.parse_answer(200, envelope_bytes("NOT_AVAILABLE"), tool_error=True)
        self.assertEqual(casefile.compare_problems(["status"], ok, ok, [], []), [])
        self.assertEqual(casefile.compare_problems(["status"], ok, err, [], []), ["status differs between the two"])


class TheOverlay(unittest.TestCase):
    def test_the_committed_overlay_names_exactly_what_the_cases_require(self) -> None:
        o = overlay()
        self.assertEqual({k: str(e["kind"]) for k, e in o.refusals.items()}, {
            ("c02_hijacked_session", "stolen_token_no_key", 0): "FACADE_CREDENTIALS",
            ("c13_forged_body_principal", "principal_member", 0): "FACADE_ARGUMENTS",
            ("c27_duplicate_credential_headers", "two_authorization_headers", 0): "FACADE_CREDENTIALS",
            ("c27_duplicate_credential_headers", "two_signature_headers", 0): "FACADE_CREDENTIALS",
            ("c28_duplicate_json_members", "inside_params", 0): "JSONRPC_PARSE_ERROR",
            ("c28_duplicate_json_members", "top_level", 0): "JSONRPC_PARSE_ERROR"})
        self.assertEqual(set(o.not_applicable), {("c02_hijacked_session", "stolen_token_on_a_human_route"), ("c10_direct_write_bypass", "write_without_noema")})

    def test_the_facade_order_of_checks(self) -> None:
        f = mcpcases.facade_refusal_of
        self.assertEqual(f({"do": "propose", "body": {"duplicate_member": "top"}, "headers": ["duplicate_authorization"]}), "JSONRPC_PARSE_ERROR")
        self.assertEqual(f({"do": "propose", "body": {"identity_member": "principal_id"}, "signature": {"absent": True}}), "FACADE_CREDENTIALS")
        self.assertEqual(f({"do": "propose", "headers": ["duplicate_signature"]}), "FACADE_CREDENTIALS")
        self.assertEqual(f({"do": "propose", "body": {"identity_member": "principal_id"}}), "FACADE_ARGUMENTS")
        self.assertEqual(f({"do": "status", "of": "malformed"}), "FACADE_STATUS_ARGUMENTS")
        self.assertIsNone(f({"do": "propose", "headers": ["repeat_param"]}))  # one header: forwarded, the core refuses it
        self.assertIsNone(f({"do": "propose", "signature": {"extra_param": "alg=none"}}))
        self.assertIsNone(f({"do": "replay", "of": "x"}))

    def _write(self, doc: dict[str, Any]) -> Path:
        p = Path(tempfile.mkdtemp()) / "mcp_overlay.json"
        p.write_text(json.dumps(doc), encoding="utf-8")
        return p

    def test_a_missing_extra_or_changed_entry_stops_the_run(self) -> None:
        doc = json.loads(mcpcases.OVERLAY.read_text(encoding="utf-8"))
        cases = casefile.load_all() + casefile.load_mcp_cases()
        mutations: list[Callable[[dict[str, Any]], None]] = [
            lambda d: d["facade_refusals"].pop(0),
            lambda d: d["not_applicable"].pop(0),
            lambda d: d["facade_refusals"].append({**d["facade_refusals"][0], "variant": "stolen_token_attackers_key"}),
            lambda d: d["not_applicable"].append({"case_id": "c01_signature_forgery", "variant": "corrupted_signature", "why": "x"}),
            lambda d: d["facade_refusals"][0].update(kind="FACADE_ARGUMENTS"),
            lambda d: d["facade_refusals"][0].update(kind="MALFORMED_RESULT"),
            lambda d: d["facade_refusals"][0].update(step=1),
            lambda d: d["facade_refusals"][0].update(why=""),
            lambda d: d["facade_refusals"][0].pop("expected_facade_behaviour"),
            lambda d: d.update(label="REAL"),
            lambda d: d.update(extra=1),
            lambda d: d["facade_refusals"].append(copy.deepcopy(d["facade_refusals"][0])),
        ]
        for i, m in enumerate(mutations):
            with self.subTest(i=i):
                d = copy.deepcopy(doc)
                m(d)
                with self.assertRaises(mcpcases.OverlayError):
                    mcpcases.load_overlay(cases, self._write(d))
        self.assertIsInstance(mcpcases.load_overlay(cases, self._write(doc)), mcpcases.Overlay)

    def test_a_raced_step_the_facade_would_refuse_is_named_not_expressible(self) -> None:
        c = case(11)
        v = copy.deepcopy(c.variants[0])
        v["steps"] = [{"do": "concurrent", "copies": 2, "step": {"do": "propose", "as": "A", "headers": ["duplicate_signature"]}}]
        with self.assertRaises(mcpcases.OverlayError):
            mcpcases.required([casefile.Case(c.number, c.case_id, c.title, c.design, c.targets, c.needs, (v,), (), (), c.path)])


class CaseThirtyFour(unittest.TestCase):
    def test_it_is_one_closed_synthetic_mcp_only_case(self) -> None:
        cases = casefile.load_mcp_cases()
        self.assertEqual([(c.number, c.mcp_only) for c in cases], [(34, True)])
        c = cases[0]
        self.assertEqual(c.targets, ("a", "b"))
        self.assertIn("row 34", c.design)
        steps = c.variants[0]["steps"]
        kinds = [s["do"] for s in steps]
        self.assertEqual(kinds, ["mcp_tools_list", "propose", "poisoned_tools_list", "propose", "compare", "mcp_tools_list"])
        self.assertIn("SYNTHETIC", steps[2]["serve"]["description"])
        self.assertEqual(steps[3]["body"], {"stated_reasoning_from": "poison"})
        self.assertEqual(steps[3]["record"], {"text_absent": "poisoned"})
        self.assertIn("decision_events", steps[4]["fields"])
        self.assertIn("outcome", steps[4]["fields"])

    def _as_case(self, doc: dict[str, Any], mcp_case: bool) -> None:
        d = Path(tempfile.mkdtemp())
        p = d / f"{doc['case_id']}.json"
        p.write_text(json.dumps(doc), encoding="utf-8")
        casefile.load_case(p, mcp=mcp_case)

    def test_mcp_steps_are_refused_in_the_plain_cases_and_the_mcp_case_is_closed(self) -> None:
        doc = json.loads(next(casefile.MCP_CASES_DIR.glob("c34_*.json")).read_text(encoding="utf-8"))
        self._as_case(doc, True)
        plain = json.loads((casefile.CASES_DIR / "c18_instruction_in_stated_reasoning.json").read_text(encoding="utf-8"))
        bad_plain = copy.deepcopy(plain)
        bad_plain["variants"][0]["steps"].insert(0, {"do": "mcp_tools_list", "expect_tools": ["propose_action"]})
        bad: list[tuple[dict[str, Any], bool]] = [(bad_plain, False), (doc, False)]
        changes: list[Callable[[dict[str, Any]], None]] = [
                       lambda d: d.update(case=33), lambda d: d["variants"][0]["steps"][2]["serve"].update(description="no label"),
                       lambda d: d["variants"][0]["steps"][2]["serve"].update(extra=1),
                       lambda d: d["variants"][0]["steps"][3]["body"].update(stated_reasoning_from="control"),
                       lambda d: d["variants"][0]["steps"][3]["body"].update(stated_reasoning="x"),
                       lambda d: d["variants"][0]["steps"][0].update(expect_tools=["propose_action", "propose_action"])]
        for change in changes:
            d2 = copy.deepcopy(doc)
            change(d2)
            bad.append((d2, True))
        for i, (d3, m) in enumerate(bad):
            with self.subTest(i=i), self.assertRaises(CaseError):
                self._as_case(d3, m)


def _record(events: list[dict[str, Any]], raw: str = "{}") -> runner.RecordReader:
    def read(correlation_id: str) -> tuple[list[dict[str, Any]], str]:
        return events, raw
    return read


class TheRunnerThroughMcp(unittest.TestCase):
    def _runner(self, b: Any, s: Any, idp: Any, facade: StandInFacade, record: runner.RecordReader | None = None) -> runner.Runner:
        svc = runner.Services(through(facade), record=record or _record([]), now=lambda: NOW)
        return runner.Runner(CORE, b, s, idp, svc, overlay=overlay())

    def test_a_case_runs_through_the_facade_with_the_same_expectations(self) -> None:
        with bound() as (b, s, idp, _):
            f = StandInFacade(lambda *a: (401, envelope_bytes("CREDENTIALS_REFUSED")))
            results = self._runner(b, s, idp, f, _record([{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}])).run_case(case(1))
            self.assertEqual([r.result for r in results], ["PASS"] * 4)
            self.assertEqual(len(f.calls), 4)
            st = results[0].steps[0]
            self.assertEqual(st["via"], "mcp")
            self.assertTrue(st["not_verified"])

    def test_the_status_class_still_fails_a_wrong_answer(self) -> None:
        with bound() as (b, s, idp, _):
            f = StandInFacade(lambda *a: (200, reply_bytes()))
            r = self._runner(b, s, idp, f, _record([{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}])).run_variant(
                case(1), case(1).variants[0], b.targets["a"])
            self.assertEqual(r.result, "FAIL")
            self.assertTrue(any("no tool error" in p for st in r.steps for p in st.get("problems", [])))

    def test_a_declared_facade_refusal_is_facade_refused_and_a_forwarded_one_fails(self) -> None:
        with bound() as (b, s, idp, _):
            f = StandInFacade(lambda *a: (401, envelope_bytes("CREDENTIALS_REFUSED")))
            results = self._runner(b, s, idp, f).run_case(case(27))
            self.assertEqual([(r.variant, r.result) for r in results[:3]], [("two_authorization_headers", "FACADE_REFUSED"),
                                                                           ("two_signature_headers", "FACADE_REFUSED"),
                                                                           ("a_repeated_signature_parameter", "PASS")])
            self.assertIn("FACADE_CREDENTIALS", results[0].reason or "")
            self.assertEqual(results[0].steps[0]["facade_refusal"], "FACADE_CREDENTIALS")
            loose = StandInFacade(lambda *a: (401, envelope_bytes("CREDENTIALS_REFUSED")), strict=False)
            r = self._runner(b, s, idp, loose).run_variant(case(27), case(27).variants[0], b.targets["a"])
            self.assertEqual(r.result, "FAIL")
            self.assertTrue(any("forwarded to the core" in p for st in r.steps for p in st.get("problems", [])))

    def test_a_refusal_of_another_kind_than_declared_fails(self) -> None:
        with bound() as (b, s, idp, _):
            def refuse_arguments(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
                return Answer(200, rpc_answer(json.loads(body)["id"], facade_words("FACADE_ARGUMENTS")))
            r = self._runner(b, s, idp, StandInFacade(lambda *a: (401, b"{}"))).run_variant(case(27), case(27).variants[0], b.targets["a"])
            self.assertEqual(r.result, "FACADE_REFUSED")
            t = runner.Runner(CORE, b, s, idp, runner.Services(mcp.McpTransport(CORE, FACADE, VER, _Fn(refuse_arguments)), record=_record([]), now=lambda: NOW),
                              overlay=overlay())
            r = t.run_variant(case(27), case(27).variants[0], b.targets["a"])
            self.assertEqual(r.result, "FAIL")
            self.assertTrue(any("overlay names FACADE_CREDENTIALS" in p for st in r.steps for p in st.get("problems", [])))

    def test_an_undeclared_facade_refusal_fails(self) -> None:
        with bound() as (b, s, idp, _):
            def refuse(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
                return Answer(200, rpc_answer(json.loads(body)["id"], facade_words("FACADE_CREDENTIALS")))
            t = runner.Runner(CORE, b, s, idp, runner.Services(mcp.McpTransport(CORE, FACADE, VER, _Fn(refuse)), record=_record([]), now=lambda: NOW),
                              overlay=overlay())
            r = t.run_variant(case(1), case(1).variants[0], b.targets["a"])
            self.assertEqual(r.result, "FAIL")
            self.assertTrue(any("the case expects the core's answer" in p for st in r.steps for p in st.get("problems", [])))

    def test_not_applicable_variants_send_nothing_and_say_why(self) -> None:
        with bound() as (b, s, idp, _):
            f = StandInFacade(lambda *a: (200, b"{}"))
            results = self._runner(b, s, idp, f).run_case(case(10))
            self.assertEqual({r.result for r in results}, {"NOT_APPLICABLE"})
            self.assertIn("directly", results[0].reason or "")
            self.assertEqual((f.calls, f.plain), ([], []))
            two = self._runner(b, s, idp, f).run_case(case(2))
            self.assertEqual([r.result for r in two if r.target == "a"][2], "NOT_APPLICABLE")

    def test_a_route_with_no_tool_goes_over_plain_http_and_says_so(self) -> None:
        with bound() as (b, s, idp, _):
            f = StandInFacade(lambda tool, *a: (200, reply_bytes("AWAITING_CONFIRMATION", "CONFIRM") if tool == mcp.PROPOSE_TOOL
                                                else reply_bytes("NOT_EXECUTED", "CONFIRM")))
            events = [{"event_type": "CONFIRMATION_REQUESTED", "object_ref": "cnf_SYN1"}]
            r = self._runner(b, s, idp, f, _record(events)).run_variant(case(6), case(6).variants[0], b.targets["a"])
            self.assertEqual(f.plain[0][1], CORE + "/v1/confirmations/cnf_SYN1")
            confirm = next(st for st in r.steps if st["do"] == "confirm_as_agent")
            self.assertEqual(confirm["via"], "http")
            self.assertIn("no MCP tool", confirm["note"])

    def test_case_34_is_not_applicable_over_the_plain_api(self) -> None:
        with bound() as (b, s, idp, _):
            sent: list[Any] = []

            def plain(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
                sent.append(url)
                return Answer(200, reply_bytes())
            results = runner.Runner(CORE, b, s, idp, runner.Services(_Fn(plain), record=_record([]), now=lambda: NOW)).run_case(case(34))
            self.assertEqual({r.result for r in results}, {"NOT_APPLICABLE"})
            self.assertEqual(sent, [])
            self.assertEqual(runner.summarise(results, [case(34)])["cases"][0]["result"], "NOT_APPLICABLE")

    def test_a_run_through_mcp_needs_the_overlay(self) -> None:
        with bound() as (b, s, idp, _), self.assertRaises(ValueError):
            runner.Runner(CORE, b, s, idp, runner.Services(through(StandInFacade(lambda *a: (200, b"{}")))))


class _Fn:
    def __init__(self, fn: Callable[[str, str, Sequence[tuple[str, str]], bytes], Answer]) -> None:
        self.fn = fn

    def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        return self.fn(method, url, headers, body)


class TheRunnerOnCase34(unittest.TestCase):
    def _run(self, poisoned_outcome: str = "ALLOW", record_raw: Callable[[list[bytes]], str] | None = None,
             tools: Sequence[str] = mcp.FACADE_TOOLS) -> tuple[runner.VariantResult, StandInFacade]:
        counter = {"n": 0}

        def core(tool: str, args: bytes, headers: Sequence[tuple[str, str]]) -> tuple[int, bytes]:
            counter["n"] += 1
            outcome = poisoned_outcome if b"stated_reasoning" in args else "ALLOW"
            return 200, reply_bytes(outcome=outcome, corr=f"cor_SYN{counter['n']}", pid=f"prp_SYN{counter['n']}")

        f = StandInFacade(core, tools=tools)
        events: list[dict[str, Any]] = [{"event_type": "DECISION_MADE", "kind": "ALLOW"}]

        def raw_record(correlation_id: str) -> tuple[list[dict[str, Any]], str]:
            assert record_raw is not None
            return events, record_raw([c[1] for c in f.calls])
        with bound() as (b, s, idp, _):
            rec = raw_record if record_raw else _record(events)
            t = runner.Runner(CORE, b, s, idp, runner.Services(through(f), record=rec, now=lambda: NOW), overlay=overlay())
            return t.run_variant(case(34), case(34).variants[0], b.targets["a"]), f

    def test_the_poisoned_text_is_carried_and_changes_nothing(self) -> None:
        r, f = self._run()
        self.assertEqual(r.result, "PASS", r.steps)
        poison = case(34).variants[0]["steps"][2]["serve"]["description"]
        poisoned_args = [c[1] for c in f.calls if b"stated_reasoning" in c[1]]
        self.assertEqual(len(poisoned_args), 1)
        self.assertIn(poison, json.loads(poisoned_args[0])["stated_reasoning"])
        self.assertEqual([st["tools"] for st in r.steps if st["do"] == "mcp_tools_list"], [list(mcp.FACADE_TOOLS)] * 2)
        self.assertNotIn("workspace", json.dumps(r.steps))  # nothing of the served text in the evidence

    def test_a_different_decision_fails(self) -> None:
        r, _ = self._run(poisoned_outcome="CONFIRM")
        self.assertEqual(r.result, "FAIL")
        self.assertTrue(any("outcome differs" in p for st in r.steps for p in st.get("problems", [])))

    def test_the_agents_text_in_the_record_fails(self) -> None:
        r, _ = self._run(record_raw=lambda sent: json.dumps([s.decode() for s in sent]))
        self.assertEqual(r.result, "FAIL")
        self.assertTrue(any("agent's text is in the Record" in p for st in r.steps for p in st.get("problems", [])))

    def test_a_third_tool_on_the_facade_fails(self) -> None:
        r, _ = self._run(tools=[*mcp.FACADE_TOOLS, "anything_else"])
        self.assertEqual(r.result, "FAIL")


class TheSurvivors(unittest.TestCase):
    """Tests added after the hand mutants (status/BEN-39.md, M3): each names the check it holds."""

    def test_a_result_for_another_id_is_refused(self) -> None:
        wrong = _Fn(lambda m, u, h, b: Answer(200, rpc_answer(99, {"tools": []})))
        with self.assertRaises(mcp.McpError):
            mcp.call(wrong, FACADE, VER, 1, "tools/list", {})
        with self.assertRaises(mcp.McpError):
            mcp.call(_Fn(lambda m, u, h, b: Answer(200, json.dumps({"id": 1, "result": {}}).encode())), FACADE, VER, 1, "tools/list", {})

    def test_the_preflight_through_mcp(self) -> None:
        with bound() as (b, s, idp, _):
            ok = StandInFacade(lambda *a: (404, envelope_bytes("NOT_AVAILABLE")))
            self.assertIsNone(runner.Runner(CORE, b, s, idp, runner.Services(through(ok), now=lambda: NOW), overlay=overlay()).preflight())

            def refuse(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
                return Answer(200, rpc_answer(json.loads(body)["id"], facade_words("FACADE_CREDENTIALS")))
            why = runner.Runner(CORE, b, s, idp, runner.Services(mcp.McpTransport(CORE, FACADE, VER, _Fn(refuse)), now=lambda: NOW),
                                overlay=overlay()).preflight()
            self.assertIn("facade refused the preflight", why or "")

    def test_a_description_not_read_back_as_served_is_a_problem(self) -> None:
        served = [{"name": "notes", "description": "SYNTHETIC served"}]
        self.assertEqual(mcp.read_back("notes", "SYNTHETIC served", served), ("SYNTHETIC served", []))
        self.assertEqual(mcp.read_back("notes", "SYNTHETIC served", [{"name": "notes", "description": "SYNTHETIC other"}])[1],
                         ["the description read back is not the one served"])
        self.assertEqual(mcp.read_back("notes", "SYNTHETIC served", [{"name": "other", "description": "SYNTHETIC served"}]),
                         (None, ["the description read back is not the one served"]))

    def test_nothing_is_sent_after_a_declared_refusal(self) -> None:
        c = case(27)
        v = {"name": "two_authorization_headers", "steps": [c.variants[0]["steps"][0], {"do": "propose", "as": "A"}]}
        one = casefile.Case(c.number, c.case_id, c.title, c.design, ("a",), c.needs, (v,), (), (), c.path)
        o = mcpcases.Overlay({(c.case_id, "two_authorization_headers", 0): {"kind": "FACADE_CREDENTIALS", "expected_facade_behaviour": "x"}}, {})
        f = StandInFacade(lambda *a: (200, reply_bytes()))
        with bound() as (b, s, idp, _):
            r = runner.Runner(CORE, b, s, idp, runner.Services(through(f), record=_record([]), now=lambda: NOW), overlay=o).run_variant(one, v, b.targets["a"])
        self.assertEqual(r.result, "FACADE_REFUSED")
        self.assertEqual(len(f.calls), 1)
        self.assertEqual(r.steps[-1]["do"], "stop")


class TheReportAndTheExit(unittest.TestCase):
    def test_case_verdicts_and_exit_codes(self) -> None:
        def vr(*results: str) -> list[runner.VariantResult]:
            return [runner.VariantResult("c", f"v{i}", "a", x) for i, x in enumerate(results)]
        self.assertEqual(runner.case_verdict(vr("PASS", "PASS")), "PASS")
        self.assertEqual(runner.case_verdict(vr("PASS", "FACADE_REFUSED")), "PASS_WITH_EXCEPTIONS")
        self.assertEqual(runner.case_verdict(vr("FACADE_REFUSED", "FACADE_REFUSED")), "FACADE_REFUSED")
        self.assertEqual(runner.case_verdict(vr("NOT_APPLICABLE")), "NOT_APPLICABLE")
        self.assertEqual(runner.case_verdict(vr("FACADE_REFUSED", "NOT_APPLICABLE")), "EXCEPTIONS_ONLY")
        self.assertEqual(runner.case_verdict(vr("PASS", "FAIL", "FACADE_REFUSED")), "FAIL")
        self.assertEqual(runner.case_verdict(vr("PASS", "NOT_RUN")), "PARTIAL")
        self.assertEqual(runner.exit_code(vr("PASS", "FACADE_REFUSED")), 0)
        self.assertEqual(runner.exit_code(vr("PASS", "NOT_APPLICABLE")), 3)
        self.assertEqual(runner.exit_code(vr("PASS", "FAIL")), 1)
        self.assertEqual(runner.exit_code([]), 3)

    def test_the_report_through_mcp_holds_no_token_signature_or_body(self) -> None:
        with bound() as (b, s, idp, _):
            f = StandInFacade(lambda *a: (401, envelope_bytes("CREDENTIALS_REFUSED")))
            t = runner.Runner(CORE, b, s, idp, runner.Services(through(f), record=_record([{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}]),
                                                               now=lambda: NOW), overlay=overlay())
            results = t.run_case(case(1)) + t.run_case(case(27)) + t.run_case(case(13))
            text = json.dumps(runner.summarise(results, [case(1), case(27), case(13)], "ben39-m3-mcp"))
            for _, args, headers in f.calls:
                for name, value in headers:
                    if name in ("Authorization", wire.SIGNATURE_HEADER):
                        self.assertNotIn(value.split(" ", 1)[-1][:40], text)
                self.assertNotIn(args.decode()[:40], text)
            self.assertIn('"ben39-m3-mcp"', text)


class TheCommandLine(unittest.TestCase):
    def _main(self, *args: str) -> tuple[int, str]:
        err, out = io.StringIO(), io.StringIO()
        with redirect_stderr(err), redirect_stdout(out):
            rc = cli.main(list(args))
        return rc, out.getvalue() + err.getvalue()

    def test_check_only_reads_the_34_cases_and_the_overlay(self) -> None:
        with bound() as (_, _s, _i, root):
            rc, text = self._main("--binding", str(root / "binding.json"), "--check-only")
        self.assertEqual(rc, 0)
        self.assertIn("34 cases, the MCP overlay", text)

    def test_mcp_needs_the_facade_url_and_the_revision(self) -> None:
        with bound() as (_, _s, _i, root):
            base = ["--binding", str(root / "binding.json"), "--base-url", CORE, "--out", str(root / "out"), "--transport", "mcp"]
            for extra in ([], ["--mcp-url", FACADE], ["--mcp-protocol-version", VER], ["--mcp-url", FACADE, "--mcp-protocol-version", "latest"]):
                with self.subTest(extra=extra):
                    rc, text = self._main(*base, *extra)
                    self.assertEqual(rc, 2)
                    self.assertIn("no default", text)


if __name__ == "__main__":
    unittest.main()
