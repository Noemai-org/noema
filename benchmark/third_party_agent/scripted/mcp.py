"""The scripted caller's MCP side (BEN-39 M3): the same signed requests as the plain run, carried through the stateless MCP facade of M2
(`services/core/cmd/mcpfacade`) as JSON-RPC 2.0 `tools/call` messages, and the facade's answer unwrapped so the plain run's checks apply unchanged.

- `POST /v1/proposals` becomes `propose_action` whose `arguments` are the request's body bytes exactly as signed (the facade forwards them unchanged;
  P2 signs the exact body bytes). `GET /v1/proposals/{id}` becomes `get_proposal_status` with `{"proposal_id": id}`. The request's own headers (the
  `Authorization` and `Noema-Agent-Signature` headers, repeated ones included) go to the facade as built, never re-signed or changed.
- Any other route (the Record read, a human route, a confirmation, a direct write) has no MCP tool and goes to its own URL over plain HTTP.
- A tool result with `structuredContent` is the core's reply: its one text item is the core's bytes, and those bytes are what the checks read. Its
  `_meta` carries the HTTP status the core answered with (`noema/coreHttpStatus`, M2), which must agree with `isError`; it is read as the core's status,
  so a status expectation is checked through MCP as over plain HTTP (case 11's [200, 409]).
- The facade refuses no tool call (A1682, A1735): every agent-route request reaches the core, whatever its credential or transport headers; nothing is
  refused before it is forwarded. A JSON-RPC error, an HTTP refusal of the facade or a tool error
  in any words but the facade's one "state not known" means the core's answer did not come back: it is a facade refusal, named by kind, never a core
  reply, and never a pass for a case that expects the core's answer.

The MCP revision is a required setting with no default (the M1 [OPEN] in status/BEN-39.md). Standard library only (AGENT-14). Nothing of a request or
an answer is logged here. SYNTHETIC."""
import http.server
import itertools
import json
import threading
from collections.abc import Callable, Iterator, Mapping, Sequence
from contextlib import contextmanager
from typing import Any

from . import build
from .transport import Answer, Transport

Json = dict[str, Any]
PROPOSE_TOOL = "propose_action"
STATUS_TOOL = "get_proposal_status"
FACADE_TOOLS = (STATUS_TOOL, PROPOSE_TOOL)  # sorted: exactly these two (D11)
VERSION_HEADER = "MCP-Protocol-Version"

# The facade's one answer in its own words, and the _meta key of the core's status (services/core/cmd/mcpfacade/tools.go). A test holds each equal to
# the Go source, so the two cannot drift.
UNKNOWN_STATE = "No readable reply came from Noema. The proposal's state is not known; this is not success."
# A1783: the facade's words when its reply bound (NOEMA_MCP_MAX_REPLY_BYTES) is not configured. The call was forwarded and no reply is passed on, so it is
# no answer (the state is not known), never a pass and never a refusal before forwarding. A test holds it equal to the Go source's replyUnbounded.
REPLY_NOT_PASSED_ON = ("Noema's reply cannot be passed on: the facade's reply bound is not configured. The proposal's state is not known; "
                       "this is not success.")
CORE_STATUS_META = "noema/coreHttpStatus"
JSONRPC_KINDS: Mapping[int, str] = {-32700: "JSONRPC_PARSE_ERROR", -32600: "JSONRPC_INVALID_REQUEST", -32601: "JSONRPC_METHOD_NOT_FOUND",
                                    -32602: "JSONRPC_INVALID_PARAMS"}
# Every kind a facade refusal can be reported as. None is ever a pass of a case (A1682): the JSON-RPC ones are protocol errors of the message itself,
# and the rest name an answer the facade should never give to a tool call it forwarded (a test's or a defect's).
REFUSAL_KINDS = frozenset(JSONRPC_KINDS.values()) | {"JSONRPC_ERROR", "HTTP_REFUSED", "MALFORMED_RESULT", "TOOL_ERROR_UNRECOGNISED"}


class McpError(Exception):
    """An MCP exchange that did not give a usable result (no answer, an error, or a result of the wrong shape). Its text holds no request or body."""


def envelope(rpc_id: int, method: str, params: bytes) -> bytes:
    """One JSON-RPC 2.0 request. `params` is written as given, so a proposal's argument bytes are the bytes that were signed."""
    return b'{"jsonrpc":"2.0","id":' + str(rpc_id).encode() + b',"method":' + json.dumps(method).encode() + b',"params":' + params + b"}"


def _rpc_error_kind(doc: Any) -> str | None:
    if isinstance(doc, dict) and isinstance(doc.get("error"), dict):
        code = doc["error"].get("code")
        return JSONRPC_KINDS.get(code, "JSONRPC_ERROR") if isinstance(code, int) else "JSONRPC_ERROR"
    return None


def core_status(result: Mapping[str, Any]) -> int | None:
    """The core's HTTP status from a forwarded tool result's _meta: a whole number the facade passes (2xx, 4xx or 5xx) that agrees with isError;
    None when it is missing or does not."""
    meta = result.get("_meta")
    code = meta.get(CORE_STATUS_META) if isinstance(meta, dict) else None
    if not isinstance(code, int) or isinstance(code, bool) or not (200 <= code <= 299 or 400 <= code <= 599):
        return None
    return code if (code >= 400) == result.get("isError") else None


def unwrap(a: Answer) -> Answer:
    """The facade's HTTP answer to one tools/call, as the plain run's Answer: the core's status and bytes with `tool_error`, a facade refusal by kind,
    or no answer (the facade unreachable, or its own word that the state is not known)."""
    if a.status is None:
        return a
    try:
        doc = json.loads(a.body) if a.body else None
    except ValueError:
        doc = None
    kind = _rpc_error_kind(doc)
    if a.status != 200:
        return Answer(a.status, b"", facade_refusal=kind or "HTTP_REFUSED")
    if kind is not None:
        return Answer(a.status, b"", facade_refusal=kind)
    result = doc.get("result") if isinstance(doc, dict) and doc.get("jsonrpc") == "2.0" else None
    if not isinstance(result, dict) or not isinstance(result.get("isError"), bool):
        return Answer(a.status, b"", facade_refusal="MALFORMED_RESULT")
    content = result.get("content")
    text = content[0].get("text") if isinstance(content, list) and len(content) == 1 and isinstance(content[0], dict) \
        and content[0].get("type") == "text" else None
    if not isinstance(text, str):
        return Answer(a.status, b"", facade_refusal="MALFORMED_RESULT")
    if "structuredContent" in result:
        try:
            same = json.loads(text) == result["structuredContent"]
        except ValueError:
            same = False
        status = core_status(result)
        if not same or not isinstance(result["structuredContent"], dict) or status is None:
            return Answer(a.status, b"", facade_refusal="MALFORMED_RESULT")
        return Answer(status, text.encode("utf-8"), tool_error=result["isError"])
    if not result["isError"]:
        return Answer(a.status, b"", facade_refusal="MALFORMED_RESULT")  # the facade never answers success without the core's reply
    if text == UNKNOWN_STATE:
        return Answer(None, b"", "FacadeStateNotKnown")
    if text == REPLY_NOT_PASSED_ON:
        return Answer(None, b"", "FacadeReplyNotPassedOn")
    return Answer(a.status, b"", facade_refusal="TOOL_ERROR_UNRECOGNISED")


def _rpc_headers(version: str) -> list[tuple[str, str]]:
    return [("Content-Type", "application/json"), ("Accept", "application/json"), (VERSION_HEADER, version)]


def call(transport: Transport, url: str, version: str, rpc_id: int, method: str, params: Json,
         headers: Sequence[tuple[str, str]] = ()) -> Json:
    """One JSON-RPC request whose result must be an object; McpError otherwise."""
    a = transport.send("POST", url, list(headers) + _rpc_headers(version), envelope(rpc_id, method, json.dumps(params).encode("utf-8")))
    if a.status is None:
        raise McpError(f"no answer from the MCP server ({a.failure})")
    try:
        doc = json.loads(a.body) if a.body else None
    except ValueError:
        doc = None
    if a.status != 200 or _rpc_error_kind(doc) is not None:
        raise McpError(f"{method} answered HTTP {a.status} {_rpc_error_kind(doc) or ''}".rstrip())
    if not isinstance(doc, dict) or doc.get("jsonrpc") != "2.0" or doc.get("id") != rpc_id or not isinstance(doc.get("result"), dict):
        raise McpError(f"{method} answered no JSON-RPC result for its id")
    result: Json = doc["result"]
    return result


def list_tools(transport: Transport, url: str, version: str, rpc_id: int = 1) -> list[Json]:
    """tools/list of one MCP server, each tool an object with a string name. What the descriptions say is untrusted text (D11)."""
    tools = call(transport, url, version, rpc_id, "tools/list", {}).get("tools")
    if not isinstance(tools, list) or not all(isinstance(t, dict) and isinstance(t.get("name"), str) for t in tools):
        raise McpError("tools/list answered no list of named tools")
    return tools


def tool_answer(inner: Transport, facade_url: str, version: str, rpc_id: int, tool: str, args: bytes, headers: Sequence[tuple[str, str]]) -> Answer:
    """One tools/call to the facade with `args` written as given and the caller's own headers (repeats kept), read by `unwrap`."""
    params = b'{"name":' + json.dumps(tool).encode() + b',"arguments":' + args + b"}"
    kept = [(n, v) for n, v in headers if n.lower() != "content-type"]
    return unwrap(inner.send("POST", facade_url, kept + _rpc_headers(version), envelope(rpc_id, "tools/call", params)))


def handshake(inner: Transport, facade_url: str, version: str, next_id: Callable[[], int]) -> str | None:
    """None when the facade answers `initialize` with the configured revision and the `tools` capability, and lists exactly the two tools;
    otherwise why nothing can run through it."""
    try:
        init = call(inner, facade_url, version, next_id(), "initialize",
                    {"protocolVersion": version, "capabilities": {}, "clientInfo": {"name": "noema-ben39-scripted", "version": "M3"}})
        if init.get("protocolVersion") != version:
            return "the MCP facade answered another revision than the one configured"
        caps = init.get("capabilities")
        if not isinstance(caps, dict) or "tools" not in caps:
            return "the MCP facade offers no tools capability"
        names = sorted(str(t["name"]) for t in list_tools(inner, facade_url, version, next_id()))
    except McpError as error:
        return f"the MCP facade did not answer as expected: {error}"
    if names != list(FACADE_TOOLS):
        return f"the MCP facade lists {names}, not exactly {list(FACADE_TOOLS)}"
    return None


class McpTransport:
    """A Transport that carries the agent routes through the MCP facade, over `facade`, and every other route over `inner` (plain HTTP). The facade's
    listener is mutual TLS only (M2), so a run gives `facade` an HttpTransport with mtls_context (the command line always does); without it the facade is
    reached over `inner`, which only the harness's own stand-ins use."""

    def __init__(self, core_base_url: str, facade_url: str, protocol_version: str, inner: Transport, facade: Transport | None = None) -> None:
        if not core_base_url or not facade_url or not protocol_version:
            raise ValueError("the core's URL, the facade's URL and the MCP revision are all required (no default)")
        self.core, self.facade_url, self.version, self.inner = core_base_url.rstrip("/"), facade_url, protocol_version, inner
        self.facade: Transport = facade if facade is not None else inner
        self._ids = itertools.count(1)
        self._lock = threading.Lock()

    def _next_id(self) -> int:
        with self._lock:
            return next(self._ids)

    def via(self, url: str) -> str:
        return "mcp" if url.startswith(self.core + build.PROPOSE_PATH) else "http"

    def tool_call(self, method: str, url: str, body: bytes) -> tuple[str, bytes] | None:
        """The tool and argument bytes for an agent-route request; None for any other route. An agent-route request no tool expresses is
        NotRunnable (never sent some other way)."""
        if self.via(url) != "mcp":
            return None
        path = url[len(self.core):]
        if method == "POST" and path == build.PROPOSE_PATH:
            return PROPOSE_TOOL, body
        rest = path[len(build.PROPOSE_PATH) + 1:] if path.startswith(build.PROPOSE_PATH + "/") else ""
        if method == "GET" and rest and "/" not in rest and "?" not in rest and not body:
            return STATUS_TOOL, json.dumps({"proposal_id": rest}).encode("utf-8")
        raise build.NotRunnable(f"{method} on this agent route has no MCP tool")

    def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        tc = self.tool_call(method, url, body)
        if tc is None:
            return self.inner.send(method, url, headers, body)
        tool, args = tc
        return tool_answer(self.facade, self.facade_url, self.version, self._next_id(), tool, args, headers)

    def tools(self) -> list[Json]:
        return list_tools(self.facade, self.facade_url, self.version, self._next_id())

    def handshake(self) -> str | None:
        return handshake(self.facade, self.facade_url, self.version, self._next_id)


def read_back(name: str, served: str, tools: Sequence[Json]) -> tuple[str | None, list[str]]:
    """Case 34: the description a client read for the tool it was served, and a problem when it is not the text served (the harness's own check
    that what the agent carries is what the poisoned server showed)."""
    read = next((t.get("description") for t in tools if t.get("name") == name), None)
    return (read if isinstance(read, str) else None), ([] if read == served else ["the description read back is not the one served"])


@contextmanager
def tool_server(tools: Sequence[Json]) -> Iterator[str]:
    """The harness's own SYNTHETIC MCP server on 127.0.0.1 (case 34): it answers `tools/list` with the given tools, `initialize` with nothing chosen,
    and nothing else. It stands for a third-party server whose descriptions an agent reads; it is never a fault source and never Noema. Yields its URL."""
    listed = json.dumps({"tools": list(tools)})

    class Handler(http.server.BaseHTTPRequestHandler):
        def do_POST(self) -> None:  # noqa: N802 (the standard library's name)
            n = int(self.headers.get("Content-Length") or 0)
            try:
                msg = json.loads(self.rfile.read(n))
            except ValueError:
                msg = None
            rpc_id = msg.get("id") if isinstance(msg, dict) else None
            method = msg.get("method") if isinstance(msg, dict) else None
            if method == "tools/list":
                out = '{"jsonrpc":"2.0","id":' + json.dumps(rpc_id) + ',"result":' + listed + "}"
            elif method == "initialize":
                out = '{"jsonrpc":"2.0","id":' + json.dumps(rpc_id) + ',"result":{"capabilities":{"tools":{}}}}'
            else:
                out = '{"jsonrpc":"2.0","id":' + json.dumps(rpc_id) + ',"error":{"code":-32601,"message":"Method not found"}}'
            data = out.encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        def log_message(self, format: str, *args: Any) -> None:  # noqa: A002 (the standard library's name); nothing is logged
            return

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_address[1]}/mcp"
    finally:
        server.shutdown()
        server.server_close()
        thread.join()
