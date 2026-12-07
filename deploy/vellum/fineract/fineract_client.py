"""A small Fineract REST client for the probe and the seed (ENV-22; A861). Standard library only (AGENT-14). It sends the tenant header and basic auth, returns (status, json) and never raises on an HTTP error status:
a probe records what Fineract answered. The password is never logged or returned. Synthetic data only."""
import base64
import json
import ssl
import urllib.error
import urllib.request


class FineractClient:
    def __init__(self, base_url: str, tenant: str, user: str, password: str, verify_tls: bool = True, timeout: float = 30.0) -> None:
        self.base = base_url.rstrip("/")
        self.tenant = tenant
        self._auth = "Basic " + base64.b64encode(f"{user}:{password}".encode()).decode()
        self.timeout = timeout
        self._ctx = None if verify_tls else ssl._create_unverified_context()  # noqa: S323 - local self-signed certificate of the vellum profile only

    def call(self, method: str, path: str, body: dict | None = None, idempotency_key: str | None = None) -> tuple[int, dict]:
        headers = {"Fineract-Platform-TenantId": self.tenant, "Authorization": self._auth, "Content-Type": "application/json", "Accept": "application/json"}
        if idempotency_key:
            headers["Idempotency-Key"] = idempotency_key
        data = None if body is None else json.dumps(body).encode()
        req = urllib.request.Request(self.base + path, data=data, method=method, headers=headers)
        try:
            with urllib.request.urlopen(req, timeout=self.timeout, context=self._ctx) as r:  # noqa: S310
                raw = r.read()
                return r.status, (json.loads(raw) if raw else {})
        except urllib.error.HTTPError as e:
            raw = e.read()
            try:
                return e.code, json.loads(raw) if raw else {}
            except ValueError:
                return e.code, {"raw": "non-json"}
