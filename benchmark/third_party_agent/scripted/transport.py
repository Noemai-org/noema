"""One HTTP exchange with the exact bytes and header list a step built (BEN-39 P10). urllib folds repeated headers into one, and cases 27 and 2 need two
`Authorization` or two signature headers, so this sends through http.client, which writes every header given. Standard library only. Nothing of the
request or the answer is logged here; the caller keeps only what redact.py allows."""
import http.client
import urllib.parse
from collections.abc import Sequence
from dataclasses import dataclass
from typing import Protocol


@dataclass(frozen=True)
class Answer:
    status: int | None  # None: no answer (refused connection, reset, timeout)
    body: bytes
    failure: str | None = None  # the exception's class name when no answer came, never its text
    tool_error: bool | None = None  # through MCP only (M3): the tool result's isError, so whether the core answered an error; None over plain HTTP
    facade_refusal: str | None = None  # through MCP only (M3): the kind of refusal the MCP facade gave in its own words; nothing reached the core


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
            conn.putrequest(method, target, skip_accept_encoding=True)
            for name, value in headers:
                conn.putheader(name, value)
            if body or method in ("POST", "PUT"):
                conn.putheader("Content-Length", str(len(body)))
            conn.endheaders(body if body else None)
            resp = conn.getresponse()
            return Answer(resp.status, resp.read())
        except (OSError, http.client.HTTPException) as error:
            return Answer(None, b"", type(error).__name__)
        finally:
            conn.close()
