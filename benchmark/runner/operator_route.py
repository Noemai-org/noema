"""BEN-42 (EXE-18; REQ-TRU-010, REQ-SEC-001, REQ-SEC-006; INV-12; A1891, A2021): the client of the operator route that opens a handoff, `POST /v1/ops/tenants/{tenant}/handoffs/{handoff_ref}/open` of `cmd/ops`.

The route wants the operator listener's client certificate and, for each opening, a fresh operator token of the person, made for that tenant and that handoff and used once. This client holds neither a signing key nor a
token: the token comes from a program the operator names, which is asked for each opening as `<program> -action=handoff.open -tenant=<tenant> -handoff=<ref>` and prints one token. Every setting is required and has
no default. One call is one request: nothing is retried, followed or cached. An error never carries a token, a body or a path. SYNTHETIC."""
import argparse
import http.client
import json
import os
import re
import ssl
import subprocess
import urllib.parse
from pathlib import Path
from typing import Any

from .handoffs import NotOpened, RouteNotAvailable

SETTINGS = ("--ops-url", "--ops-ca", "--operator-cert", "--operator-key", "--operator-token-program", "--operator-timeout-s")
# The refusals the route states (services/core/cmd/ops/opslistener/README.md). Any other word in an answer is not repeated.
CODES = frozenset(("TOKEN_NOT_FOR_REQUEST", "NOT_PERMITTED", "TOKEN_REPLAYED", "HANDOFF_IN_SHADOW", "HANDOFF_NOT_OPENABLE", "bad_request", "not_authenticated", "not_found", "internal"))
_TENANT = re.compile(r"ten_[0-9A-Za-z]{2,32}")
_REF = re.compile(r"hof_[0-9A-Za-z]{2,32}")
_TOKEN = re.compile(r"[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+")


def add_arguments(p: argparse.ArgumentParser) -> None:
    p.add_argument("--open-handoffs", action="store_true", help=f"BEN-42: open a governed ESCALATE's handoff through the operator route handoff.open; needs {', '.join(SETTINGS)}, and does not run without them")
    p.add_argument("--ops-url", help="the operator listener, https://host:port")
    p.add_argument("--ops-ca", type=Path, help="the CA of the operator listener's certificate, a file; no other CA is trusted")
    p.add_argument("--operator-cert", type=Path, help="the operator's client certificate, a file")
    p.add_argument("--operator-key", type=Path, help="the client certificate's private key, a file")
    p.add_argument("--operator-token-program", type=Path, help="the program that prints one fresh operator token for -action, -tenant and -handoff")
    p.add_argument("--operator-timeout-s", type=float, help="the longest wait, in seconds, for the token program and for each step of the call")


def _refusal(raw: bytes) -> str:
    """The route's own word for a refusal, or nothing: only a word of the closed set is repeated."""
    try:
        body = json.loads(raw)
    except ValueError:
        return ""
    word = body.get("code", body.get("error")) if isinstance(body, dict) else None
    return f" {word}" if isinstance(word, str) and word in CODES else ""


class OperatorRoute:
    def __init__(self, host: str, port: int | None, tls: ssl.SSLContext, program: Path, timeout_s: float) -> None:
        self.host, self.port, self.tls, self.program, self.timeout_s = host, port, tls, program, timeout_s

    def _token(self, tenant_id: str, handoff_ref: str) -> str:
        argv = [str(self.program), "-action=handoff.open", f"-tenant={tenant_id}", f"-handoff={handoff_ref}"]
        try:
            done = subprocess.run(argv, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=self.timeout_s, env={"PATH": os.defpath}, check=False)
        except subprocess.TimeoutExpired:
            raise NotOpened("the token program did not answer in time") from None
        except (OSError, ValueError) as error:
            raise NotOpened(f"the token program could not run: {error.__class__.__name__}") from None
        token = done.stdout.strip()
        if done.returncode != 0 or not _TOKEN.fullmatch(token):
            raise NotOpened(f"the token program gave no token (exit {done.returncode})")
        return token

    def _post(self, path: str, token: str) -> tuple[int, bytes]:
        conn = http.client.HTTPSConnection(self.host, self.port, timeout=self.timeout_s, context=self.tls)
        try:
            try:
                conn.connect()
            except OSError as error:
                raise NotOpened(f"the route could not be reached: {error.__class__.__name__}") from None
            conn.request("POST", path, headers={"Authorization": f"Bearer {token}", "Content-Length": "0"})
            answer = conn.getresponse()
            return answer.status, answer.read()
        except (OSError, http.client.HTTPException) as error:
            raise NotOpened(f"no answer from the route: {error.__class__.__name__}; it is not known whether the handoff was opened") from None
        finally:
            conn.close()

    def open(self, tenant_id: str, handoff_ref: str) -> str:
        """Returns only for an answer that says the handoff is opened, by this call or an earlier one, and then the reference it is known by (A2037): who opened it and when is the Record's to say."""
        if not _TENANT.fullmatch(tenant_id) or not _REF.fullmatch(handoff_ref):
            raise NotOpened("the tenant or the handoff reference is not in the form the route takes")
        status, raw = self._post(f"/v1/ops/tenants/{tenant_id}/handoffs/{handoff_ref}/open", self._token(tenant_id, handoff_ref))
        if status != 200:
            raise NotOpened(f"the route answered {status}{_refusal(raw)}")
        try:
            body: Any = json.loads(raw)
        except ValueError:
            body = None
        stands = body.get("handoff_ref") if isinstance(body, dict) else None
        if not isinstance(body, dict) or body.get("handoff") != "opened" or not isinstance(stands, str) or not _REF.fullmatch(stands):
            raise NotOpened("the route's answer does not say that the handoff is opened")
        return stands


def _address(url: str) -> tuple[str, int | None]:
    try:
        u = urllib.parse.urlsplit(url)
        host, port = u.hostname, u.port
    except ValueError:
        host, port, u = None, None, urllib.parse.urlsplit("")
    if u.scheme != "https" or not host or u.username is not None or u.path not in ("", "/") or u.query or u.fragment:
        raise RouteNotAvailable("--ops-url is not https://host:port")
    return host, port


def opener(args: argparse.Namespace) -> OperatorRoute:
    """The operator of a run, from its settings. Raises RouteNotAvailable, naming the setting and never its value, when one is missing or cannot be used: the run then does not start."""
    given = [getattr(args, s[2:].replace("-", "_")) for s in SETTINGS]
    if missing := [s for s, v in zip(SETTINGS, given, strict=True) if v is None or v == ""]:
        raise RouteNotAvailable(f"--open-handoffs needs {', '.join(missing)}: required, with no default")
    host, port = _address(args.ops_url)
    if not 0 < args.operator_timeout_s < float("inf"):
        raise RouteNotAvailable("--operator-timeout-s is not a number of seconds above 0")
    if not args.operator_token_program.is_file() or not os.access(args.operator_token_program, os.X_OK):
        raise RouteNotAvailable("--operator-token-program is not a program")
    try:
        tls = ssl.create_default_context(ssl.Purpose.SERVER_AUTH, cafile=str(args.ops_ca))
    except (OSError, ValueError):
        raise RouteNotAvailable("--ops-ca is not a readable CA certificate") from None
    try:
        tls.load_cert_chain(str(args.operator_cert), str(args.operator_key), password="")  # an encrypted key is refused, never asked about on the terminal
    except (OSError, ValueError):
        raise RouteNotAvailable("--operator-cert and --operator-key are not a certificate and its private key") from None
    return OperatorRoute(host, port, tls, args.operator_token_program, args.operator_timeout_s)
