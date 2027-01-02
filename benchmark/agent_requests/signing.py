"""ING-driver (A2294, A2296): the agent's side of the proposal signature, byte for byte what services/core/edge/proposalsig verifies.
Header: `kid=<agk_..>, created=<unix>, expires=<unix>, nonce=<b64url>, sig=<b64url>` (that order, one spelling). Message: the label `noema/agent-proposal/v1`, a 0x00 byte, then the RFC 8785 form of the scope
{aud, tenant_id, method, path, body_sha256, token_sha256, kid, created, expires, nonce}. Every value is a string or an integer, so RFC 8785 is sorted keys, no spaces, no escaping of printable ASCII.
The core checks created/expires against its clock (window and skew are the Founder's, A1518); this module takes `created` and the lifetime from its caller and holds no value of its own. SYNTHETIC."""
import base64
import hashlib
import json
import re
from dataclasses import dataclass

from benchmark.agent_requests import p256

LABEL = "noema/agent-proposal/v1"
HEADER = "Noema-Agent-Signature"
PROPOSE = ("POST", "/v1/proposals")


def sha256_tag(data: bytes) -> str:
    """crypto.Hash of the core: "sha256:" and the lower-case hex digest."""
    return "sha256:" + hashlib.sha256(data).hexdigest()


def b64url(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode()


@dataclass(frozen=True)
class Scope:
    audience: str
    tenant_id: str
    method: str
    path: str
    body_sha256: str
    token_sha256: str
    kid: str
    created: int
    expires: int
    nonce: str


def message(scope: Scope) -> bytes:
    canonical = json.dumps(
        {"aud": scope.audience, "body_sha256": scope.body_sha256, "created": scope.created, "expires": scope.expires, "kid": scope.kid, "method": scope.method,
         "nonce": scope.nonce, "path": scope.path, "tenant_id": scope.tenant_id, "token_sha256": scope.token_sha256},
        sort_keys=True, separators=(",", ":"), ensure_ascii=True,
    )
    return LABEL.encode() + b"\x00" + canonical.encode()


def header_value(scope: Scope, key: int) -> str:
    sig = p256.sign(key, message(scope))
    return f"kid={scope.kid}, created={scope.created}, expires={scope.expires}, nonce={scope.nonce}, sig={b64url(sig)}"


@dataclass(frozen=True)
class SignedRequest:
    method: str
    path: str
    headers: dict[str, str]
    body: bytes


PROFILE_TAG = "noema-agent-v1"
PROFILE_COMPONENTS = ("@method", "@target-uri", "content-digest", "content-type", "authorization")


def content_digest(body: bytes) -> str:
    """RFC 9530 section 2: one sha-256 member over the exact body bytes."""
    return "sha-256=:" + base64.b64encode(hashlib.sha256(body).digest()).decode("ascii") + ":"


def profile_params(kid: str, created: int, expires: int, nonce: str) -> str:
    """RFC 9421 section 2.3: the inner list of the profile's components and its parameters (ING-01 release 2; A2213 to A2215); what Signature-Input carries and @signature-params signs."""
    inner = "(" + " ".join(f'"{c}"' for c in PROFILE_COMPONENTS) + ")"
    return inner + f';keyid="{kid}";created={created};expires={expires};nonce="{nonce}";tag="{PROFILE_TAG}"'


def sign_request(*, method: str, path: str, body: bytes, token: str, key: int, kid: str, audience: str, tenant_id: str, created: int, lifetime_s: int, nonce: str,
                 public_address: str | None = None) -> SignedRequest:
    """One signed request. `lifetime_s` is the caller's (a value inside the core's freshness window is the Founder's setting); the signature covers the exact body bytes and the exact token.
    With `public_address` (the core's own origin, the one its verifier builds @target-uri from, A2214) a POST is signed under the RFC 9421 profile; a GET keeps the legacy header until the
    follow verb replaces it; without an address every request is legacy, as before."""
    if method == "POST" and public_address:
        digest = content_digest(body)
        params = profile_params(kid, created, created + lifetime_s, nonce)
        base = "\n".join([f'"@method": {method}', f'"@target-uri": {public_address}{path}', f'"content-digest": {digest}', '"content-type": application/json',
                          f'"authorization": Bearer {token}', f'"@signature-params": {params}']).encode("ascii")
        sig = base64.b64encode(p256.sign(key, base)).decode("ascii")
        headers = {"Authorization": f"Bearer {token}", "Content-Type": "application/json", "Content-Digest": digest, "Signature-Input": f"noema={params}", "Signature": f"noema=:{sig}:"}
        return SignedRequest(method, path, headers, body)
    scope = Scope(audience, tenant_id, method, path, sha256_tag(body), sha256_tag(token.encode()), kid, created, created + lifetime_s, nonce)
    headers = {"Authorization": f"Bearer {token}", HEADER: header_value(scope, key)}
    if method == "POST":
        headers["Content-Type"] = "application/json"
    return SignedRequest(method, path, headers, body)


@dataclass(frozen=True)
class Parsed:
    kid: str
    created: int
    expires: int
    nonce: str
    signature: bytes


_HEADER = re.compile(r"^kid=(agk_[0-9A-Za-z]{2,32}), created=(0|[1-9][0-9]{0,15}), expires=(0|[1-9][0-9]{0,15}), nonce=([A-Za-z0-9_-]{16,64}), sig=([A-Za-z0-9_-]{86})$")


def parse_header(value: str) -> Parsed:
    """The core's header grammar (edge/proposalsig header.go), so a test reads back exactly what a request carries. Raises ValueError on anything else."""
    m = _HEADER.match(value)
    if m is None:
        raise ValueError("not a Noema-Agent-Signature value")
    return Parsed(m[1], int(m[2]), int(m[3]), m[4], base64.urlsafe_b64decode(m[5] + "=="))
