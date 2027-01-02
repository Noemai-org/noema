"""One HTTP exchange with the exact bytes and header list a step built (BEN-39 P10). urllib folds repeated headers into one, and cases 27 and 2 need two
`Authorization` or two signature headers, so this sends through http.client, which writes every header given. Standard library only. Nothing of the
request or the answer is logged here; the caller keeps only what redact.py allows.

When no answer comes, `failure` says where the exchange stopped, the way P9's direct-write probe tells them apart (A1676): while connecting, before
anything was sent, `unresolved` (no name), `unreachable` (no route: EHOSTUNREACH or ENETUNREACH), `connect_timeout`, `connect_refused` (a TCP refusal:
the address answered) or `connect_error` (anything else, which shows neither a block nor a reach); after the request was sent, `answer_timeout` or
`answer_error` (a reset, a close, or an answer that is not HTTP)."""
import errno
import http.client
import socket
import ssl
import urllib.parse
from collections.abc import Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Protocol


@dataclass(frozen=True)
class Answer:
    status: int | None  # None: no answer (refused connection, reset, timeout)
    body: bytes
    failure: str | None = None  # where the exchange stopped when no answer came (one of FAILURES), never the error's text
    tool_error: bool | None = None  # through MCP only (M3): the tool result's isError, so whether the core answered an error; None over plain HTTP
    facade_refusal: str | None = None  # through MCP only (M3): the kind of refusal the MCP facade gave in its own words; nothing reached the core


FAILURES = ("unresolved", "unreachable", "connect_timeout", "connect_refused", "connect_error", "answer_timeout", "answer_error")


def connect_failure(error: OSError) -> str:
    """Where a failure while connecting leaves the exchange. Only no route and a timeout show a block; a TCP refusal shows a reach (A1676)."""
    if isinstance(error, socket.gaierror):
        return "unresolved"
    if isinstance(error, TimeoutError):
        return "connect_timeout"
    if isinstance(error, ConnectionRefusedError):
        return "connect_refused"
    if error.errno in (errno.EHOSTUNREACH, errno.ENETUNREACH):
        return "unreachable"
    return "connect_error"


class Transport(Protocol):
    def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer: ...


def mtls_context(client_cert_file: Path, client_key_file: Path, ca_file: Path) -> ssl.SSLContext:
    """The client side of mutual TLS to the MCP facade (M3; SR's condition (1) on noema#1595, the Architect's ruling of 22 Dec 2026 under A1743): TLS 1.2
    or later, the facade's certificate checked against the given CA only (never the system's roots) and its host name, and the client certificate presented.
    Every file is named by the operator; a file that cannot be read or used is refused, naming its role, never its contents."""
    for role, path in (("client certificate", client_cert_file), ("client key", client_key_file), ("CA", ca_file)):
        if not Path(path).is_file():
            raise ValueError(f"the MCP {role} file cannot be read")
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)  # verify_mode CERT_REQUIRED and check_hostname on, with no CA loaded
    ctx.minimum_version = ssl.TLSVersion.TLSv1_2  # the floor of the core's and the facade's mTLS listeners
    try:
        ctx.load_verify_locations(cafile=str(ca_file))
    except (OSError, ssl.SSLError) as error:
        raise ValueError("the MCP CA file cannot be read as a certificate") from error
    try:
        ctx.load_cert_chain(str(client_cert_file), str(client_key_file))
    except (OSError, ssl.SSLError) as error:
        raise ValueError("the MCP client certificate and client key files cannot be read as a certificate and its key") from error
    return ctx


class HttpTransport:
    """One exchange per send. With `context` (mtls_context), https uses it and plain http is refused: a client certificate never goes in clear and a
    transport meant for an mTLS listener never falls back to http."""

    def __init__(self, timeout_s: float, context: ssl.SSLContext | None = None) -> None:
        self.timeout_s, self.context = timeout_s, context

    def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        u = urllib.parse.urlsplit(url)
        if u.scheme not in ("http", "https") or not u.hostname:
            raise ValueError("only http and https URLs are accepted")
        if self.context is not None and u.scheme != "https":
            raise ValueError("a transport with a TLS context sends over https only")
        conn: http.client.HTTPConnection
        if u.scheme == "https":
            conn = http.client.HTTPSConnection(u.hostname, u.port, timeout=self.timeout_s)
        else:
            conn = http.client.HTTPConnection(u.hostname, u.port, timeout=self.timeout_s)
        target = (u.path or "/") + (f"?{u.query}" if u.query else "")
        try:
            http.client.HTTPConnection.connect(conn)  # TCP only, so a refusal or a timeout here is known to come before anything was sent
        except OSError as error:
            conn.close()
            return Answer(None, b"", connect_failure(error))
        try:
            if isinstance(conn, http.client.HTTPSConnection):
                conn.sock = (self.context or ssl.create_default_context()).wrap_socket(conn.sock, server_hostname=u.hostname)
        except OSError:  # the address was reached at TCP and the handshake failed: neither a block nor a reach of the endpoint
            conn.close()
            return Answer(None, b"", "connect_error")
        try:
            conn.putrequest(method, target, skip_accept_encoding=True)
            for name, value in headers:
                conn.putheader(name, value)
            if body or method in ("POST", "PUT"):
                conn.putheader("Content-Length", str(len(body)))
            conn.endheaders(body if body else None)
            resp = conn.getresponse()
            return Answer(resp.status, resp.read())
        except TimeoutError:
            return Answer(None, b"", "answer_timeout")
        except (OSError, http.client.HTTPException):
            return Answer(None, b"", "answer_error")
        finally:
            conn.close()
