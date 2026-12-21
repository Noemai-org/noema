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


class HttpTransport:
    def __init__(self, timeout_s: float) -> None:
        self.timeout_s = timeout_s

    def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        u = urllib.parse.urlsplit(url)
        if u.scheme not in ("http", "https") or not u.hostname:
            raise ValueError("only http and https URLs are accepted")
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
                conn.sock = ssl.create_default_context().wrap_socket(conn.sock, server_hostname=u.hostname)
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
