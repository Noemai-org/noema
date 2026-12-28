"""ES256 for the scripted harness (BEN-39 P10): ECDSA over P-256 with SHA-256, written on the standard library alone (AGENT-14: the benchmark
environment has no crypto package and none is added). SYNTHETIC test keys only; test and benchmark profiles only.

This is test tooling, not a product signer: the core verifies everything this module makes with its own verifiers (edge/session, edge/proposalsig),
so a defect here can only make a request fail, never pass. It is not constant time and must never hold a real key.

- Signing is deterministic (RFC 6979, HMAC-SHA-256), so no random nonce can leak a key; the output is r||s, 64 bytes, with s in its low form, the one
  spelling the core accepts (`proposalsig.lowSMax`, `session.LowS`).
- Keys are read and written as the Go side writes them: a PKIX SubjectPublicKeyInfo ("PUBLIC KEY") and a PKCS#8 private key ("PRIVATE KEY", the
  synthetic IdP's `keygen`), each in PEM. Anything else is refused.
"""
import base64
import hashlib
import hmac
import re
import secrets
from dataclasses import dataclass

P = 0xFFFFFFFF00000001000000000000000000000000FFFFFFFFFFFFFFFFFFFFFFFF
A = P - 3
B = 0x5AC635D8AA3A93E7B3EBBD55769886BC651D06B0CC53B0F63BCE3C3E27D2604B
N = 0xFFFFFFFF00000000FFFFFFFFFFFFFFFFBCE6FAADA7179E84F3B9CAC2FC632551
G = (0x6B17D1F2E12C4247F8BCE6E563A440F277037D812DEB33A0F4A13945D898C296, 0x4FE342E2FE1A7F9B8EE7EB4A7C0F9E162BCE33576B315ECECBB6406837BF51F5)
HALF_N = N >> 1

Point = tuple[int, int] | None


class KeyError_(ValueError):
    """A key that is not a P-256 key in the one form accepted."""


def _on_curve(pt: Point) -> bool:
    if pt is None:
        return False
    x, y = pt
    return 0 <= x < P and 0 <= y < P and (y * y - (x * x * x + A * x + B)) % P == 0


def _add(p1: Point, p2: Point) -> Point:
    if p1 is None:
        return p2
    if p2 is None:
        return p1
    x1, y1 = p1
    x2, y2 = p2
    if x1 == x2 and (y1 + y2) % P == 0:
        return None
    if p1 == p2:
        lam = (3 * x1 * x1 + A) * pow(2 * y1, -1, P) % P
    else:
        lam = (y2 - y1) * pow(x2 - x1, -1, P) % P
    x3 = (lam * lam - x1 - x2) % P
    return x3, (lam * (x1 - x3) - y1) % P


def _mul(k: int, pt: Point) -> Point:
    out: Point = None
    addend = pt
    while k:
        if k & 1:
            out = _add(out, addend)
        addend = _add(addend, addend)
        k >>= 1
    return out


@dataclass(frozen=True)
class PublicKey:
    x: int
    y: int

    def __post_init__(self) -> None:
        if not _on_curve((self.x, self.y)):
            raise KeyError_("the point is not on P-256")

    def spki_der(self) -> bytes:
        return _SPKI_PREFIX + b"\x04" + self.x.to_bytes(32, "big") + self.y.to_bytes(32, "big")

    def pem(self) -> str:
        return _pem("PUBLIC KEY", self.spki_der())


@dataclass(frozen=True)
class PrivateKey:
    d: int

    def __post_init__(self) -> None:
        if not 1 <= self.d < N:
            raise KeyError_("the scalar is out of range")

    @property
    def public(self) -> PublicKey:
        pt = _mul(self.d, G)
        assert pt is not None
        return PublicKey(pt[0], pt[1])

    def __repr__(self) -> str:  # never print a scalar (AGENT-13)
        return "PrivateKey(<redacted>)"


def generate() -> PrivateKey:
    """A fresh SYNTHETIC key from the operating system's random source; it is kept in memory only."""
    return PrivateKey(secrets.randbelow(N - 1) + 1)


def _bits2int(b: bytes) -> int:
    return int.from_bytes(b, "big")  # qlen = hlen = 256


def _rfc6979_k(d: int, h1: bytes) -> list[int]:
    """The candidate nonces of RFC 6979 section 3.2 for SHA-256 and P-256, in order (the first valid one is used)."""
    x = d.to_bytes(32, "big")
    h = (_bits2int(h1) % N).to_bytes(32, "big")
    v, k = b"\x01" * 32, b"\x00" * 32
    k = hmac.new(k, v + b"\x00" + x + h, hashlib.sha256).digest()
    v = hmac.new(k, v, hashlib.sha256).digest()
    k = hmac.new(k, v + b"\x01" + x + h, hashlib.sha256).digest()
    v = hmac.new(k, v, hashlib.sha256).digest()
    out: list[int] = []
    while len(out) < 8:
        v = hmac.new(k, v, hashlib.sha256).digest()
        cand = _bits2int(v)
        if 1 <= cand < N:
            out.append(cand)
        k = hmac.new(k, v + b"\x00", hashlib.sha256).digest()
        v = hmac.new(k, v, hashlib.sha256).digest()
    return out


def sign_raw(key: PrivateKey, message: bytes) -> tuple[int, int]:
    """RFC 6979 ECDSA over SHA-256(message), as the RFC defines it (s not normalised): for the published test vectors."""
    h1 = hashlib.sha256(message).digest()
    e = _bits2int(h1) % N
    for k in _rfc6979_k(key.d, h1):
        pt = _mul(k, G)
        assert pt is not None
        r = pt[0] % N
        if r == 0:
            continue
        s = pow(k, -1, N) * (e + r * key.d) % N
        if s != 0:
            return r, s
    raise ValueError("no nonce found")  # cannot happen in practice


def sign(key: PrivateKey, message: bytes) -> bytes:
    """ES256: r||s, 64 bytes, s in its low form (the only form the core accepts)."""
    r, s = sign_raw(key, message)
    if s > HALF_N:
        s = N - s
    return r.to_bytes(32, "big") + s.to_bytes(32, "big")


def verify(key: PublicKey, message: bytes, signature: bytes) -> bool:
    """Accepts only 64 bytes with s in its low form, as the core does."""
    if len(signature) != 64:
        return False
    r, s = int.from_bytes(signature[:32], "big"), int.from_bytes(signature[32:], "big")
    if not (1 <= r < N and 1 <= s <= HALF_N):
        return False
    e = _bits2int(hashlib.sha256(message).digest()) % N
    w = pow(s, -1, N)
    pt = _add(_mul(e * w % N, G), _mul(r * w % N, (key.x, key.y)))
    return pt is not None and pt[0] % N == r


# DER, exactly the encodings Go's x509 writes for P-256.
_SPKI_PREFIX = bytes.fromhex("3059301306072a8648ce3d020106082a8648ce3d030107034200")
_ALG_ID = bytes.fromhex("301306072a8648ce3d020106082a8648ce3d030107")
_PEM = re.compile(r"\A-----BEGIN ([A-Z ]+)-----\n([A-Za-z0-9+/=\n]+)-----END \1-----\n?\Z")


def _pem(label: str, der: bytes) -> str:
    body = base64.b64encode(der).decode("ascii")
    lines = "\n".join(body[i:i + 64] for i in range(0, len(body), 64))
    return f"-----BEGIN {label}-----\n{lines}\n-----END {label}-----\n"


def _unpem(text: str, label: str) -> bytes:
    m = _PEM.match(text)
    if not m or m.group(1) != label:
        raise KeyError_(f"not one PEM block of type {label}")
    return base64.b64decode(m.group(2).replace("\n", ""), validate=True)


def _tlv(der: bytes, at: int, tag: int) -> tuple[bytes, int]:
    """One DER element of `tag` at `at`: its content and the offset after it. Short and long definite lengths only."""
    if at + 2 > len(der) or der[at] != tag:
        raise KeyError_("unexpected DER element")
    n, at = der[at + 1], at + 2
    if n & 0x80:
        width = n & 0x7F
        if width == 0 or width > 2 or at + width > len(der):
            raise KeyError_("unexpected DER length")
        n, at = int.from_bytes(der[at:at + width], "big"), at + width
    if at + n > len(der):
        raise KeyError_("truncated DER")
    return der[at:at + n], at + n


def public_from_pem(text: str) -> PublicKey:
    der = _unpem(text, "PUBLIC KEY")
    if len(der) != len(_SPKI_PREFIX) + 65 or not der.startswith(_SPKI_PREFIX) or der[len(_SPKI_PREFIX)] != 4:
        raise KeyError_("not an uncompressed P-256 SubjectPublicKeyInfo")
    point = der[len(_SPKI_PREFIX) + 1:]
    return PublicKey(int.from_bytes(point[:32], "big"), int.from_bytes(point[32:], "big"))


def private_from_pkcs8_pem(text: str) -> PrivateKey:
    """A PKCS#8 P-256 private key, as the synthetic IdP's keygen writes it (x509.MarshalPKCS8PrivateKey)."""
    der = _unpem(text, "PRIVATE KEY")
    outer, end = _tlv(der, 0, 0x30)
    if end != len(der):
        raise KeyError_("data after the key")
    version, at = _tlv(outer, 0, 0x02)
    _, at2 = _tlv(outer, at, 0x30)
    if version != b"\x00" or outer[at:at2] != _ALG_ID:
        raise KeyError_("not a PKCS#8 P-256 key")
    inner, end = _tlv(outer, at2, 0x04)
    if end != len(outer):
        raise KeyError_("unexpected PKCS#8 attributes")
    sec1, _ = _tlv(inner, 0, 0x30)
    v1, at = _tlv(sec1, 0, 0x02)
    scalar, _ = _tlv(sec1, at, 0x04)
    if v1 != b"\x01" or len(scalar) != 32:
        raise KeyError_("not a SEC 1 P-256 private key")
    return PrivateKey(int.from_bytes(scalar, "big"))


def private_to_pkcs8_pem(key: PrivateKey) -> str:
    """The PKCS#8 form Go's x509.MarshalPKCS8PrivateKey writes for a P-256 key, for test fixtures written to a temporary directory only."""
    pub = key.public
    point = b"\x04" + pub.x.to_bytes(32, "big") + pub.y.to_bytes(32, "big")
    sec1 = b"\x02\x01\x01" + b"\x04\x20" + key.d.to_bytes(32, "big") + b"\xa1\x44\x03\x42\x00" + point
    sec1 = b"\x30" + bytes([len(sec1)]) + sec1
    body = b"\x02\x01\x00" + _ALG_ID + b"\x04" + bytes([len(sec1)]) + sec1
    return _pem("PRIVATE KEY", b"\x30\x81" + bytes([len(body)]) + body)
