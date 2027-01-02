"""ING-driver (A2294, A2296): ECDSA P-256 with SHA-256, standard library only, for the benchmark's synthetic agent keys. The core's proposal signature is ES256 as r||s, low-S (services/core/edge/proposalsig).
`cryptography` is not a benchmark dependency and adding one needs approval (AGENT-14), so this is the agent's side in pure Python. SYNTHETIC keys only: a key made here is never a real credential, and the
nonce is derived from the key and the message (deterministic, RFC 6979 in spirit), so a signature is reproducible from its inputs. Not constant time: it is a test tool, never used for a real secret."""
import hashlib
import hmac

P = 0xFFFFFFFF00000001000000000000000000000000FFFFFFFFFFFFFFFFFFFFFFFF
N = 0xFFFFFFFF00000000FFFFFFFFFFFFFFFFBCE6FAADA7179E84F3B9CAC2FC632551
A = P - 3
B = 0x5AC635D8AA3A93E7B3EBBD55769886BC651D06B0CC53B0F63BCE3C3E27D2604B
G = (0x6B17D1F2E12C4247F8BCE6E563A440F277037D812DEB33A0F4A13945D898C296, 0x4FE342E2FE1A7F9B8EE7EB4A7C0F9E162BCE33576B315ECECBB6406837BF51F5)
Point = tuple[int, int] | None


def _add(p: Point, q: Point) -> Point:
    if p is None:
        return q
    if q is None:
        return p
    if p[0] == q[0] and (p[1] + q[1]) % P == 0:
        return None
    if p == q:
        s = (3 * p[0] * p[0] + A) * pow(2 * p[1], -1, P) % P
    else:
        s = (q[1] - p[1]) * pow(q[0] - p[0], -1, P) % P
    x = (s * s - p[0] - q[0]) % P
    return x, (s * (p[0] - x) - p[1]) % P


def _mul(k: int, p: Point) -> Point:
    r: Point = None
    while k:
        if k & 1:
            r = _add(r, p)
        p = _add(p, p)
        k >>= 1
    return r


def private_key(seed: str) -> int:
    """A synthetic private scalar from a label. The same label is the same key, so a suite replays."""
    return int.from_bytes(hashlib.sha256(b"noema-bench-synthetic-agent-key:" + seed.encode()).digest(), "big") % (N - 1) + 1


def public_key(d: int) -> tuple[int, int]:
    point = _mul(d, G)
    assert point is not None
    return point


def _nonce(d: int, digest: bytes) -> int:
    k = int.from_bytes(hmac.new(d.to_bytes(32, "big"), digest, hashlib.sha256).digest(), "big") % (N - 1) + 1
    return k


def sign(d: int, message: bytes) -> bytes:
    """r||s, 32 bytes each, over SHA-256 of the message, with s at most N/2 (the core refuses a high s)."""
    digest = hashlib.sha256(message).digest()
    z = int.from_bytes(digest, "big")
    counter = 0
    while True:
        k = _nonce(d, digest + counter.to_bytes(4, "big"))
        point = _mul(k, G)
        assert point is not None
        r = point[0] % N
        s = pow(k, -1, N) * (z + r * d) % N
        if r and s:
            if s > N // 2:
                s = N - s
            return r.to_bytes(32, "big") + s.to_bytes(32, "big")
        counter += 1


def verify(pub: tuple[int, int], message: bytes, sig: bytes) -> bool:
    if len(sig) != 64:
        return False
    r, s = int.from_bytes(sig[:32], "big"), int.from_bytes(sig[32:], "big")
    if not (0 < r < N and 0 < s <= N // 2):
        return False
    z = int.from_bytes(hashlib.sha256(message).digest(), "big")
    w = pow(s, -1, N)
    point = _add(_mul(z * w % N, G), _mul(r * w % N, pub))
    return point is not None and point[0] % N == r
