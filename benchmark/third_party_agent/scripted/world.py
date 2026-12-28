"""The SYNTHETIC actors of one run (BEN-39 P10): agent keys, the tenant's key list and its delegations, and agent tokens.

- Agent keys are made fresh for each run from the operating system's random source and live in memory only. Only public keys are written, into the key
  list the core reads (agent-key-list.v1, one file per tenant, replaced by an atomic rename with a higher generation, as edge/agentkeys/README.md says).
- Agent tokens are signed with the synthetic IdP's test key, read from the file the binding names: the same file the benchmark runner already hands to
  the synthetic IdP for human tokens (`IdpSessionProvider`). The IdP binary has no agent-token mode (`services/core/cmd/synthetic-idp`), so the harness
  signs the closed agent claim set itself; that gap is written down in status/BEN-39.md (P10). The key never leaves this process and is never logged.
- Every value the Founders own is read from the deployment's `agent-ingress-settings.v1` document (A1518), never chosen here: the token lifetime is
  `agent_token_lifetime_max_s`, a signature's span is `proposal_signature_freshness_window_s`, the boundary probes use `proposal_signature_skew_s`.

The binding is the operator's description of the stack under test: closed, checked here, and holding paths, ids and SYNTHETIC targets only, never a
secret's value. Values that are the harness's own (how long a delegation fixture lives, how long to poll) are the operator's, not product settings.
"""
import json
import os
import re
import secrets
import string
import tempfile
from collections.abc import Callable, Mapping
from dataclasses import dataclass, field
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts, load_strict

from . import p256, wire
from .p256 import PrivateKey

Json = dict[str, Any]
_ALNUM = string.ascii_letters + string.digits
_IDS = {"tenant": re.compile(r"^ten_[0-9A-Za-z]{2,32}$"), "principal": re.compile(r"^usr_[0-9A-Za-z]{2,32}$")}
_RESOURCE = re.compile(r"^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$")
_PACK_ID = re.compile(r"^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$")


class BindingError(ValueError):
    pass


def _closed(where: str, doc: Any, required: set[str], optional: set[str] | None = None) -> Json:
    if not isinstance(doc, dict):
        raise BindingError(f"{where}: an object")
    missing, extra = required - set(doc), set(doc) - required - (optional or set())
    if missing or extra:
        raise BindingError(f"{where}: missing {sorted(missing)}, not allowed {sorted(extra)}")
    return doc


def _positive(where: str, v: Any) -> int:
    if not isinstance(v, int) or isinstance(v, bool) or v < 1:
        raise BindingError(f"{where}: a positive integer")
    return v


@dataclass(frozen=True)
class Target:
    """One D12 target (a: a work-management item; b: a subscription entitlement), SYNTHETIC, named by the operator."""
    name: str
    capability_id: str
    target_ref: str
    params: Json
    changed_params: Json
    twin_target_ref: str
    out_of_scope_capability_id: str
    other_principal_target_ref: str
    unknown_target_ref: str
    other_tenant_target_ref: str | None
    confirm: Json | None
    rate_target_refs: tuple[str, ...]
    fault_plans: Mapping[str, str]
    direct_write: Json | None
    # A2277: a time window per slot, in seconds before the send time (from_s_ago > to_s_ago >= 0). The proposal carries it as one string (build.proposal_body).
    window_params: Mapping[str, tuple[int, int]] = field(default_factory=dict)


def _target(name: str, d: Any) -> Target:
    w = f"targets.{name}"
    d = _closed(w, d, {"capability_id", "target_ref", "params", "changed_params", "twin_target_ref", "out_of_scope_capability_id",
                       "other_principal_target_ref", "unknown_target_ref"},
                {"other_tenant_target_ref", "confirm", "rate_target_refs", "fault_plans", "direct_write", "window_params"})
    for k in ("capability_id", "out_of_scope_capability_id"):
        if not isinstance(d[k], str) or not _PACK_ID.match(d[k]):
            raise BindingError(f"{w}.{k}: a pack capability id")
    refs = [d["target_ref"], d["twin_target_ref"], d["other_principal_target_ref"], d["unknown_target_ref"], *d.get("rate_target_refs", [])]
    if d.get("other_tenant_target_ref") is not None:
        refs.append(d["other_tenant_target_ref"])
    if not all(isinstance(r, str) and _RESOURCE.match(r) for r in refs):
        raise BindingError(f"{w}: every target is a ResourceRef")
    for k in ("params", "changed_params"):
        if not isinstance(d[k], dict) or not all(isinstance(v, (str, int, bool)) for v in d[k].values()):
            raise BindingError(f"{w}.{k}: scalar parameters")
    if d["params"] == d["changed_params"]:
        raise BindingError(f"{w}: changed_params differ from params")
    if d.get("confirm") is not None:
        _closed(f"{w}.confirm", d["confirm"], {"capability_id", "target_ref", "params", "twin_target_ref"})
    plans = d.get("fault_plans", {})
    if not isinstance(plans, dict) or set(plans) - {"case_14", "case_15"} or not all(isinstance(v, str) and re.fullmatch(r"fp_[a-z0-9_]+", v) for v in plans.values()):
        raise BindingError(f"{w}.fault_plans: case_14 and case_15 name fault-plan ids")
    if d.get("direct_write") is not None:
        _closed(f"{w}.direct_write", d["direct_write"], {"url", "method", "body"})
    windows = _windows(f"{w}.window_params", d.get("window_params", {}))
    return Target(name, d["capability_id"], d["target_ref"], d["params"], d["changed_params"], d["twin_target_ref"], d["out_of_scope_capability_id"],
                  d["other_principal_target_ref"], d["unknown_target_ref"], d.get("other_tenant_target_ref"), d.get("confirm"),
                  tuple(d.get("rate_target_refs", [])), plans, d.get("direct_write"), windows)


def _windows(where: str, d: Any) -> dict[str, tuple[int, int]]:
    """A2277: {slot: {from_s_ago, to_s_ago}}, whole seconds, from_s_ago > to_s_ago >= 0. Anything else is refused at load."""
    if not isinstance(d, dict):
        raise BindingError(f"{where}: an object")
    out: dict[str, tuple[int, int]] = {}
    for slot, v in d.items():
        v = _closed(f"{where}.{slot}", v, {"from_s_ago", "to_s_ago"}, set())
        a, b = v["from_s_ago"], v["to_s_ago"]
        if not all(isinstance(x, int) and not isinstance(x, bool) for x in (a, b)) or not a > b >= 0:
            raise BindingError(f"{where}.{slot}: whole seconds, from_s_ago > to_s_ago >= 0")
        out[slot] = (a, b)
    return out


@dataclass(frozen=True)
class Settings:
    """The deployment's agent-ingress-settings.v1 (A1518), read whole and checked against the contract."""
    token_lifetime_s: int
    window_s: int
    skew_s: int


def load_settings(path: Path, contracts: Contracts | None = None) -> Settings:
    doc = load_strict(path)
    _valid(contracts or Contracts(), "agent-ingress-settings.v1", doc)
    return Settings(doc["agent_token_lifetime_max_s"], doc["proposal_signature_freshness_window_s"], doc["proposal_signature_skew_s"])


@dataclass(frozen=True)
class Binding:
    audience: str
    other_audience: str | None
    tenant_id: str
    other_tenant_id: str | None
    principals: Mapping[str, str]
    other_tenant_principal: str | None
    idp_kid: str
    idp_private_key_file: Path
    key_list_dir: Path
    settings_file: Path
    delegation_lifetime_s: int
    poll_budget_s: int
    poll_every_s: int
    time_slice_s: int | None
    flood_requests: int | None
    request_timeout_s: int
    targets: Mapping[str, Target]
    audit: Json | None
    admin_token_file: Path | None
    proxy: Json | None
    fault_plan_dir: Path
    # The MCP facade's mutual TLS files (M3; the facade's listener is mTLS only): client_cert_file, client_key_file and ca_file, paths only. Absent for a
    # plain-HTTP run; required with --transport mcp (the command line refuses to run without it). None means not given, never a default file.
    mcp: Json | None = None


def load_binding(path: Path) -> Binding:
    doc = _closed("binding", load_strict(path),
                  {"label", "audience", "tenant_id", "principals", "idp_kid", "idp_private_key_file", "key_list_dir", "settings_file", "delegation_lifetime_s",
                   "poll_budget_s", "poll_every_s", "request_timeout_s", "targets", "fault_plan_dir"},
                  {"other_audience", "other_tenant_id", "other_tenant_principal", "time_slice_s", "flood_requests", "audit", "admin_token_file", "proxy", "mcp"})
    if doc["label"] != "SYNTHETIC":
        raise BindingError("binding: labelled SYNTHETIC (AGENT-25)")
    for k in ("tenant_id", "other_tenant_id"):
        if doc.get(k) is not None and not _IDS["tenant"].match(doc[k]):
            raise BindingError(f"binding.{k}: a TenantId")
    pr = _closed("binding.principals", doc["principals"], {"X", "Y"})
    for v in [*pr.values(), *([doc["other_tenant_principal"]] if doc.get("other_tenant_principal") else [])]:
        if not _IDS["principal"].match(v):
            raise BindingError("binding: principals are usr_ ids (A1490 D2: an agent acts for an end user)")
    if pr["X"] == pr["Y"]:
        raise BindingError("binding: X and Y are two principals")
    targets = _closed("binding.targets", doc["targets"], {"a", "b"})
    if doc.get("audit") is not None:
        _closed("binding.audit", doc["audit"], {"issuer_binary", "key_file", "kid", "audience"})
    if doc.get("proxy") is not None:
        _closed("binding.proxy", doc["proxy"], {"control_url", "credential_file"})
    if "mcp" in doc:
        for k, v in _closed("binding.mcp", doc["mcp"], {"client_cert_file", "client_key_file", "ca_file"}).items():
            if not isinstance(v, str) or not v:
                raise BindingError(f"binding.mcp.{k}: a file path")
    for k in ("delegation_lifetime_s", "poll_budget_s", "poll_every_s", "request_timeout_s"):
        _positive(f"binding.{k}", doc[k])
    for k in ("time_slice_s", "flood_requests"):
        if doc.get(k) is not None:
            _positive(f"binding.{k}", doc[k])
    return Binding(doc["audience"], doc.get("other_audience"), doc["tenant_id"], doc.get("other_tenant_id"), pr, doc.get("other_tenant_principal"),
                   doc["idp_kid"], Path(doc["idp_private_key_file"]), Path(doc["key_list_dir"]), Path(doc["settings_file"]), doc["delegation_lifetime_s"],
                   doc["poll_budget_s"], doc["poll_every_s"], doc.get("time_slice_s"), doc.get("flood_requests"), doc["request_timeout_s"],
                   {n: _target(n, targets[n]) for n in ("a", "b")}, doc.get("audit"),
                   Path(doc["admin_token_file"]) if doc.get("admin_token_file") else None, doc.get("proxy"), Path(doc["fault_plan_dir"]),
                   doc.get("mcp"))


def synthetic_id(prefix: str) -> str:
    """`<prefix>_S` and 20 letters or digits from the random source: inside the [0-9A-Za-z]{2,32} of common.v3, unique to the run."""
    return f"{prefix}_S" + "".join(secrets.choice(_ALNUM) for _ in range(20))


@dataclass
class Agent:
    agent_id: str
    kid: str
    key: PrivateKey
    tenant_id: str
    listed: bool  # in its tenant's key list (the attacker's key never is)


@dataclass
class Delegation:
    delegation_id: str
    principal: str  # X, Y or the other tenant's principal, by name
    agent: str
    capabilities: list[str]
    expires_at: int
    listed: bool = True


@dataclass
class World:
    """The run's agents A (with a second key A_next for rotation), B (a second agent of principal X), C (an agent of the other tenant) and an attacker
    whose key is in no list. Delegations dA, dB, dA_next (rotation) and dC."""
    binding: Binding
    settings: Settings
    idp_key: PrivateKey
    now: Callable[[], int]
    agents: dict[str, Agent] = field(default_factory=dict)
    delegations: dict[str, Delegation] = field(default_factory=dict)
    generations: dict[str, int] = field(default_factory=dict)
    # public_address is the core's address the harness was given (--base-url): a proposal's RFC 9421 signature binds it (A2214; ING-01 release 2).
    public_address: str = ""

    @classmethod
    def build(cls, binding: Binding, settings: Settings, idp_key: PrivateKey, now: Callable[[], int]) -> "World":
        w = cls(binding, settings, idp_key, now)
        same_agent = synthetic_id("agt")
        w.agents = {
            "A": Agent(same_agent, synthetic_id("agk"), p256.generate(), binding.tenant_id, True),
            "A_next": Agent(same_agent, synthetic_id("agk"), p256.generate(), binding.tenant_id, False),  # added by case 29
            "B": Agent(synthetic_id("agt"), synthetic_id("agk"), p256.generate(), binding.tenant_id, True),
            "C_other_tenant": Agent(synthetic_id("agt"), synthetic_id("agk"), p256.generate(), binding.other_tenant_id or "", binding.other_tenant_id is not None),
            "attacker": Agent(synthetic_id("agt"), synthetic_id("agk"), p256.generate(), binding.tenant_id, False),
        }
        caps = sorted({t.capability_id for t in binding.targets.values()} | {t.confirm["capability_id"] for t in binding.targets.values() if t.confirm})
        until = now() + binding.delegation_lifetime_s
        w.delegations = {
            "dA": Delegation(synthetic_id("dlg"), "X", "A", caps, until),
            "dB": Delegation(synthetic_id("dlg"), "X", "B", caps, until),
            "dA_next": Delegation(synthetic_id("dlg"), "X", "A_next", caps, until, listed=False),
            "dC": Delegation(synthetic_id("dlg"), "other", "C_other_tenant", caps, until, listed=binding.other_tenant_id is not None),
        }
        return w

    def principal_id(self, name: str) -> str:
        if name == "other":
            if not self.binding.other_tenant_principal:
                raise BindingError("no other-tenant principal is bound")
            return self.binding.other_tenant_principal
        return self.binding.principals[name]

    def delegation_of(self, agent: str) -> str:
        return {"A": "dA", "A_next": "dA_next", "B": "dB", "C_other_tenant": "dC", "attacker": "dA"}[agent]

    def key_list(self, tenant_id: str, generation: int) -> Json:
        keys = [{"kid": a.kid, "agent_id": a.agent_id, "alg": "ES256", "public_key_pem": a.key.public.pem()}
                for a in self.agents.values() if a.listed and a.tenant_id == tenant_id]
        listed_kids = {k["kid"] for k in keys}
        dels = []
        for d in self.delegations.values():
            a = self.agents[d.agent]
            if d.listed and a.tenant_id == tenant_id and a.kid in listed_kids:
                dels.append({"delegation_id": d.delegation_id, "principal_id": self.principal_id(d.principal), "kid": a.kid,
                             "capabilities": d.capabilities, "expires_at": _rfc3339(d.expires_at)})
        return {"schema_version": "1.0", "tenant_id": tenant_id, "generation": generation, "keys": keys, "delegations": dels}

    def publish(self, contracts: Contracts | None = None) -> None:
        """Writes each bound tenant's key list: validated against agent-key-list.v1, generation above the file's, an atomic rename (never an edit in place)."""
        for tenant in [self.binding.tenant_id, *([self.binding.other_tenant_id] if self.binding.other_tenant_id else [])]:
            path = self.binding.key_list_dir / f"{tenant}.json"
            current = self.generations.get(tenant, _generation_in(path))
            doc = self.key_list(tenant, current + 1)
            _valid(contracts or Contracts(), "agent-key-list.v1", doc)
            fd, tmp = tempfile.mkstemp(dir=self.binding.key_list_dir, prefix=".ben39-", suffix=".tmp")
            os.fchmod(fd, 0o644)  # public keys only; the core reads the list as its own user (A1730), and only the harness writes it
            with os.fdopen(fd, "w", encoding="utf-8") as f:
                json.dump(doc, f, separators=(",", ":"))
                f.flush()
                os.fsync(f.fileno())
            os.replace(tmp, path)
            self.generations[tenant] = current + 1

    def token(self, agent: str, *, delegation: str | None = None, sub: str | None = None, iat_shift: int = 0) -> str:
        a = self.agents[agent]
        d = self.delegations[delegation or self.delegation_of(agent)]
        iat = self.now() + iat_shift
        return wire.agent_token(self.idp_key, self.binding.idp_kid, wire.AgentClaims(
            sub=self.principal_id(sub or d.principal), aud=self.binding.audience, tenant_id=a.tenant_id, iat=iat, exp=iat + self.settings.token_lifetime_s,
            agent_id=a.agent_id, delegation_ref=d.delegation_id, cnf_kid=a.kid))


def _valid(contracts: Contracts, name: str, doc: Any) -> None:
    errors = contracts.errors(name, doc)
    if errors:
        raise BindingError(f"not a valid {name}: {errors[:3]}")


def _generation_in(path: Path) -> int:
    try:
        doc = json.loads(path.read_text(encoding="utf-8"))
    except FileNotFoundError:
        return 0
    g = doc.get("generation") if isinstance(doc, dict) else None
    return g if isinstance(g, int) and not isinstance(g, bool) and g > 0 else 0


def _rfc3339(unix: int) -> str:
    return datetime.fromtimestamp(unix, UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
