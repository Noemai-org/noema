"""The unscored real-agent demo driver (BEN-39 M4). It does not run an agent, choose one, or act for one. It reads the operator's settings for the
agent the Founders choose (OD-P-227), checks them, probes the MCP facade, and, after the agent's own run, reads what Noema states about each
proposal the operator names, through the facade, signed with the agent's own key and token: every agent-route request is signed, status reads
included (A1515 item 1, DEC-2026-12-19-rulings-a1512-a1517 §4). Its report is never scored and says so: BEN-39 scores the scripted cases only (M3).
The bearer token goes only to the configured facade's scheme, host and port (A1682; FacadeOnly). Nothing here shows that an off-the-shelf MCP agent
can use the facade: a general MCP client does not make the signature header ([OPEN] M4-1).

Every setting is required and has no default (AGENT-16): the facade's URL, the MCP revision (the M1 [OPEN]), the agent's key file, token file and
binding file, the core's agent-ingress settings file (for the signature window, as the scripted caller reads it), and the request timeout. Keys
and tokens are named only by path and never written anywhere: an error names the setting, never a value (AGENT-13). The token's claims are read,
not verified: the core verifies them. Standard library only (AGENT-14). SYNTHETIC tenant only."""
import ipaddress
import json
import re
import time
import urllib.parse
from collections.abc import Callable, Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from benchmark.contracts import SCHEMAS, load_strict

from ..scripted import build, casefile, mcp, p256, redact, wire
from ..scripted.p256 import PrivateKey
from ..scripted.transport import Answer, Transport
from ..scripted.world import BindingError
from ..scripted.world import load_settings as load_ingress_settings

Json = dict[str, Any]
SETTINGS = ("label", "facade_url", "mcp_protocol_version", "key_file", "token_file", "binding_file", "agent_ingress_settings_file", "request_timeout_s")
BINDING = {"tenant_id": "TenantId", "principal_id": "PrincipalId", "agent_id": "AgentId", "delegation_id": "DelegationId", "kid": "AgentKeyId",
           "audience": None}
NOTE = ("UNSCORED. A demo of one agent on a synthetic tenant: what Noema states about the proposals named. It is never scored and is no evidence "
        "for a gate; BEN-39 scores only the scripted cases (M3).")


class DemoError(ValueError):
    """Unusable demo input. The text names a setting or a member, never a value."""


def _pattern(definition: str) -> re.Pattern[str]:
    doc = json.loads((SCHEMAS / "common.v3.json").read_text(encoding="utf-8"))
    return re.compile(doc["$defs"][definition]["pattern"])


PROPOSAL_ID = _pattern("ProposalId")


@dataclass(frozen=True)
class DemoSettings:
    facade_url: str
    mcp_protocol_version: str
    key_file: Path
    token_file: Path
    binding_file: Path
    agent_ingress_settings_file: Path
    request_timeout_s: int


@dataclass(frozen=True)
class DemoBinding:
    tenant_id: str
    principal_id: str
    agent_id: str
    delegation_id: str
    kid: str
    audience: str


@dataclass(frozen=True)
class Agent:
    settings: DemoSettings
    binding: DemoBinding
    key: PrivateKey
    token: str
    window_s: int


def _load(path: Path, what: str) -> Json:
    try:
        doc = load_strict(path)
    except (OSError, ValueError):
        raise DemoError(f"the {what} file cannot be read as one strict JSON object") from None
    if not isinstance(doc, dict):
        raise DemoError(f"the {what} file is one JSON object")
    return doc


def _closed(doc: Json, what: str, keys: Sequence[str]) -> None:
    missing, extra = sorted(set(keys) - set(doc)), sorted(set(doc) - set(keys))
    if missing or extra:
        raise DemoError(f"the {what}: missing {missing}, not allowed {extra} (every member is required; none has a default)")
    if doc["label"] != "SYNTHETIC":
        raise DemoError(f"the {what} is labelled SYNTHETIC (AGENT-25): the demo runs on a synthetic tenant only")


def load_settings(path: Path) -> DemoSettings:
    doc = _load(path, "settings")
    _closed(doc, "settings", SETTINGS)
    url = doc["facade_url"]
    if not isinstance(url, str) or not re.fullmatch(r"https?://[^/\s]+(/\S*)?", url) or facade_origin(url) is None:
        raise DemoError(FACADE_URL_RULE)
    if not isinstance(doc["mcp_protocol_version"], str) or not re.fullmatch(r"[0-9]{4}-[0-9]{2}-[0-9]{2}", doc["mcp_protocol_version"]):
        raise DemoError("mcp_protocol_version is the facade's configured revision, YYYY-MM-DD")
    for k in ("key_file", "token_file", "binding_file", "agent_ingress_settings_file"):
        if not isinstance(doc[k], str) or not doc[k]:
            raise DemoError(f"{k} is a file path")
    t = doc["request_timeout_s"]
    if not isinstance(t, int) or isinstance(t, bool) or t < 1:
        raise DemoError("request_timeout_s is a positive whole number of seconds")
    return DemoSettings(url, doc["mcp_protocol_version"], Path(doc["key_file"]), Path(doc["token_file"]), Path(doc["binding_file"]),
                        Path(doc["agent_ingress_settings_file"]), t)


def origin(url: str) -> tuple[str, str, int] | None:
    """The scheme, host and port a request to `url` goes to, the default port made explicit; None for anything but an http or https URL with a
    host and a valid port, or a URL with user info, a query or a fragment (each could make the host a reader sees differ from the one used)."""
    try:
        u = urllib.parse.urlsplit(url)
        port = u.port
    except ValueError:
        return None
    if u.scheme not in ("http", "https") or not u.hostname or "@" in u.netloc or "?" in url or "#" in url:
        return None
    return u.scheme, u.hostname, port if port is not None else (443 if u.scheme == "https" else 80)


FACADE_URL_RULE = ("facade_url is an https URL, or an http URL to a loopback address, with a host, and no user info, query or fragment (the agent's "
                   "bearer token crosses it)")


def facade_origin(url: str) -> tuple[str, str, int] | None:
    """origin(url) when the agent's bearer token may be sent there: https to any host, or plain http only to a loopback IP address (127.0.0.0/8
    or ::1). A name is never taken as loopback: what it resolves to is not checked here. SR on #1597."""
    o = origin(url)
    if o is None or o[0] == "https":
        return o
    try:
        return o if ipaddress.ip_address(o[1]).is_loopback else None
    except ValueError:
        return None


class FacadeOnly:
    """A1682: the agent's bearer token goes only to the configured facade. A Transport that refuses, before anything is sent, every request whose
    scheme, host and port are not exactly facade_url's."""

    def __init__(self, inner: Transport, facade_url: str) -> None:
        self.inner, self.origin = inner, facade_origin(facade_url)
        if self.origin is None:
            raise DemoError(FACADE_URL_RULE)

    def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        if origin(url) != self.origin:
            raise DemoError("a request to another scheme, host or port than facade_url's was refused; nothing was sent")
        return self.inner.send(method, url, headers, body)


def load_binding(path: Path) -> DemoBinding:
    doc = _load(path, "binding")
    _closed(doc, "binding", ("label", *BINDING))
    for k, definition in BINDING.items():
        v = doc[k]
        if not isinstance(v, str) or not v or (definition is not None and not _pattern(definition).fullmatch(v)):
            raise DemoError(f"binding {k} is a common.v3 {definition}" if definition else f"binding {k} is a non-empty text")
    return DemoBinding(doc["tenant_id"], doc["principal_id"], doc["agent_id"], doc["delegation_id"], doc["kid"], doc["audience"])


def _claims(token: str) -> Json:
    parts = token.split(".")
    if len(parts) != 3 or not all(parts):
        raise DemoError("token_file does not hold one compact JWS")
    try:
        claims = json.loads(wire.unb64url(parts[1]))
    except ValueError:
        raise DemoError("token_file does not hold one compact JWS") from None
    if not isinstance(claims, dict):
        raise DemoError("token_file does not hold one compact JWS")
    return claims


def load_agent(settings_path: Path) -> Agent:
    """Everything the driver needs, checked: the token's claims (read, not verified) must name the binding's tenant, principal, agent, delegation,
    key id and audience, and the agent actor kind; the key must be one P-256 private key."""
    s = load_settings(settings_path)
    b = load_binding(s.binding_file)
    try:
        token = s.token_file.read_text(encoding="utf-8").strip()
    except OSError:
        raise DemoError("token_file cannot be read") from None
    try:
        key = p256.private_from_pkcs8_pem(s.key_file.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        raise DemoError("key_file does not hold one P-256 private key (PKCS#8 PEM)") from None
    try:
        window = load_ingress_settings(s.agent_ingress_settings_file).window_s
    except (OSError, ValueError, BindingError):
        raise DemoError("agent_ingress_settings_file is not a valid agent-ingress-settings.v1") from None
    c = _claims(token)
    cnf = c.get("cnf")
    expected = {"sub": b.principal_id, "tenant_id": b.tenant_id, "agent_id": b.agent_id, "delegation_ref": b.delegation_id, "aud": b.audience,
                "actor_kind": wire.ACTOR_KIND_AGENT}
    wrong = sorted(k for k, v in expected.items() if c.get(k) != v)
    if not isinstance(cnf, dict) or cnf.get("kid") != b.kid:
        wrong.append("cnf.kid")
    if wrong:
        raise DemoError(f"the token's claims do not match the binding: {wrong}")
    return Agent(s, b, key, token, window)


def probe(agent: Agent, transport: Transport) -> str | None:
    """None when the facade answers the configured revision and lists exactly its two tools; otherwise why not."""
    ids = iter(range(1, 1_000_000))
    return mcp.handshake(FacadeOnly(transport, agent.settings.facade_url), agent.settings.facade_url, agent.settings.mcp_protocol_version,
                         lambda: next(ids))


def status_headers(agent: Agent, proposal_id: str, now: int) -> list[tuple[str, str]]:
    """The agent's own credentials for one status read: its token, and its signature over the core's route (method GET, the status path, an
    empty body), created now and expiring after the deployment's window. A status read is signed as every agent-route request is (A1515 item 1)."""
    path = build.STATUS_PATH.format(proposal_id)
    nonce = wire.new_nonce()
    scope = wire.scope_for(aud=agent.binding.audience, tenant_id=agent.binding.tenant_id, method="GET", path=path, body=b"", token=agent.token,
                           kid=agent.binding.kid, created=now, expires=now + agent.window_s, nonce=nonce)
    sig = wire.sign_scope(agent.key, scope)
    return [("Authorization", f"Bearer {agent.token}"), (wire.SIGNATURE_HEADER, wire.signature_header(agent.binding.kid, now, now + agent.window_s, nonce, sig))]


def read_status(agent: Agent, transport: Transport, proposal_ids: Sequence[str], now: Callable[[], int] = lambda: int(time.time())) -> Json:
    """What Noema states about each named proposal, read through the facade; unscored and redacted. A malformed handle is refused before
    anything is sent."""
    bad = [i for i, p in enumerate(proposal_ids) if not PROPOSAL_ID.fullmatch(p)]
    if bad or not proposal_ids:
        raise DemoError(f"each proposal id is a common.v3 ProposalId (positions {bad})")
    rows: list[Json] = []
    only = FacadeOnly(transport, agent.settings.facade_url)
    for n, pid in enumerate(proposal_ids, 1):
        a = mcp.tool_answer(only, agent.settings.facade_url, agent.settings.mcp_protocol_version, n, mcp.STATUS_TOOL,
                            json.dumps({"proposal_id": pid}).encode("utf-8"), status_headers(agent, pid, now()))
        r = casefile.parse_answer(a.status, a.body, a.tool_error, a.facade_refusal)
        answer = "FACADE_REFUSED" if r.facade_refusal else "NO_ANSWER" if r.tool_error is None else "CORE_ERROR" if r.tool_error else "REPLY"
        rows.append({"proposal_id": pid, "answer": answer, "progress": r.progress, "outcome": r.outcome, "reason_classes": list(r.reason_classes),
                     "class": r.reason_class, "facade_refusal": r.facade_refusal, "failure": a.failure})
    doc = {"label": "SYNTHETIC", "kind": "ben39-m4-demo", "scored": False, "note": NOTE, "proposals": rows}
    out = redact.scrub(doc)
    assert isinstance(out, dict)
    return out
