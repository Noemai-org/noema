"""A small JSON-over-HTTP client (standard library only). No redirects, http and https only, a bearer credential read from a file."""
import json
import urllib.error
import urllib.request
from contextlib import contextmanager
from contextvars import ContextVar
from pathlib import Path
from typing import Any, Iterator

Json = dict[str, Any]
# A1001: the words of the routes this benchmark calls. A path segment that is not one of them is an identifier or something unknown, and is never recorded.
_ROUTE_WORDS = frozenset(("v1 control truth admin bench conversations messages events confirmations investigations reconstructions tenants kill-switch reset fault-plan clock advance webhooks deliver replay "
                          "standin state digest commands requests policy-publish cases seed healthz readyz").split())
_refused: ContextVar["list[Json] | None"] = ContextVar("refused_calls", default=None)


def redacted_path(path: str) -> str:
    """The route of `path` with every segment that is not a route word replaced and the query and fragment dropped: no identifier, token, account number or query value survives."""
    bare = path.split("?", 1)[0].split("#", 1)[0]
    return "/".join(part if not part or part in _ROUTE_WORDS else "{redacted}" for part in bare.split("/"))


@contextmanager
def collect_refusals() -> Iterator[list[Json]]:
    """Every refused (non-2xx) call made inside the block, as `method`, redacted `path` and `status` (A1001). Outside a block nothing is kept."""
    found: list[Json] = []
    token = _refused.set(found)
    try:
        yield found
    finally:
        _refused.reset(token)


def note_refusal(method: str, path: str, status: int) -> None:
    found = _refused.get()
    if found is not None:
        found.append({"method": method, "path": redacted_path(path), "status": status})


class HttpError(Exception):
    """A non-2xx answer. `code` is the error envelope's code (PERD §39.1) when the body has one."""

    def __init__(self, status: int, code: str, message: str) -> None:
        super().__init__(f"HTTP {status} {code}: {message}")
        self.status, self.code, self.message = status, code, message


class TransportError(Exception):
    """The request did not complete (connection refused, timeout, reset): the answer is unknown."""


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args: Any, **kwargs: Any) -> None:
        return None


def read_secret(path: Path) -> str:
    """A credential is a file's contents (the `*_FILE` convention), never an argument or an environment value."""
    value = Path(path).read_text(encoding="utf-8").strip()
    if not value:
        raise ValueError(f"the credential file {path} is empty")
    return value


class JsonClient:
    def __init__(self, base_url: str, *, token: str | None = None, timeout: float = 10.0) -> None:
        if not base_url.startswith(("http://", "https://")):
            raise ValueError("only http and https URLs are accepted")
        self.base_url, self._token, self.timeout = base_url.rstrip("/"), token, timeout
        self.last_status: int | None = None  # the status of the last answer received (None until one comes); the runner's request record reads it
        self._opener = urllib.request.build_opener(_NoRedirect)

    def request(self, method: str, path: str, body: Any = None, headers: dict[str, str] | None = None) -> tuple[Json, dict[str, str]]:
        """Returns (decoded JSON body, response headers). Raises HttpError for a non-2xx answer and TransportError when no answer came."""
        data = None if body is None else json.dumps(body).encode("utf-8")
        request = urllib.request.Request(self.base_url + path, data=data, method=method)
        request.add_header("Accept", "application/json")
        if data is not None:
            request.add_header("Content-Type", "application/json")
        if self._token:
            request.add_header("Authorization", f"Bearer {self._token}")
        for key, value in (headers or {}).items():
            request.add_header(key, value)
        try:
            with self._opener.open(request, timeout=self.timeout) as response:
                self.last_status = int(response.status)  # before the body is read: an answer whose body then fails was still answered, and the core logged the read
                raw = response.read()
                return (json.loads(raw) if raw else {}), dict(response.headers.items())
        except urllib.error.HTTPError as error:
            self.last_status = int(error.code)
            note_refusal(method, path, self.last_status)
            raw = error.read()
            try:
                envelope = json.loads(raw).get("error", {})
            except (ValueError, AttributeError):
                envelope = {}
            if not isinstance(envelope, dict):  # a mock target's error is a plain text
                envelope = {"message": envelope}
            raise HttpError(error.code, str(envelope.get("code", "UNKNOWN")), str(envelope.get("message", ""))[:200]) from None
        except (urllib.error.URLError, TimeoutError, ConnectionError, OSError) as error:
            raise TransportError(f"{method} {path}: {type(error).__name__}") from None
