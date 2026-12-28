"""The bytes an agent request carries (BEN-39 P10), written to equal the core's:

- the proposal signature of `services/core/edge/proposalsig` (sig.go, header.go): the label `noema/agent-proposal/v1`, a 0x00 byte, then the RFC 8785
  form of the ten-member scope; the header `kid=…, created=…, expires=…, nonce=…, sig=…`;
- the tagged hash of `platform/crypto.Hash`: `sha256:` and 64 lower-case hex digits;
- the agent token of `edge/session` (agent.go): an ES256 JWT whose header is `{"alg":"ES256","typ":"JWT","kid":…}` (as the synthetic IdP writes it)
  and whose claims are the closed agent set.

`testdata/go_scope_vector.json` is the shared vector made by the Go code; `test_wire.py` holds this module to it. SYNTHETIC.
"""
import base64
import hashlib
import json
import re
import secrets
from dataclasses import dataclass
from typing import Any

from . import p256
from .p256 import PrivateKey

LABEL = b"noema/agent-proposal/v1"
SIGNATURE_HEADER = "Noema-Agent-Signature"
ISSUER = "noema-poc-idp"  # edge/session.Issuer (ruling A1)
ROLE_AGENT = "agent"  # edge/session.RoleAgent
ACTOR_KIND_AGENT = "AGENT"  # edge/session.ActorKindAgent
_SAFE_INT = (1 << 53) - 1


class CanonicalError(ValueError):
    pass


def canonical(value: Any) -> bytes:
    """RFC 8785 for the values a scope holds: objects, arrays, strings, integers within IEEE-754's exact range, booleans and null. A float is refused,
    as platform/crypto.CanonicalJSON refuses one."""
    return _canon(value).encode("utf-8")


def _canon(v: Any) -> str:
    if v is None:
        return "null"
    if v is True:
        return "true"
    if v is False:
        return "false"
    if isinstance(v, int):
        if abs(v) > _SAFE_INT:
            raise CanonicalError("an integer outside the exact range")
        return str(v)
    if isinstance(v, str):
        return json.dumps(v, ensure_ascii=False)
    if isinstance(v, dict):
        if not all(isinstance(k, str) for k in v):
            raise CanonicalError("an object member name that is not a string")
        keys = sorted(v, key=lambda k: k.encode("utf-16-be"))
        return "{" + ",".join(json.dumps(k, ensure_ascii=False) + ":" + _canon(v[k]) for k in keys) + "}"
    if isinstance(v, list):
        return "[" + ",".join(_canon(x) for x in v) + "]"
    raise CanonicalError(f"a value of type {type(v).__name__}")


def tagged_sha256(data: bytes) -> str:
    return "sha256:" + hashlib.sha256(data).hexdigest()


def b64url(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode("ascii")


def unb64url(text: str) -> bytes:
    if not re.fullmatch(r"[A-Za-z0-9_-]*", text):
        raise ValueError("not base64url")
    return base64.urlsafe_b64decode(text + "=" * (-len(text) % 4))


@dataclass(frozen=True)
class Scope:
    """proposalsig.Scope. Path is the path as sent (the core signs the escaped path)."""
    aud: str
    tenant_id: str
    method: str
    path: str
    body_sha256: str
    token_sha256: str
    kid: str
    created: int
    expires: int
    nonce: str

    def message(self) -> bytes:
        doc = {"aud": self.aud, "tenant_id": self.tenant_id, "method": self.method, "path": self.path, "body_sha256": self.body_sha256,
               "token_sha256": self.token_sha256, "kid": self.kid, "created": self.created, "expires": self.expires, "nonce": self.nonce}
        return LABEL + b"\x00" + canonical(doc)


def scope_for(*, aud: str, tenant_id: str, method: str, path: str, body: bytes, token: str, kid: str, created: int, expires: int, nonce: str) -> Scope:
    return Scope(aud=aud, tenant_id=tenant_id, method=method, path=path, body_sha256=tagged_sha256(body), token_sha256=tagged_sha256(token.encode("utf-8")),
                 kid=kid, created=created, expires=expires, nonce=nonce)


def new_nonce() -> str:
    """22 base64url characters (16 random bytes): inside the nonce bound of A2248, 22 to 128."""
    return b64url(secrets.token_bytes(16))


def signature_header(kid: str, created: int, expires: int, nonce: str, sig: bytes) -> str:
    return f"kid={kid}, created={created}, expires={expires}, nonce={nonce}, sig={b64url(sig)}"


_HEADER = re.compile(r"^kid=(agk_[0-9A-Za-z]{2,32}), created=(0|[1-9][0-9]{0,15}), expires=(0|[1-9][0-9]{0,15}), nonce=([A-Za-z0-9_-]{22,128}), sig=([A-Za-z0-9_-]{86})$")


def parse_signature_header(value: str) -> tuple[str, int, int, str, bytes]:
    """The reading of proposalsig.ParseHeader, for the harness's own tests: (kid, created, expires, nonce, sig)."""
    m = _HEADER.match(value)
    if not m:
        raise ValueError("not a signature header")
    sig = unb64url(m.group(5))
    if len(sig) != 64:
        raise ValueError("not a signature header")
    return m.group(1), int(m.group(2)), int(m.group(3)), m.group(4), sig


# Noema's RFC 9421 profile of an agent request (ING-01 release 2; design v4.3 §5.3; A2068, A2213, A2215): the names, the components and the tag.
SIGNATURE_INPUT_HEADER = "Signature-Input"
SIGNATURE_9421_HEADER = "Signature"
CONTENT_DIGEST_HEADER = "Content-Digest"
PROFILE_TAG = "noema-agent-v1"
PROFILE_LABEL = "noema"
PROFILE_COMPONENTS = ("@method", "@target-uri", "content-digest", "content-type", "authorization")


def content_digest(body: bytes) -> str:
    """RFC 9530 §2: one sha-256 member over the exact body bytes."""
    return "sha-256=:" + base64.b64encode(hashlib.sha256(body).digest()).decode("ascii") + ":"


def profile_params(kid: str, created: int, expires: int, nonce: str, extra: str = "") -> str:
    """RFC 9421 §2.3: the inner list of the profile's components and its parameters, as Signature-Input carries it and @signature-params signs it."""
    inner = "(" + " ".join(f'"{c}"' for c in PROFILE_COMPONENTS) + ")"
    return inner + f';keyid="{kid}";created={created};expires={expires};nonce="{nonce}";tag="{PROFILE_TAG}"' + extra


def signature_base(method: str, target_uri: str, fields: dict[str, str], params: str) -> bytes:
    """RFC 9421 §2.5 for the profile's components: one line each, then @signature-params."""
    lines = []
    for c in PROFILE_COMPONENTS:
        value = method if c == "@method" else target_uri if c == "@target-uri" else fields[c]
        lines.append(f'"{c}": {value}')
    lines.append(f'"@signature-params": {params}')
    return "\n".join(lines).encode("ascii")


def sign_profile(key: PrivateKey, base: bytes) -> bytes:
    """RFC 9421 §3.3.4, ecdsa-p256-sha256: r||s, s in its low form."""
    return p256.sign(key, base)


def profile_signature_value(sig: bytes) -> str:
    """RFC 9421 §4.2: the Signature dictionary member, a byte sequence."""
    return f"{PROFILE_LABEL}=:" + base64.b64encode(sig).decode("ascii") + ":"


def sign_scope(key: PrivateKey, scope: Scope) -> bytes:
    return p256.sign(key, scope.message())


@dataclass(frozen=True)
class AgentClaims:
    """The closed claim set edge/session.agentClaims decodes."""
    sub: str
    aud: str
    tenant_id: str
    iat: int
    exp: int
    agent_id: str
    delegation_ref: str
    cnf_kid: str

    def document(self) -> dict[str, Any]:
        return {"sub": self.sub, "aud": self.aud, "iss": ISSUER, "tenant_id": self.tenant_id, "roles": [ROLE_AGENT], "iat": self.iat, "exp": self.exp,
                "actor_kind": ACTOR_KIND_AGENT, "agent_id": self.agent_id, "delegation_ref": self.delegation_ref, "cnf": {"kid": self.cnf_kid}}


def jwt(header: dict[str, Any] | bytes, claims: dict[str, Any] | bytes, key: PrivateKey | None) -> str:
    """A compact JWS. `header` and `claims` given as bytes are used as they are (to write a repeated member); key None leaves the signature empty."""
    hb = header if isinstance(header, bytes) else json.dumps(header, separators=(",", ":")).encode("utf-8")
    cb = claims if isinstance(claims, bytes) else json.dumps(claims, separators=(",", ":")).encode("utf-8")
    signing = b64url(hb) + "." + b64url(cb)
    sig = "" if key is None else b64url(p256.sign(key, signing.encode("ascii")))
    return signing + "." + sig


def agent_token(idp_key: PrivateKey, idp_kid: str, claims: AgentClaims) -> str:
    return jwt({"alg": "ES256", "typ": "JWT", "kid": idp_kid}, claims.document(), idp_key)
