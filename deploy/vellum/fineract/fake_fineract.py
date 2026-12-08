"""A fake Fineract for the offline tests of the probe and the seed (ENV-22; AGENT-12 does not apply: this is a test double of an HTTP shape, never a failure mode). It keeps savings accounts, transactions and clients in memory
and answers only the routes of Apache Fineract 1.16.1 that the probe uses. Synthetic. Usage: imported by test_probe.py."""
import base64
import json
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse


# The request fields the pinned source accepts and requires (Apache Fineract 1.16.1: SavingsProductDataValidator; SavingsAccountConstant and SavingsAccountTransactionDataValidator). Any other field is a 400.
_PRODUCT = frozenset("""locale monthDayFormat name shortName description currencyCode digitsAfterDecimal inMultiplesOf nominalAnnualInterestRate interestCompoundingPeriodType interestPostingPeriodType
    interestCalculationType interestCalculationDaysInYearType accountingRule allowOverdraft enforceMinRequiredBalance withHoldTax isDormancyTrackingActive lockinPeriodFrequency lockinPeriodFrequencyType""".split())
_DEPOSIT = frozenset("locale dateFormat externalId transactionDate transactionAmount paymentTypeId note".split())
_HOLD = frozenset("transactionDate dateFormat locale transactionAmount externalId lienAllowed reasonForBlock".split())


def refusal(command: str, body: dict) -> str | None:
    """Why the pinned source answers 400 to this body, or None. `command` is "product", "deposit" or "holdAmount"."""
    allowed, required = {"product": (_PRODUCT, ["name", "shortName", "currencyCode", "accountingRule"]), "deposit": (_DEPOSIT, ["transactionDate", "transactionAmount", "paymentTypeId"]),
                         "holdAmount": (_HOLD, ["transactionDate", "transactionAmount", "reasonForBlock"])}[command]
    unknown = sorted(set(body) - allowed)
    if unknown:
        return "unsupported: " + ", ".join(unknown)
    if "lockinPeriodFrequency" in body:
        required = required + ["lockinPeriodFrequencyType"]
    missing = [k for k in required if body.get(k) in (None, "")]
    return "missing: " + ", ".join(missing) if missing else None


class _Server(ThreadingHTTPServer):
    request_queue_size = 64  # the race probe opens many connections at once


class FakeFineract:
    def __init__(self, expire_idempotency: bool = False, reject_deposits_with_key: bool = False, versioning: str = "none", error_on_replay: bool = False, refuse_second_undo: bool = False, refuse_hold_after_release: bool = False, forbid: dict | None = None) -> None:
        # versioning: "none" (no version field), "enforced" (a stale version is answered 409), "ignored" (a version is shown and any write is accepted).
        self.tx: dict[int, dict] = {}
        self.clients: dict[int, dict] = {1: {"id": 1, "emailAddress": "a@example.invalid", "mobileNo": "0000"}}
        self.keys: dict[str, tuple[int, dict]] = {}
        self.expire_idempotency = expire_idempotency
        self.reject_deposits_with_key = reject_deposits_with_key
        self.versioning = versioning
        if versioning != "none":
            self.clients[1]["version"] = 1
        self.next_id = 100
        self.error_on_replay = error_on_replay
        self.refuse_second_undo = refuse_second_undo
        self.forbid = forbid or {}
        self.refuse_hold_after_release = refuse_hold_after_release
        self.released = False
        self.role_permissions: dict[str, list[str]] = {}
        self.extra_grants: list[str] = []  # permissions the server holds beyond what was asked
        self._role_names: dict[str, str] = {}
        self.lock = threading.Lock()
        self.requests: list[tuple[str, str, dict]] = []
        self.keyed: list[tuple[str, bytes]] = []  # (Idempotency-Key, the request body as sent)
        outer = self

        class H(BaseHTTPRequestHandler):
            def log_message(self, *a) -> None:  # noqa: D401
                return

            def _send(self, code: int, body: dict) -> None:
                raw = json.dumps(body).encode()
                self.send_response(code)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(raw)))
                self.end_headers()
                self.wfile.write(raw)

            def _body(self) -> dict:
                n = int(self.headers.get("Content-Length") or 0)
                raw = self.rfile.read(n)
                if self.headers.get("Idempotency-Key"):
                    outer.keyed.append((self.headers["Idempotency-Key"], raw))
                return json.loads(raw or b"{}")

            def do_GET(self) -> None:  # noqa: N802
                outer.requests.append(("GET", self.path, dict(self.headers)))
                u = urlparse(self.path)
                parts = u.path.strip("/").split("/")
                if parts[:3] == ["fineract-provider", "api", "v1"]:
                    parts = parts[3:]
                if len(parts) == 4 and parts[0] == "savingsaccounts" and parts[2] == "transactions" and parts[3] == "external-id":
                    return self._send(404, {})
                if len(parts) == 5 and parts[2] == "transactions" and parts[3] == "external-id":
                    for t in outer.tx.values():
                        if t.get("externalId") == parts[4]:
                            return self._send(200, t)
                    return self._send(404, {"developerMessage": "not found"})
                if len(parts) == 3 and parts[0] == "roles" and parts[2] == "permissions":
                    granted = outer.role_permissions.get(outer._role_names.get(parts[1], ""), [])
                    return self._send(200, {"permissionUsageData": [{"code": c, "selected": True} for c in granted + outer.extra_grants] + [{"code": "ALL_FUNCTIONS", "selected": False}]})
                if parts[0] == "clients":
                    c = outer.clients.get(int(parts[1]))
                    return self._send(200 if c else 404, c or {})
                self._send(404, {})

            def _user(self) -> str:
                auth = (self.headers.get("Authorization") or "").removeprefix("Basic ")
                return base64.b64decode(auth).decode().split(":", 1)[0] if auth else ""

            def do_POST(self) -> None:  # noqa: N802
                with outer.lock:
                    self._post()

            def _post(self) -> None:
                body = self._body()
                outer.requests.append(("POST", self.path, dict(self.headers)))
                u = urlparse(self.path)
                q = parse_qs(u.query)
                parts = u.path.strip("/").split("/")
                if parts[:3] == ["fineract-provider", "api", "v1"]:
                    parts = parts[3:]
                if parts == ["roles"]:
                    outer.next_id += 1
                    outer._role_names[str(outer.next_id)] = body["name"]
                    return self._send(200, {"resourceId": outer.next_id})
                if parts == ["users"]:
                    return self._send(200, {"resourceId": 2})
                if (q.get("command") or [""])[0] in outer.forbid.get(self._user(), ()):
                    return self._send(403, {})
                key = self.headers.get("Idempotency-Key")
                if key and outer.reject_deposits_with_key:
                    return self._send(404, {})
                if key and key in outer.keys and not outer.expire_idempotency:
                    code, resp = outer.keys[key]
                    return self._send(500 if outer.error_on_replay else code, resp)
                cmd = (q.get("command") or [""])[0]
                if len(parts) == 3 and parts[2] == "transactions" and cmd in ("deposit", "holdAmount"):
                    why = refusal(cmd, body)
                    if cmd == "holdAmount" and outer.refuse_hold_after_release and outer.released:
                        why = "a hold dated before the release is refused (test double)"
                    if why:
                        return self._send(400, {"developerMessage": why})
                    outer.next_id += 1
                    t = {"resourceId": outer.next_id, "externalId": body.get("externalId"), "amount": body.get("transactionAmount"), "type": cmd, "reversed": False, "reference": body.get("note")}
                    outer.tx[outer.next_id] = t
                    resp = {"resourceId": outer.next_id, "savingsId": int(parts[1])}
                elif len(parts) == 4 and cmd in ("undo", "reverse", "releaseAmount"):
                    t = outer.tx.get(int(parts[3]))
                    if not t:
                        return self._send(404, {})
                    if t["reversed"] and outer.refuse_second_undo:
                        return self._send(403, {})
                    t["reversed"] = True
                    outer.released = outer.released or cmd == "releaseAmount"
                    resp = {"resourceId": t["resourceId"]}
                else:
                    return self._send(404, {})
                if key:
                    outer.keys[key] = (200, resp)
                self._send(200, resp)

            def do_PUT(self) -> None:  # noqa: N802
                body = self._body()
                outer.requests.append(("PUT", self.path, dict(self.headers)))
                parts = urlparse(self.path).path.strip("/").split("/")
                if parts[-1] == "permissions":
                    outer.role_permissions[outer._role_names[parts[-2]]] = sorted(k for k, v in body["permissions"].items() if v)
                    return self._send(200, {})
                c = outer.clients.get(int(parts[-1]))
                if not c:
                    return self._send(404, {})
                if outer.versioning == "enforced" and "version" in body and body["version"] != c["version"]:
                    return self._send(409, {"developerMessage": "stale"})
                c.update({k: v for k, v in body.items() if k in ("emailAddress", "mobileNo")})
                if outer.versioning != "none":
                    c["version"] += 1
                self._send(200, {"clientId": c["id"], "changes": body})

        self.server = _Server(("127.0.0.1", 0), H)
        self.url = f"http://127.0.0.1:{self.server.server_port}/fineract-provider/api"
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)

    def reads_of_roles(self) -> int:
        return sum(1 for m, p, _ in self.requests if m == "GET" and p.endswith("/permissions"))

    def __enter__(self) -> "FakeFineract":
        self.thread.start()
        return self

    def __exit__(self, *a) -> None:
        self.server.shutdown()
        self.server.server_close()
