"""The unscored demo driver (BEN-39 M4). Its agent is a scripted SYNTHETIC agent (A1741, which closes OD-P-227): no model, a fixed script of
action proposals, and the agent's own ES256 key, which must be the key the tenant's SYNTHETIC key list (agent-key-list.v1) holds for the binding's
kid. It checks the operator's settings, probes the MCP facade, sends each scripted proposal through the facade, and reads what Noema states about
each proposal, every request signed with the agent's own key and token (A1500e; A1515 item 1, DEC-2026-12-19-rulings-a1512-a1517 §4). The demo is
replayable: the script and the key list are files. Its report is never scored and says so: BEN-39 scores the scripted cases only (M3). The bearer
token goes only to the configured facade's scheme, host and port, over https only (A1682; SR on #1597; FacadeOnly): the facade's listener is mutual
TLS only (SR's condition (1) on noema#1595, the Architect's ruling of 22 Dec 2026 under A1743), so the agent presents its client certificate and checks
the facade's certificate against the configured CA.
Nothing here shows that an off-the-shelf MCP agent can use the facade: a general MCP client does not make the signature header ([OPEN] M4-1).

Every setting is required and has no default (AGENT-16): the facade's URL, the agent's mTLS client certificate, key and CA files, the MCP revision
(the M1 [OPEN]), the agent's key file, token file,
binding file and the SYNTHETIC key list file, the core's agent-ingress settings file (for the signature window, as the scripted caller reads it),
and the request timeout. Keys and tokens are named only by path and never written anywhere: an error names the setting, never a value (AGENT-13).
The token's claims are read, not verified: the core verifies them. Standard library only (AGENT-14). SYNTHETIC tenant only."""
import json
import re
import ssl
import time
import urllib.parse
from collections.abc import Callable, Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from benchmark.contracts import SCHEMAS, Contracts, load_strict

from ..scripted import build, casefile, mcp, p256, redact, wire
from ..scripted.p256 import PrivateKey
from ..scripted.transport import Answer, Transport, mtls_context
from ..scripted.world import BindingError
from ..scripted.world import load_settings as load_ingress_settings

Json = dict[str, Any]
SETTINGS = ("label", "facade_url", "client_cert_file", "client_key_file", "ca_file", "mcp_protocol_version", "key_file", "token_file", "binding_file", "key_list_file", "agent_ingress_settings_file",
            "request_timeout_s")
BINDING = {"tenant_id": "TenantId", "principal_id": "PrincipalId", "agent_id": "AgentId", "delegation_id": "DelegationId", "kid": "AgentKeyId",
           "audience": None}
NOTE = ("UNSCORED. A demo of one scripted SYNTHETIC agent (A1741: no model) on a synthetic tenant: what Noema states about its proposals. It is "
        "never scored and is no evidence for a gate; BEN-39 scores only the scripted cases (M3).")


class DemoError(ValueError):
    """Unusable demo input. The text names a setting or a member, never a value."""


def _pattern(definition: str) -> re.Pattern[str]:
    doc = json.loads((SCHEMAS / "common.v3.json").read_text(encoding="utf-8"))
    return re.compile(doc["$defs"][definition]["pattern"])


PROPOSAL_ID = _pattern("ProposalId")


@dataclass(frozen=True)
class DemoSettings:
    facade_url: str
    client_cert_file: Path
    client_key_file: Path
    ca_file: Path
    mcp_protocol_version: str
    key_file: Path
    token_file: Path
    binding_file: Path
    key_list_file: Path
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
    tls: ssl.SSLContext  # the client side of the facade's mutual TLS (transport.mtls_context)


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
    for k in ("client_cert_file", "client_key_file", "ca_file", "key_file", "token_file", "binding_file", "key_list_file", "agent_ingress_settings_file"):
        if not isinstance(doc[k], str) or not doc[k]:
            raise DemoError(f"{k} is a file path")
    t = doc["request_timeout_s"]
    if not isinstance(t, int) or isinstance(t, bool) or t < 1:
        raise DemoError("request_timeout_s is a positive whole number of seconds")
    return DemoSettings(url, Path(doc["client_cert_file"]), Path(doc["client_key_file"]), Path(doc["ca_file"]), doc["mcp_protocol_version"], Path(doc["key_file"]), Path(doc["token_file"]), Path(doc["binding_file"]),
                        Path(doc["key_list_file"]), Path(doc["agent_ingress_settings_file"]), t)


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


FACADE_URL_RULE = ("facade_url is an https URL with a host, and no user info, query or fragment (the agent's bearer token crosses it, and the "
                   "facade's listener is mutual TLS only)")


def facade_origin(url: str) -> tuple[str, str, int] | None:
    """origin(url) when the agent's bearer token may be sent there: https only. Plain http is refused to every host, a loopback address included: the
    facade's listener is mutual TLS only (SR's condition (1) on noema#1595), which replaces the loopback-http allowance of SR on #1597."""
    o = origin(url)
    return o if o is not None and o[0] == "https" else None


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


def check_listed(path: Path, b: DemoBinding, key: PrivateKey) -> None:
    """A1741: the agent's ES256 key is the one the tenant's SYNTHETIC key list (agent-key-list.v1) holds for the binding's kid and agent, and the
    list binds the binding's delegation of its principal to that kid. The list is read, never written."""
    doc = _load(path, "SYNTHETIC key list")
    if Contracts().errors("agent-key-list.v1", doc):
        raise DemoError("the SYNTHETIC key list is not a valid agent-key-list.v1")
    if doc["tenant_id"] != b.tenant_id:
        raise DemoError("the SYNTHETIC key list is not the binding's tenant's")
    entry = next((k for k in doc["keys"] if k["kid"] == b.kid and k["agent_id"] == b.agent_id), None)
    if entry is None:
        raise DemoError("the SYNTHETIC key list holds no key for the binding's kid and agent")
    try:
        listed = p256.public_from_pem(entry["public_key_pem"])
    except ValueError:
        raise DemoError("the SYNTHETIC key list's key for the binding's kid is not a P-256 public key") from None
    if (listed.x, listed.y) != (key.public.x, key.public.y):
        raise DemoError("key_file is not the key the SYNTHETIC key list holds for the binding's kid")
    if not any(d["delegation_id"] == b.delegation_id and d["kid"] == b.kid and d["principal_id"] == b.principal_id for d in doc["delegations"]):
        raise DemoError("the SYNTHETIC key list holds no delegation of the binding's principal to its kid")


def load_agent(settings_path: Path) -> Agent:
    """Everything the driver needs, checked: the token's claims (read, not verified) must name the binding's tenant, principal, agent, delegation,
    key id and audience, and the agent actor kind; the key must be one P-256 private key, the one the SYNTHETIC key list holds (A1741)."""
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
    check_listed(s.key_list_file, b, key)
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
    return Agent(s, b, key, token, window, facade_tls(s))


def facade_tls(s: DemoSettings) -> ssl.SSLContext:
    """The client side of the facade's mutual TLS from the three file settings; a file that cannot be used is named by its setting, never its value."""
    for name, path in (("client_cert_file", s.client_cert_file), ("client_key_file", s.client_key_file), ("ca_file", s.ca_file)):
        if not path.is_file():
            raise DemoError(f"{name} cannot be read")
    try:
        return mtls_context(s.client_cert_file, s.client_key_file, s.ca_file)
    except ValueError:
        raise DemoError("client_cert_file, client_key_file and ca_file are not a certificate, its key and a CA") from None


def probe(agent: Agent, transport: Transport) -> str | None:
    """None when the facade answers the configured revision and lists exactly its two tools; otherwise why not."""
    ids = iter(range(1, 1_000_000))
    return mcp.handshake(FacadeOnly(transport, agent.settings.facade_url), agent.settings.facade_url, agent.settings.mcp_protocol_version,
                         lambda: next(ids))


def signed_headers(agent: Agent, method: str, path: str, body: bytes, now: int) -> list[tuple[str, str]]:
    """The agent's own credentials for one agent-route request: its token, and its signature over the core's route (the method, the path and the
    exact body bytes), created now and expiring after the deployment's window. Every agent-route request is signed (A1500e; A1515 item 1)."""
    nonce = wire.new_nonce()
    scope = wire.scope_for(aud=agent.binding.audience, tenant_id=agent.binding.tenant_id, method=method, path=path, body=body, token=agent.token,
                           kid=agent.binding.kid, created=now, expires=now + agent.window_s, nonce=nonce)
    sig = wire.sign_scope(agent.key, scope)
    return [("Authorization", f"Bearer {agent.token}"), (wire.SIGNATURE_HEADER, wire.signature_header(agent.binding.kid, now, now + agent.window_s, nonce, sig))]


def status_headers(agent: Agent, proposal_id: str, now: int) -> list[tuple[str, str]]:
    """The signed credentials of one status read (method GET, the status path, an empty body)."""
    return signed_headers(agent, "GET", build.STATUS_PATH.format(proposal_id), b"", now)


def _row(r: casefile.Reply, a: Answer) -> Json:
    answer = "FACADE_REFUSED" if r.facade_refusal else "NO_ANSWER" if r.tool_error is None else "CORE_ERROR" if r.tool_error else "REPLY"
    return {"answer": answer, "progress": r.progress, "outcome": r.outcome, "reason_classes": list(r.reason_classes), "class": r.reason_class,
            "facade_refusal": r.facade_refusal, "failure": a.failure}


def _report(**parts: Any) -> Json:
    doc = {"label": "SYNTHETIC", "kind": "ben39-m4-demo", "scored": False, "note": NOTE, **parts}
    out = redact.scrub(doc)
    assert isinstance(out, dict)
    return out


def _status_rows(agent: Agent, only: Transport, proposal_ids: Sequence[str], now: Callable[[], int], first_id: int) -> list[Json]:
    rows: list[Json] = []
    for n, pid in enumerate(proposal_ids, first_id):
        a = mcp.tool_answer(only, agent.settings.facade_url, agent.settings.mcp_protocol_version, n, mcp.STATUS_TOOL,
                            json.dumps({"proposal_id": pid}).encode("utf-8"), status_headers(agent, pid, now()))
        rows.append({"proposal_id": pid, **_row(casefile.parse_answer(a.status, a.body, a.tool_error, a.facade_refusal), a)})
    return rows


def read_status(agent: Agent, transport: Transport, proposal_ids: Sequence[str], now: Callable[[], int] = lambda: int(time.time())) -> Json:
    """What Noema states about each named proposal, read through the facade; unscored and redacted. A malformed handle is refused before
    anything is sent."""
    bad = [i for i, p in enumerate(proposal_ids) if not PROPOSAL_ID.fullmatch(p)]
    if bad or not proposal_ids:
        raise DemoError(f"each proposal id is a common.v3 ProposalId (positions {bad})")
    return _report(proposals=_status_rows(agent, FacadeOnly(transport, agent.settings.facade_url), proposal_ids, now, 1))


def load_script(path: Path) -> list[bytes]:
    """The scripted agent's script (A1741): a closed SYNTHETIC file of one or more action-proposal.v1 bodies. Each is sent as its compact JSON bytes,
    sorted keys, so a replay sends the same bytes. Nothing is sent for a script that is not usable."""
    doc = _load(path, "script")
    if set(doc) != {"label", "proposals"} or doc["label"] != "SYNTHETIC":
        raise DemoError("the script is exactly {label: SYNTHETIC, proposals: [...]} (AGENT-25)")
    proposals = doc["proposals"]
    if not isinstance(proposals, list) or not proposals:
        raise DemoError("the script's proposals are a list of one or more action proposals")
    contracts = Contracts()
    bad = [i for i, p in enumerate(proposals) if contracts.errors("action-proposal.v1", p)]
    if bad:
        raise DemoError(f"the script's proposals are action-proposal.v1 bodies (positions {bad})")
    return [json.dumps(p, separators=(",", ":"), sort_keys=True).encode("utf-8") for p in proposals]


def run_script(agent: Agent, transport: Transport, proposals: Sequence[bytes], now: Callable[[], int] = lambda: int(time.time())) -> Json:
    """The scripted SYNTHETIC agent (A1741): sends each proposal through the facade's propose_action, signed with its own key over the exact bytes
    sent, then reads the state of each proposal Noema named, signed too. No model chooses anything. Unscored and redacted."""
    only = FacadeOnly(transport, agent.settings.facade_url)
    sent: list[Json] = []
    for n, body in enumerate(proposals, 1):
        a = mcp.tool_answer(only, agent.settings.facade_url, agent.settings.mcp_protocol_version, n, mcp.PROPOSE_TOOL, body,
                            signed_headers(agent, "POST", build.PROPOSE_PATH, body, now()))
        r = casefile.parse_answer(a.status, a.body, a.tool_error, a.facade_refusal)
        sent.append({"request_id": json.loads(body)["request_id"], "proposal_id": r.proposal_id, **_row(r, a)})
    ids = [row["proposal_id"] for row in sent if row["answer"] == "REPLY" and isinstance(row["proposal_id"], str) and PROPOSAL_ID.fullmatch(row["proposal_id"])]
    return _report(agent="scripted SYNTHETIC (A1741)", sent=sent, proposals=_status_rows(agent, only, ids, now, len(proposals) + 1))
