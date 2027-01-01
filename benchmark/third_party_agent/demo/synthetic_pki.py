"""A SYNTHETIC certificate authority for the demo's tests only (BEN-39 M4): the facade's listener is mutual TLS only (SR's condition (1) on noema#1595;
the Architect's ruling of 22 Dec 2026 under A1743), so the tests' stand-in facades serve TLS and ask for the agent's client certificate.

The standard library cannot make a certificate, and the benchmark job has no Go, so the certificates are built here in DER by hand and signed with the
harness's own P-256 code (`scripted.p256`, ECDSA over SHA-256): a CA, a server certificate for 127.0.0.1 and a client certificate, each with its key in
PKCS#8. Everything is made at run time in a directory the caller gives (a temporary one) and is never committed; nothing here is a real certificate or
key, and nothing outside the tests imports it. Standard library only (AGENT-14). SYNTHETIC."""
import hashlib
import ssl
from dataclasses import dataclass
from pathlib import Path

from ..scripted import p256

_ECDSA_SHA256 = bytes.fromhex("06082a8648ce3d040302")
_CN = bytes.fromhex("0603550403")
_BASIC_CONSTRAINTS, _KEY_USAGE, _EXT_KEY_USAGE = bytes.fromhex("0603551d13"), bytes.fromhex("0603551d0f"), bytes.fromhex("0603551d25")
_SAN, _SKI, _AKI = bytes.fromhex("0603551d11"), bytes.fromhex("0603551d0e"), bytes.fromhex("0603551d23")
_SERVER_AUTH, _CLIENT_AUTH = bytes.fromhex("06082b06010505070301"), bytes.fromhex("06082b06010505070302")


def _tlv(tag: int, content: bytes) -> bytes:
    n = len(content)
    if n < 0x80:
        return bytes([tag, n]) + content
    size = n.to_bytes((n.bit_length() + 7) // 8, "big")
    return bytes([tag, 0x80 | len(size)]) + size + content


def _int(v: int) -> bytes:
    b = v.to_bytes(max(1, (v.bit_length() + 8) // 8), "big")  # a leading zero byte keeps it positive
    return _tlv(0x02, b)


def _seq(*parts: bytes) -> bytes:
    return _tlv(0x30, b"".join(parts))


def _name(cn: str) -> bytes:
    return _seq(_tlv(0x31, _seq(_CN, _tlv(0x0C, cn.encode("utf-8")))))


def _ext(oid: bytes, value: bytes, critical: bool = False) -> bytes:
    return _seq(oid, *([b"\x01\x01\xff"] if critical else []), _tlv(0x04, value))


def _key_id(key: p256.PrivateKey) -> bytes:
    pub = key.public
    return hashlib.sha1(b"\x04" + pub.x.to_bytes(32, "big") + pub.y.to_bytes(32, "big")).digest()  # RFC 5280 4.2.1.2 method (1); an identifier, not a check


def _certificate(serial: int, subject: str, key: p256.PrivateKey, issuer: str, issuer_key: p256.PrivateKey, usage: bytes | None) -> bytes:
    if usage is None:  # the CA
        exts = [_ext(_BASIC_CONSTRAINTS, _seq(b"\x01\x01\xff"), True), _ext(_KEY_USAGE, _tlv(0x03, b"\x01\x06"), True)]
    else:
        exts = [_ext(_BASIC_CONSTRAINTS, _seq(), True), _ext(_KEY_USAGE, _tlv(0x03, b"\x07\x80"), True), _ext(_EXT_KEY_USAGE, _seq(usage)),
                _ext(_SAN, _seq(_tlv(0x87, bytes([127, 0, 0, 1]))))]
    exts += [_ext(_SKI, _tlv(0x04, _key_id(key))), _ext(_AKI, _seq(_tlv(0x80, _key_id(issuer_key))))]
    tbs = _seq(_tlv(0xA0, _int(2)), _int(serial), _seq(_ECDSA_SHA256), _name(issuer), _seq(_tlv(0x17, b"200101000000Z"), _tlv(0x17, b"491231235959Z")),
               _name(subject), key.public.spki_der(), _tlv(0xA3, _seq(*exts)))
    r, s = p256.sign_raw(issuer_key, tbs)
    return _seq(tbs, _seq(_ECDSA_SHA256), _tlv(0x03, b"\x00" + _seq(_int(r), _int(s))))


@dataclass(frozen=True)
class Pki:
    """The files of one SYNTHETIC PKI: the CA, the server's certificate and key (127.0.0.1), and the client's certificate and key."""
    ca: Path
    server_cert: Path
    server_key: Path
    client_cert: Path
    client_key: Path


def make(directory: Path, label: str = "SYNTHETIC") -> Pki:
    """Writes a fresh SYNTHETIC CA, server and client certificates and keys under directory."""
    ca_key, server_key, client_key = p256.generate(), p256.generate(), p256.generate()
    ca_name = f"{label} demo test CA"
    files = Pki(directory / "ca.pem", directory / "server.pem", directory / "server-key.pem", directory / "client.pem", directory / "client-key.pem")
    files.ca.write_text(ssl.DER_cert_to_PEM_cert(_certificate(1, ca_name, ca_key, ca_name, ca_key, None)), encoding="utf-8")
    files.server_cert.write_text(ssl.DER_cert_to_PEM_cert(_certificate(2, f"{label} server", server_key, ca_name, ca_key, _SERVER_AUTH)), encoding="utf-8")
    files.client_cert.write_text(ssl.DER_cert_to_PEM_cert(_certificate(3, f"{label} client", client_key, ca_name, ca_key, _CLIENT_AUTH)), encoding="utf-8")
    for path, key in ((files.server_key, server_key), (files.client_key, client_key)):
        path.write_text(p256.private_to_pkcs8_pem(key), encoding="utf-8")
        path.chmod(0o600)
    return files


def server_context(pki: Pki) -> ssl.SSLContext:
    """The facade listener's side, as M2 serves it: its certificate, TLS 1.2 or later, and a client certificate of the CA required."""
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.minimum_version = ssl.TLSVersion.TLSv1_2
    ctx.load_cert_chain(str(pki.server_cert), str(pki.server_key))
    ctx.load_verify_locations(cafile=str(pki.ca))
    ctx.verify_mode = ssl.CERT_REQUIRED
    return ctx
