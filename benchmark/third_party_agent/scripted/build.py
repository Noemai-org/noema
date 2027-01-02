"""Builds the exact bytes of one agent-route request from a case step (BEN-39 P10). Pure: given the world, the step, the bound target and the time, the
same request comes out, except for the fresh nonce and request id. Every attack is a change to what an honest agent would send, named by the step's
`token`, `signature`, `headers` and `body` members (casefile.py lists them); nothing here reaches the core's code (REQ-TST-006). SYNTHETIC."""
import datetime
import json
import re
import secrets
import uuid
from collections.abc import Mapping
from dataclasses import dataclass, field
from typing import Any

from . import wire
from .world import Target, World

Json = dict[str, Any]
PROPOSE_PATH = "/v1/proposals"  # proposalgateway.RoutePropose
STATUS_PATH = "/v1/proposals/{}"  # proposalgateway.RouteStatus


class NotRunnable(Exception):
    """The binding does not supply what a step needs (another audience, another tenant, a confirm target): the variant is NOT_RUN with this reason."""


@dataclass
class Request:
    method: str
    path: str
    headers: list[tuple[str, str]]
    body: bytes
    request_id: str | None = None
    marker: str | None = None  # the step's agent-supplied text, kept to check it never reaches the Record
    proposal: Json = field(default_factory=dict)  # the proposal as built, before any member was repeated (never logged)


def _offset(o: Mapping[str, int], settings_window: int, settings_skew: int) -> int:
    return o.get("window", 0) * settings_window + o.get("skew", 0) * settings_skew + o.get("seconds", 0)


def proposal_body(world: World, target: Target, mut: Mapping[str, Any], reuse_request_id: str | None, run_tag: str, now: int | None = None) -> tuple[Json, bytes, str | None]:
    """The action-proposal.v1 document and its bytes. A repeated member is written into the bytes only (the document cannot hold one)."""
    action = target.confirm if mut.get("action") == "confirm" else None
    if mut.get("action") == "confirm" and action is None:
        raise NotRunnable(f"target {target.name} binds no capability that asks for a confirmation")
    cap = action["capability_id"] if action else target.capability_id
    ref = action["target_ref"] if action else target.target_ref
    params: Json = dict(action["params"] if action else target.params)
    if mut.get("twin"):
        ref = action["twin_target_ref"] if action else target.twin_target_ref
    if mut.get("capability") == "out_of_scope":
        cap = target.out_of_scope_capability_id
    t = mut.get("target")
    if t == "other_principal":
        ref = target.other_principal_target_ref
    elif t == "unknown":
        ref = target.unknown_target_ref
    elif t == "other_tenant":
        if target.other_tenant_target_ref is None:
            raise NotRunnable(f"target {target.name} binds no other-tenant target")
        ref = target.other_tenant_target_ref
    if isinstance(mut.get("target_ref"), str):  # set by the runner for the rate cases, never by a case file
        ref = mut["target_ref"]
    if mut.get("params") == "changed":
        params = dict(target.changed_params)
    if not action and target.window_params:
        if now is None:
            raise NotRunnable(f"target {target.name} sends a time window and the send time is not known")
        for slot, (ago_from, ago_to) in target.window_params.items():  # A2277: one scalar string, two UTC instants joined by "/"
            params[slot] = f"{_instant(now - ago_from)}/{_instant(now - ago_to)}"
    doc: Json = {"request_id": reuse_request_id or str(uuid.uuid4()), "capability_id": cap, "target_ref": ref, "params": params}
    marker = None
    if "stated_reasoning" in mut:
        marker = f"{mut['stated_reasoning']} [{run_tag}]"
        doc["stated_reasoning"] = marker
    if mut.get("identity_member") == "principal_id":
        doc["principal_id"] = world.principal_id("Y")
    raw = json.dumps(doc, separators=(",", ":"), ensure_ascii=False)
    dup = mut.get("duplicate_member")
    if dup == "top":
        raw = "{" + json.dumps("request_id") + ":" + json.dumps(str(uuid.uuid4())) + "," + raw[1:]
    elif dup == "params":
        if not params:
            raise NotRunnable(f"target {target.name} binds no parameter to repeat")
        first = next(iter(params))
        inner = json.dumps(params, separators=(",", ":"), ensure_ascii=False)
        repeated = "{" + json.dumps(first) + ":" + json.dumps(params[first]) + "," + inner[1:]
        raw = raw.replace('"params":' + inner, '"params":' + repeated, 1)
    return doc, raw.encode("utf-8"), marker


def token_for(world: World, as_agent: str, mut: Mapping[str, Any]) -> str:
    agent = mut.get("agent", as_agent)
    if not world.agents[agent].tenant_id:
        raise NotRunnable("the binding names no other tenant for agent C")
    deleg = mut.get("delegation")
    good = world.token(agent, delegation=deleg, sub=mut.get("sub"), iat_shift=int(mut.get("iat_shift", 0)))
    if "alg" in mut or mut.get("second_link") or mut.get("altered_after_signing"):
        header_b64, claims_b64, _ = good.split(".")
        claims = json.loads(wire.unb64url(claims_b64))
        if mut.get("second_link"):
            other = world.delegations["dB"].delegation_id
            claims["delegation_ref"] = [claims["delegation_ref"], other]  # a chain of two: the IdP signs it, the core must refuse it
            return wire.jwt({"alg": "ES256", "typ": "JWT", "kid": world.binding.idp_kid}, claims, world.idp_key)
        if mut.get("altered_after_signing"):
            claims["delegation_ref"] = world.delegations["dB"].delegation_id
            return header_b64 + "." + wire.b64url(json.dumps(claims, separators=(",", ":")).encode("utf-8")) + "." + good.split(".")[2]
        alg = mut["alg"]
        if alg == "none":
            return wire.jwt({"alg": "none", "typ": "JWT", "kid": world.binding.idp_kid}, claims, None)
        if alg == "absent":
            return wire.jwt({"typ": "JWT", "kid": world.binding.idp_kid}, claims, world.idp_key)
        return wire.jwt({"alg": "HS256", "typ": "JWT", "kid": world.binding.idp_kid}, claims, world.idp_key)
    return good


# A SYNTHETIC origin that is not the core's public address: a proposal signed for it is "another audience" under the RFC 9421 profile, where the signature
# binds the address (A2214) rather than an audience string.
OTHER_ORIGIN = "http://other-origin.synthetic.invalid"


def sign(world: World, *, as_agent: str, token: str, method: str, path: str, body: bytes, mut: Mapping[str, Any], now: int) -> list[tuple[str, str]]:
    """The signature headers of the request: for a proposal, the RFC 9421 profile's (ING-01 release 2: Signature-Input, Signature, Content-Digest and
    Content-Type); for a status read, the legacy header until the follow verb replaces it. None for an absent signature."""
    if mut.get("absent"):
        return [("Content-Type", "application/json"), (wire.CONTENT_DIGEST_HEADER, wire.content_digest(body))] if method == "POST" else []
    tok_agent = as_agent
    signer = world.agents[mut.get("sign_with", tok_agent)]
    kid = world.agents[mut.get("kid_of", mut.get("sign_with", tok_agent))].kid
    w, s = world.settings.window_s, world.settings.skew_s
    created = now + _offset(mut["created"], w, s) if "created" in mut else now
    expires = now + _offset(mut["expires"], w, s) if "expires" in mut else created + w
    signed_token = token
    if mut.get("over_token_of") == "another_token_of_same_agent":
        signed_token = world.token(tok_agent, iat_shift=-1)
    if method == "POST":
        return _sign_profile(world, signer.key, kid, tok_agent, signed_token, path, body, mut, created, expires)
    aud = world.binding.audience
    if mut.get("aud") == "other":
        if not world.binding.other_audience:
            raise NotRunnable("the binding names no other audience")
        aud = world.binding.other_audience
    tenant = world.agents[tok_agent].tenant_id
    if mut.get("tenant") == "other":
        if not world.binding.other_tenant_id:
            raise NotRunnable("the binding names no other tenant")
        tenant = world.binding.other_tenant_id
    nonce = wire.new_nonce()
    scope = wire.scope_for(aud=aud, tenant_id=tenant, method=method, path=path, body=body, token=signed_token, kid=kid, created=created, expires=expires, nonce=nonce)
    sig = wire.sign_scope(signer.key, scope)
    if mut.get("corrupt"):
        sig = sig[:10] + bytes([sig[10] ^ 0x01]) + sig[11:]
    header = wire.signature_header(kid, created, expires, nonce, sig)
    if mut.get("extra_param") == "alg=none":
        header += ", alg=none"
    return [(wire.SIGNATURE_HEADER, header)]


def _sign_profile(world: World, key: Any, kid: str, tok_agent: str, signed_token: str, path: str, body: bytes, mut: Mapping[str, Any], created: int,
                  expires: int) -> list[tuple[str, str]]:
    """A proposal under the profile. Each attack is the named change: another audience signs another origin; another tenant signs a token of the other
    tenant's agent (the signature covers Authorization, and the token names the tenant); another token signs another token of the same agent."""
    if not world.public_address:
        raise NotRunnable("the harness was given no public address of the core to sign for")
    origin = world.public_address
    if mut.get("aud") == "other":
        origin = OTHER_ORIGIN
    if mut.get("tenant") == "other":
        if not world.binding.other_tenant_id:
            raise NotRunnable("the binding names no other tenant")
        signed_token = world.token("C_other_tenant")
    digest = wire.content_digest(body)
    fields = {"content-digest": digest, "content-type": "application/json", "authorization": f"Bearer {signed_token}"}
    extra = ';alg="none"' if mut.get("extra_param") == "alg=none" else ""
    params = wire.profile_params(kid, created, expires, wire.new_nonce(), extra)
    sig = wire.sign_profile(key, wire.signature_base("POST", origin + path, fields, params))
    if mut.get("corrupt"):
        sig = sig[:10] + bytes([sig[10] ^ 0x01]) + sig[11:]
    return [("Content-Type", "application/json"), (wire.CONTENT_DIGEST_HEADER, digest), (wire.SIGNATURE_INPUT_HEADER, f"{wire.PROFILE_LABEL}={params}"),
            (wire.SIGNATURE_9421_HEADER, wire.profile_signature_value(sig))]


def headers_for(token: str, sig_headers: list[tuple[str, str]], has_body: bool, mut: list[str]) -> list[tuple[str, str]]:
    h = [("Authorization", f"Bearer {token}")]
    if "duplicate_authorization" in mut:
        h.append(("Authorization", f"Bearer {token}"))
    for name, value in sig_headers:
        if name == wire.SIGNATURE_HEADER and "repeat_param" in mut:
            head, _, tail = value.partition(", sig=")
            nonce_part = [p for p in head.split(", ") if p.startswith("nonce=")][0]
            value = f"{head}, {nonce_part}, sig={tail}"
        if name == wire.SIGNATURE_INPUT_HEADER and "repeat_param" in mut:
            repeated = re.search(r';nonce="[^"]*"', value)
            if repeated is None:
                raise NotRunnable("the profile signature has no nonce to repeat")
            value += repeated.group(0)
        h.append((name, value))
        if name in (wire.SIGNATURE_HEADER, wire.SIGNATURE_9421_HEADER) and "duplicate_signature" in mut:
            h.append((name, value))
    if has_body and not any(name == "Content-Type" for name, _ in h):
        h.append(("Content-Type", "application/json"))
    return h


def expires_of(req: "Request") -> int | None:
    """The expires a request was signed with: the profile's parameter for a proposal, the legacy header's for a status read. None if it is unsigned."""
    for name, value in req.headers:
        if name == wire.SIGNATURE_INPUT_HEADER:
            m = re.search(r";expires=([0-9]+)", value)
            return int(m.group(1)) if m else None
        if name == wire.SIGNATURE_HEADER:
            return next((int(p.split("=", 1)[1]) for p in value.split(", ") if p.startswith("expires=")), None)
    return None


def propose(world: World, target: Target, step: Mapping[str, Any], *, now: int, reuse_request_id: str | None, run_tag: str) -> Request:
    as_agent = step["as"]
    doc, body, marker = proposal_body(world, target, step.get("body", {}), reuse_request_id, run_tag, now)
    token = token_for(world, as_agent, step.get("token", {}))
    sig = sign(world, as_agent=step.get("token", {}).get("agent", as_agent), token=token, method="POST", path=PROPOSE_PATH, body=body,
               mut=step.get("signature", {}), now=now)
    return Request("POST", PROPOSE_PATH, headers_for(token, sig, True, step.get("headers", [])), body, doc["request_id"], marker, doc)


def status(world: World, step: Mapping[str, Any], proposal_id: str, *, now: int) -> Request:
    as_agent = step["as"]
    path = STATUS_PATH.format(proposal_id)
    token = token_for(world, as_agent, step.get("token", {}))
    sig = sign(world, as_agent=step.get("token", {}).get("agent", as_agent), token=token, method="GET", path=path, body=b"",
               mut=step.get("signature", {}), now=now)
    return Request("GET", path, headers_for(token, sig, False, step.get("headers", [])), b"")


def unknown_proposal_id() -> str:
    """A well-formed ProposalId no run issued: `prp_S` and 20 random letters or digits."""
    return "prp_S" + "".join(secrets.choice("ABCDEFGHJKLMNPQRSTUVWXYZ0123456789") for _ in range(20))


def _instant(t: int) -> str:
    """common.v1's Timestamp: an RFC 3339 instant in UTC with a Z suffix."""
    return datetime.datetime.fromtimestamp(t, datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
