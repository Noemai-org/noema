"""ING-driver (A2294): the driver's HTTP transport, standard library only. It sends the signed bytes and headers as given and returns the status and the JSON body (None when the body is not JSON, e.g. a
proxy's page). A connection error (and a refused redirect) propagates: a request that did not complete is the caller's to count as lost, never a pass. No retry here (AGENT-08). SYNTHETIC; the base URL is the operator's."""
import json
import urllib.error
import urllib.request
from typing import Any

from benchmark.agent_requests.driver import Reply
from benchmark.agent_requests.signing import SignedRequest


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    """A redirect is refused: urllib would resend the request, and its Authorization header, to wherever the reply points (SR2 on noema#1920)."""

    def redirect_request(self, req: urllib.request.Request, fp: Any, code: int, msg: str, headers: Any, newurl: str) -> None:
        raise urllib.error.URLError(f"redirect refused ({code})")


class HttpTransport:
    def __init__(self, base_url: str, *, timeout_s: float) -> None:
        if timeout_s <= 0:
            raise ValueError("a request needs a timeout (a context deadline on every call)")
        self.base, self.timeout_s = base_url.rstrip("/"), timeout_s
        self._opener = urllib.request.build_opener(_NoRedirect)

    def __call__(self, request: SignedRequest) -> Reply:
        http = urllib.request.Request(self.base + request.path, data=request.body if request.method == "POST" else None, headers=request.headers, method=request.method)
        try:
            with self._opener.open(http, timeout=self.timeout_s) as response:  # noqa: S310 (the operator's own base URL)
                status, raw = response.status, response.read()
        except urllib.error.HTTPError as error:
            status, raw = error.code, error.read()
        try:
            body = json.loads(raw)
        except ValueError:
            return Reply(status, None)
        return Reply(status, body if isinstance(body, dict) else None)
