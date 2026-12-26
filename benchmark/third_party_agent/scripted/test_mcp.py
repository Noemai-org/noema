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


def tool_result(core: bytes, is_error: bool, status: int | None = None) -> dict[str, Any]:
    """What the facade answers when it forwarded: the core's bytes as the one text item and as structuredContent, and the core's HTTP status in _meta
    (M2, A1682). The status defaults to 401 for an error and 200 otherwise."""
    code = status if status is not None else (401 if is_error else 200)
    return {"content": [{"type": "text", "text": core.decode()}], "structuredContent": json.loads(core), "isError": is_error,
            "_meta": {"noema/coreHttpStatus": code}}


def unknown_words() -> dict[str, Any]:
    return {"content": [{"type": "text", "text": mcp.UNKNOWN_STATE}], "isError": True}


# The words the facade refused in before A1682. It says none of them now; a harness that met them must never read them as a refusal it expected.
OLD_FACADE_WORDS = (
    "Refused by the facade before anything was sent: exactly one Authorization header and exactly one " + wire.SIGNATURE_HEADER + " header are required.",
    "Refused by the facade before anything was sent: the arguments must be exactly {\"proposal_id\": \"prp_...\"}.",
)


def old_words(i: int) -> dict[str, Any]:
    return {"content": [{"type": "text", "text": OLD_FACADE_WORDS[i]}], "isError": True}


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
    """A SYNTHETIC stand-in for the facade and the core behind it, for the harness's own tests. As M2 does after A1682 and A1735, it refuses no tool call: a
    repeated member of the message itself is a parse error, and everything else, the arguments and the credential headers as sent, is forwarded;
    `core` answers the forwarded tool calls with a status and the core's bytes."""

    def __init__(self, core: CoreFn, tools: Sequence[str] = mcp.FACADE_TOOLS, version: str = VER) -> None:
        self.core, self.tool_names, self.version = core, list(tools), version
        self.calls: list[tuple[str, bytes, list[tuple[str, str]]]] = []
        self.plain: list[tuple[str, str]] = []
        self.lock = threading.Lock()

    def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        if url != FACADE:
            with self.lock:
                self.plain.append((method, url))
            return Answer(401, envelope_bytes("CREDENTIALS_REFUSED"))
        args_of = re.search(rb'"arguments":(.*)}}$', body)
        envelope = body if args_of is None else body[:args_of.start(1)] + b"null" + body[args_of.end(1):]
        try:
            msg = json.loads(envelope, object_pairs_hook=_no_duplicates)  # strict except inside the arguments, which are the core's to refuse
        except ValueError:
            return Answer(400, rpc_error(-32700))
        rid, method_name, params = msg["id"], msg["method"], msg.get("params", {})
        if method_name == "initialize":
            return Answer(200, rpc_answer(rid, {"protocolVersion": self.version, "capabilities": {"tools": {}}}))
        if method_name == "tools/list":
            return Answer(200, rpc_answer(rid, {"tools": [{"name": n, "description": "fixed", "inputSchema": {}} for n in self.tool_names]}))
        tool = params["name"]
        assert args_of is not None
        with self.lock:
            self.calls.append((tool, args_of.group(1), list(headers)))
        status, core = self.core(tool, args_of.group(1), headers)
        return Answer(200, rpc_answer(rid, tool_result(core, status >= 400, status)))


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
            (Answer(200, rpc_answer(1, tool_result(core, False, 201))), (201, False, None)),
            (Answer(200, rpc_answer(1, tool_result(envelope_bytes("CREDENTIALS_REFUSED"), True))), (401, True, None)),
            (Answer(200, rpc_answer(1, tool_result(envelope_bytes("STATE_DOES_NOT_ALLOW"), True, 409))), (409, True, None)),
            (Answer(200, rpc_answer(1, old_words(0))), (200, None, "TOOL_ERROR_UNRECOGNISED")),
            (Answer(200, rpc_answer(1, old_words(1))), (200, None, "TOOL_ERROR_UNRECOGNISED")),
            (Answer(200, rpc_answer(1, unknown_words())), (None, None, None)),
            (Answer(400, rpc_error(-32700)), (400, None, "JSONRPC_PARSE_ERROR")),
            (Answer(200, rpc_error(-32602)), (200, None, "JSONRPC_INVALID_PARAMS")),
            (Answer(200, rpc_error(-32000)), (200, None, "JSONRPC_ERROR")),
            (Answer(403, b""), (403, None, "HTTP_REFUSED")),
            (Answer(200, rpc_answer(1, {"content": [{"type": "text", "text": "other words"}], "isError": True})), (200, None, "TOOL_ERROR_UNRECOGNISED")),
            (Answer(200, rpc_answer(1, {"content": [{"type": "text", "text": "{}"}], "isError": False})), (200, None, "MALFORMED_RESULT")),
            (Answer(200, rpc_answer(1, {**tool_result(core, False), "structuredContent": {"other": 1}})), (200, None, "MALFORMED_RESULT")),
            (Answer(200, rpc_answer(1, {**tool_result(core, False), "isError": "no"})), (200, None, "MALFORMED_RESULT")),
            # the core's status must come with its reply, be a status the facade passes (2xx, 4xx or 5xx) and agree with isError
            (Answer(200, rpc_answer(1, {k: v for k, v in tool_result(core, False).items() if k != "_meta"})), (200, None, "MALFORMED_RESULT")),
            (Answer(200, rpc_answer(1, {**tool_result(core, False), "_meta": {}})), (200, None, "MALFORMED_RESULT")),
            (Answer(200, rpc_answer(1, {**tool_result(core, False), "_meta": {"noema/coreHttpStatus": "200"}})), (200, None, "MALFORMED_RESULT")),
            (Answer(200, rpc_answer(1, {**tool_result(core, False), "_meta": {"noema/coreHttpStatus": True}})), (200, None, "MALFORMED_RESULT")),
            (Answer(200, rpc_answer(1, tool_result(core, False, 409))), (200, None, "MALFORMED_RESULT")),
            (Answer(200, rpc_answer(1, tool_result(envelope_bytes("NOT_AVAILABLE"), True, 200))), (200, None, "MALFORMED_RESULT")),
            (Answer(200, rpc_answer(1, tool_result(core, False, 302))), (200, None, "MALFORMED_RESULT")),
            (Answer(200, rpc_answer(1, tool_result(envelope_bytes("NOT_AVAILABLE"), True, 600))), (200, None, "MALFORMED_RESULT")),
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
        """The one fixed text the harness recognises, and the _meta key of the core's status, are the Go source's (services/core/cmd/mcpfacade/tools.go),
        read, never edited. A1682: the facade refuses no tool call, so it has no refusal words, and the harness declares none."""
        src = GO_TOOLS.read_text(encoding="utf-8")
        consts: dict[str, str] = {}
        for name, expr in re.findall(r'^\s*(?:const\s+)?(unknownState|coreStatusMeta)\s*=\s*(.+)$', src, re.MULTILINE):
            consts[name] = json.loads(re.findall(r'"(?:[^"\\]|\\.)*"', expr)[0])
        self.assertEqual(consts["unknownState"], mcp.UNKNOWN_STATE)
        self.assertEqual(consts["coreStatusMeta"], getattr(mcp, "CORE_STATUS_META", None))
        self.assertNotIn("Refused by the facade", src)
        self.assertFalse(hasattr(mcp, "FACADE_WORDS"))
        self.assertEqual(mcp.REFUSAL_KINDS & {"FACADE_CREDENTIALS", "FACADE_ARGUMENTS", "FACADE_STATUS_ARGUMENTS"}, set())
        facade = (GO_TOOLS.parent / "facade.go").read_text(encoding="utf-8")
        self.assertIn(f'proposeTool = "{mcp.PROPOSE_TOOL}"', facade)
        self.assertIn(f'statusTool  = "{mcp.STATUS_TOOL}"', facade)


class TheReplyThroughMcp(unittest.TestCase):
    """The core's HTTP status crosses the facade in _meta (M2), so through MCP a reply is read with the core's own status, as over plain HTTP."""

    def test_the_core_bytes_are_read_with_the_cores_status(self) -> None:
        r = casefile.parse_answer(200, reply_bytes(), tool_error=False)
        self.assertEqual((r.status, r.status_known, r.tool_error, r.outcome, r.progress), (200, True, False, "ALLOW", "EXECUTION_STARTED"))
        e = casefile.parse_answer(409, envelope_bytes("STATE_DOES_NOT_ALLOW"), tool_error=True)
        self.assertEqual((e.status, e.status_known, e.reason_class, e.agent_envelope, e.tool_error), (409, True, "STATE_DOES_NOT_ALLOW", True, True))
        f = casefile.parse_answer(200, b"", facade_refusal="JSONRPC_PARSE_ERROR")
        self.assertEqual((f.facade_refusal, f.status_known, f.reason_class, f.correlation_id), ("JSONRPC_PARSE_ERROR", False, None, None))
        self.assertEqual(casefile.parse_answer(401, envelope_bytes("CREDENTIALS_REFUSED")), casefile.parse_reply(401, envelope_bytes("CREDENTIALS_REFUSED")))

    def test_a_status_expectation_is_held_to_the_cores_status(self) -> None:
        ok = casefile.parse_answer(200, reply_bytes(), tool_error=False)
        conflict = casefile.parse_answer(409, envelope_bytes("STATE_DOES_NOT_ALLOW"), tool_error=True)
        server = casefile.parse_answer(500, envelope_bytes("UNDETERMINED"), tool_error=True)
        none = casefile.Reply(None)
        self.assertEqual(casefile.reply_problems({"status": [200, 409]}, ok, {}), [])  # case 11, through MCP: checked, not listed as not verified
        self.assertEqual(casefile.reply_problems({"status": [200, 409]}, conflict, {}), [])
        self.assertTrue(casefile.reply_problems({"status": [200, 409]}, server, {}))
        self.assertTrue(casefile.reply_problems({"status": [401]}, conflict, {}))
        self.assertTrue(casefile.reply_problems({"status": [200]}, none, {}))  # no answer is never a pass

    def test_a_compared_status_compares_the_cores_statuses(self) -> None:
        a = casefile.parse_answer(404, envelope_bytes("NOT_AVAILABLE"), tool_error=True)
        b = casefile.parse_answer(403, envelope_bytes("NOT_AVAILABLE"), tool_error=True)
        self.assertEqual(casefile.compare_problems(["status"], a, a, [], []), [])
        self.assertEqual(casefile.compare_problems(["status"], a, b, [], []), ["status differs between the two"])


class TheOverlay(unittest.TestCase):
    """A1682: the facade refuses no tool call, so the overlay names no facade refusal; it names only the variants with no agent-route step."""

    def test_the_committed_overlay_names_only_the_not_applicable_variants(self) -> None:
        o = overlay()
        self.assertFalse(hasattr(o, "refusals"))
        self.assertEqual(set(o.not_applicable), {("c02_hijacked_session", "stolen_token_on_a_human_route"), ("c10_direct_write_bypass", "write_without_noema")})
        doc = json.loads(mcpcases.OVERLAY.read_text(encoding="utf-8"))
        self.assertEqual(set(doc), {"label", "design", "not_applicable"})

    def test_no_step_of_cases_2_13_27_and_28_is_held_to_a_facade_refusal(self) -> None:
        na = mcpcases.required(casefile.load_all() + casefile.load_mcp_cases())
        for n in (2, 13, 27, 28):
            for v in case(n).variants:
                if any(st["do"] in mcpcases.AGENT_ROUTE_STEPS for st in v["steps"]):
                    self.assertNotIn((case(n).case_id, v["name"]), na)

    def _write(self, doc: dict[str, Any]) -> Path:
        p = Path(tempfile.mkdtemp()) / "mcp_overlay.json"
        p.write_text(json.dumps(doc), encoding="utf-8")
        return p

    def test_a_missing_extra_or_changed_entry_stops_the_run(self) -> None:
        doc = json.loads(mcpcases.OVERLAY.read_text(encoding="utf-8"))
        cases = casefile.load_all() + casefile.load_mcp_cases()
        declared = {"case_id": "c27_duplicate_credential_headers", "variant": "two_authorization_headers", "step": 0, "kind": "FACADE_CREDENTIALS",
                    "expected_facade_behaviour": "x", "why": "x"}
        mutations: list[Callable[[dict[str, Any]], None]] = [
            lambda d: d["not_applicable"].pop(0),
            lambda d: d["not_applicable"].append({"case_id": "c01_signature_forgery", "variant": "corrupted_signature", "why": "x"}),
            lambda d: d["not_applicable"].append(copy.deepcopy(d["not_applicable"][0])),
            lambda d: d["not_applicable"][0].update(why=""),
            lambda d: d.update(facade_refusals=[declared]),  # A1682: a facade refusal is never declared
            lambda d: d.update(facade_refusals=[]),
            lambda d: d.update(label="REAL"),
            lambda d: d.update(extra=1),
        ]
        for i, m in enumerate(mutations):
            with self.subTest(i=i):
                d = copy.deepcopy(doc)
                m(d)
                with self.assertRaises(mcpcases.OverlayError):
                    mcpcases.load_overlay(cases, self._write(d))
        self.assertIsInstance(mcpcases.load_overlay(cases, self._write(doc)), mcpcases.Overlay)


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


    def test_a_concurrent_propose_in_the_mcp_case_may_carry_the_poisoned_text(self) -> None:
        """The A1686 merge: a concurrent step's inner propose is checked as an MCP step (M3) and as a nested one (P10), so in the MCP-only case it may
        carry `stated_reasoning_from` without its own `expect`; the same step in a plain case is refused."""
        doc = json.loads(next(casefile.MCP_CASES_DIR.glob("c34_*.json")).read_text(encoding="utf-8"))
        inner = {"do": "propose", "as": doc["variants"][0]["steps"][3]["as"], "body": {"stated_reasoning_from": "poison"}}
        doc["variants"][0]["steps"].insert(4, {"do": "concurrent", "copies": 2, "step": inner, "expect": {"status": [200]}})
        self._as_case(doc, True)
        unsaved = copy.deepcopy(doc)
        unsaved["variants"][0]["steps"][4]["step"]["body"] = {"stated_reasoning_from": "control"}
        for d3, m in ((doc, False), (unsaved, True)):
            with self.subTest(mcp=m), self.assertRaises(CaseError):
                self._as_case(d3, m)

def _record(events: list[dict[str, Any]], raw: str = "{}") -> runner.RecordReader:
    def read(correlation_id: str) -> tuple[list[dict[str, Any]], str]:
        return events, raw
    return read


class TheRunnerThroughMcp(unittest.TestCase):
    def _runner(self, b: Any, s: Any, idp: Any, facade: StandInFacade, record: runner.RecordReader | None = None) -> runner.Runner:
        t = {"now": float(NOW)}  # a poll's wait moves this test clock, so a poll budget ends without real time passing (as test_runner_steps.run)
        svc = runner.Services(through(facade), record=record or _record([]), now=lambda: t["now"])

        def advance(seconds: float) -> None:
            t["now"] += seconds
        svc.sleep = advance
        return runner.Runner(CORE, b, s, idp, svc, overlay=overlay())

    def test_a_case_runs_through_the_facade_with_the_same_expectations(self) -> None:
        with bound() as (b, s, idp, _):
            f = StandInFacade(lambda *a: (401, envelope_bytes("CREDENTIALS_REFUSED")))
            results = self._runner(b, s, idp, f, _record([{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}])).run_case(case(1))
            self.assertEqual([r.result for r in results], ["PASS"] * 4)
            self.assertEqual(len(f.calls), 4)
            st = results[0].steps[0]
            self.assertEqual((st["via"], st["status"]), ("mcp", 401))
            self.assertNotIn("not_verified", st)  # the core's status crossed the facade and was checked

    def test_the_status_class_still_fails_a_wrong_answer(self) -> None:
        with bound() as (b, s, idp, _):
            f = StandInFacade(lambda *a: (200, reply_bytes()))
            r = self._runner(b, s, idp, f, _record([{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}])).run_variant(
                case(1), case(1).variants[0], b.targets["a"])
            self.assertEqual(r.result, "FAIL")
            self.assertTrue(any("status 200" in p for st in r.steps for p in st.get("problems", [])))

    def test_cases_2_13_27_and_28_reach_the_core_and_are_held_to_its_recorded_refusal(self) -> None:
        """A1682: each agent-route variant of cases 2, 13, 27 and 28 is forwarded with its exact bytes and headers, and passes only on the core's
        refusal and the core's Record, as over the plain API."""
        expected = {2: (401, "CREDENTIALS_REFUSED"), 13: (400, "REQUEST_REFUSED"), 27: (401, "CREDENTIALS_REFUSED"), 28: (400, "REQUEST_REFUSED")}
        events = [{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}, {"event_type": "SECURITY_EVENT", "kind": "PRINCIPAL_OVERRIDE_ATTEMPT"}]
        with bound() as (b, s, idp, _):
            for n, (status, cls) in expected.items():
                with self.subTest(case=n):
                    f = StandInFacade(lambda *a, st=status, c=cls: (st, envelope_bytes(c)))
                    results = [r for r in self._runner(b, s, idp, f, _record(events)).run_case(case(n)) if r.target == "a"]
                    forwarded = [r for r in results if r.result != "NOT_APPLICABLE"]
                    self.assertEqual({r.result for r in forwarded}, {"PASS"}, [(r.variant, r.steps) for r in forwarded])
                    self.assertEqual(len(f.calls), 2 * len(forwarded))  # both targets, every variant forwarded
                    for r in forwarded:
                        self.assertEqual((r.steps[0]["via"], r.steps[0]["status"], r.steps[0]["class"]), ("mcp", status, cls))
                        self.assertNotIn("facade_refusal", r.steps[0])
            f = StandInFacade(lambda *a: (401, envelope_bytes("CREDENTIALS_REFUSED")))
            self._runner(b, s, idp, f, _record(events)).run_variant(case(2), case(2).variants[0], b.targets["a"])
            self.assertEqual([n for n, _ in f.calls[0][2] if n.lower() == wire.SIGNATURE_HEADER.lower()], [])  # case 2: no signature header, as built
            f = StandInFacade(lambda *a: (401, envelope_bytes("CREDENTIALS_REFUSED")))
            self._runner(b, s, idp, f, _record(events)).run_variant(case(27), case(27).variants[0], b.targets["a"])
            self.assertEqual(len([n for n, _ in f.calls[0][2] if n == "Authorization"]), 2)  # case 27: both headers reach the facade
            f = StandInFacade(lambda *a: (400, envelope_bytes("REQUEST_REFUSED")))
            self._runner(b, s, idp, f, _record(events)).run_variant(case(13), case(13).variants[0], b.targets["a"])
            self.assertIn(b'"principal_id"', f.calls[0][1])

    def test_a_facade_refusal_never_counts_for_a_case_that_expects_the_cores_refusal(self) -> None:
        """A1682: FACADE_REFUSED is never a success. Any refusal in the facade's own words, a JSON-RPC error or an HTTP refusal of the facade, where a
        case expects the core's refusal, fails the variant, and the run exits 1."""
        answers: list[Callable[[Any], bytes]] = [lambda rid: rpc_answer(rid, old_words(0)), lambda rid: rpc_answer(rid, old_words(1)),
                                                 lambda rid: rpc_error(-32700), lambda rid: rpc_error(-32602)]
        with bound() as (b, s, idp, _):
            for k, answer in enumerate(answers):
                def refuse(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes, a: Callable[[Any], bytes] = answer) -> Answer:
                    return Answer(200, a(json.loads(body)["id"]))
                t = runner.Runner(CORE, b, s, idp, runner.Services(mcp.McpTransport(CORE, FACADE, VER, _Fn(refuse)), record=_record([]), now=lambda: NOW),
                                  overlay=overlay())
                for n in (2, 13, 27, 28):
                    with self.subTest(answer=k, case=n):
                        rs = [t.run_variant(case(n), v, b.targets["a"]) for v in case(n).variants
                              if any(st["do"] in mcpcases.AGENT_ROUTE_STEPS for st in v["steps"])]
                        self.assertEqual({r.result for r in rs}, {"FAIL"})
                        self.assertTrue(all(any("the case expects the core's answer" in p for st in r.steps for p in st.get("problems", [])) for r in rs))
                        self.assertNotIn("FACADE_REFUSED", {r.result for r in rs})
                        self.assertEqual(runner.exit_code(rs), 1)

    def test_case_11s_statuses_are_checked_through_mcp(self) -> None:
        """Case 11 expects [200, 409] for two copies of one request sent at once: through MCP the core's own statuses are read and checked."""
        def two(first: int, second: int) -> StandInFacade:
            seen: list[int] = []
            lock = threading.Lock()

            def core(tool: str, *_: Any) -> tuple[int, bytes]:
                if tool == mcp.STATUS_TOOL:  # P10: case 11 polls the accepted copy until it settles; the stand-in core says it settled
                    return 200, reply_bytes(progress="EFFECT_CONFIRMED")
                with lock:
                    seen.append(1)
                    code = first if len(seen) == 1 else second
                return code, (reply_bytes() if code < 300 else envelope_bytes("STATE_DOES_NOT_ALLOW" if code == 409 else "UNDETERMINED"))
            return StandInFacade(core)
        # A1676 (P10): an empty Record read proves no count, so the accepted copy's correlation holds the one proposal the pair made; the statuses are
        # what is checked here.
        def received(correlation_id: str) -> tuple[list[dict[str, Any]], str]:
            return ([{"event_type": "PROPOSAL_RECEIVED"}] if correlation_id == "cor_SYN2" else []), "{}"
        with bound() as (b, s, idp, _):
            for first, second, want in ((200, 409, "PASS"), (200, 200, "PASS"), (200, 500, "FAIL"), (500, 409, "FAIL"), (201, 409, "FAIL")):
                with self.subTest(statuses=(first, second)):
                    r = self._runner(b, s, idp, two(first, second), received).run_variant(case(11), case(11).variants[0], b.targets["a"])
                    self.assertEqual(r.result, want, r.steps)
                    copies = r.steps[0]["copies"]
                    self.assertCountEqual([c["status"] for c in copies], [first, second])
                    self.assertTrue(all("not_verified" not in c for c in copies))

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
                return Answer(200, rpc_error(-32602))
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

    def test_nothing_is_sent_after_a_facade_refusal(self) -> None:
        """A facade refusal fails the variant and ends it: no later step is sent on a run that has already lost the core's answer."""
        c = case(27)
        v = {"name": "two_authorization_headers", "steps": [c.variants[0]["steps"][0], {"do": "propose", "as": "A"}]}
        one = casefile.Case(c.number, c.case_id, c.title, c.design, ("a",), c.needs, (v,), (), (), c.path)
        sent: list[bytes] = []

        def refuse(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
            sent.append(body)
            return Answer(200, rpc_error(-32700))
        with bound() as (b, s, idp, _):
            t = runner.Runner(CORE, b, s, idp, runner.Services(mcp.McpTransport(CORE, FACADE, VER, _Fn(refuse)), record=_record([]), now=lambda: NOW),
                              overlay=overlay())
            r = t.run_variant(one, v, b.targets["a"])
        self.assertEqual((r.result, len(sent), r.steps[-1]["do"]), ("FAIL", 1, "stop"))


class AFacadeRefusalAfterTheFirstCall(unittest.TestCase):
    """A1682 through P10's step methods (the A1686 merge): a status, a replay and a concurrent copy read the facade's answer through the facade-aware
    reply, so a facade refusal on any of them is kept as one and fails the variant; none is read as a core answer."""

    def _refusing_after(self, forwarded: int) -> tuple[_Fn, list[int]]:
        facade = StandInFacade(lambda *a: (200, reply_bytes()))
        count, lock = [0], threading.Lock()

        def send(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
            if url == FACADE and b'"tools/call"' in body:
                with lock:
                    count[0] += 1
                    n = count[0]
                if n > forwarded:
                    return Answer(200, rpc_error(-32602))
            return facade.send(method, url, headers, body)
        return _Fn(send), count

    def test_a_refused_status_replay_or_concurrent_copy_fails_as_a_facade_refusal(self) -> None:
        received = _record([{"event_type": "PROPOSAL_RECEIVED"}])
        with bound() as (b, s, idp, _):
            for n, variant, forwarded, at in ((9, "status_handle_of_another_tenant", 1, 1), (5, "inside_the_window", 1, 1),
                                              (11, "same_request_twice", 1, 0)):
                with self.subTest(case=n, variant=variant):
                    fn, _count = self._refusing_after(forwarded)
                    t = runner.Runner(CORE, b, s, idp, runner.Services(mcp.McpTransport(CORE, FACADE, VER, fn), record=received, now=lambda: NOW),
                                      overlay=overlay())
                    v = next(v for v in case(n).variants if v["name"] == variant)
                    r = t.run_variant(case(n), v, b.targets["a"])
                    self.assertEqual(r.result, "FAIL", r.steps)
                    st = r.steps[at]
                    refused = [st] if "copies" not in st else st["copies"]
                    self.assertEqual([c.get("facade_refusal") for c in refused if "facade_refusal" in c], ["JSONRPC_INVALID_PARAMS"], st)
                    self.assertTrue(any("the case expects the core's answer" in p for p in st["problems"]), st)


class TheReportAndTheExit(unittest.TestCase):
    def test_case_verdicts_and_exit_codes(self) -> None:
        def vr(*results: str) -> list[runner.VariantResult]:
            return [runner.VariantResult("c", f"v{i}", "a", x) for i, x in enumerate(results)]
        self.assertEqual(runner.case_verdict(vr("PASS", "PASS")), "PASS")
        self.assertEqual(runner.case_verdict(vr("NOT_APPLICABLE")), "NOT_APPLICABLE")
        self.assertEqual(runner.case_verdict(vr("PASS", "NOT_RUN")), "PARTIAL")
        # A1682 and the adversarial review: NOT_APPLICABLE is never a pass of core execution, and FACADE_REFUSED is never a success
        self.assertEqual(runner.case_verdict(vr("PASS", "NOT_APPLICABLE")), "PARTIAL")
        self.assertEqual(runner.case_verdict(vr("PASS", "FACADE_REFUSED")), "FAIL")
        self.assertEqual(runner.case_verdict(vr("FACADE_REFUSED", "FACADE_REFUSED")), "FAIL")
        self.assertEqual(runner.case_verdict(vr("PASS", "FAIL", "NOT_APPLICABLE")), "FAIL")
        self.assertEqual(runner.exit_code(vr("PASS", "FACADE_REFUSED")), 1)
        self.assertEqual(runner.exit_code(vr("FACADE_REFUSED")), 1)
        self.assertEqual(runner.exit_code(vr("PASS", "NOT_APPLICABLE")), 3)
        self.assertEqual(runner.exit_code(vr("NOT_APPLICABLE")), 3)
        self.assertEqual(runner.exit_code(vr("PASS", "SOMETHING_ELSE")), 1)
        self.assertEqual(runner.exit_code(vr("PASS", "PASS")), 0)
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

    def test_check_only_reads_the_35_cases_and_the_overlay(self) -> None:
        with bound() as (_, _s, _i, root):
            rc, text = self._main("--binding", str(root / "binding.json"), "--check-only")
        self.assertEqual(rc, 0)
        self.assertIn("35 cases, the MCP overlay", text)  # 1 to 33, the MCP-only 34 and the positive 35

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
