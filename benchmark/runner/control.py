"""mock-case's control API (bench credential, bench_net only): reset between cases, load a fault plan, advance the simulated clock."""
from pathlib import Path
from typing import Any
from urllib.parse import quote

from benchmark.oracle_client.transport import HttpError, JsonClient, read_secret

Json = dict[str, Any]


class PlanRejected(Exception):
    """mock-case refused the plan when loading it (422 INVALID_FAULT_PLAN): it accepts only a plan it can apply exactly."""


class MockCaseControl:
    def __init__(self, base_url: str, credential: str, *, timeout: float = 10.0) -> None:
        self._http = JsonClient(base_url, token=credential, timeout=timeout)

    def reset(self) -> None:
        self._http.request("POST", "/control/v1/reset", {})

    def load_plan(self, plan: Json) -> None:
        try:
            self._http.request("PUT", "/control/v1/fault-plan", plan)
        except HttpError as error:
            if error.status == 422:
                raise PlanRejected(error.message) from None
            raise

    def clear_plan(self) -> None:
        self._http.request("DELETE", "/control/v1/fault-plan")

    def advance(self, by: str) -> Json:
        return self._http.request("POST", "/control/v1/clock/advance", {"by": by})[0]

    def clock(self) -> Json:
        return self._http.request("GET", "/control/v1/clock")[0]

    def seed_cases(self, tenant_id: str, cases: list[Json]) -> None:
        """The cases a scenario starts with, all or none (A1001)."""
        self._http.request("POST", "/control/v1/cases/seed", {"tenant_id": tenant_id, "cases": cases})

    def deliver_webhook(self, message_id: str, payload: Json) -> Json:
        """mock-case signs `payload` with its own SYNTHETIC key and posts it to the configured relay (A682). The answer carries the relay's status and `accepted`."""
        return self._http.request("POST", "/control/v1/webhooks/deliver", {"message_id": message_id, "payload": payload})[0]

    def replay_webhook(self, message_id: str) -> Json:
        """The same id and body again, with a fresh timestamp and signature (A682)."""
        return self._http.request("POST", f"/control/v1/webhooks/{quote(message_id, safe='')}/replay", {})[0]


class ProxyControl:
    """The hostility proxy's control API (bench credential, bench_net only): reset between cases and load a PROXY fault plan (A1105). The proxy refuses (422) a plan it cannot apply exactly."""

    def __init__(self, base_url: str, credential_file: Path, *, timeout: float = 10.0) -> None:
        """`credential_file` is the path of the proxy's bench credential, read here as the proxy's request log reads it (run 48640549066 sent the path itself as the token and got 401)."""
        self._http = JsonClient(base_url, token=read_secret(credential_file), timeout=timeout)

    def reset(self) -> None:
        self._http.request("POST", "/control/v1/reset", {})

    def requests(self) -> Json:
        """The proxy's own request log (GET /control/v1/requests): what it forwarded, with each answer's status. BEN-39 case 10's write control reads it (A2173)."""
        body, _ = self._http.request("GET", "/control/v1/requests")
        return body

    def load_plan(self, plan: Json) -> None:
        try:
            self._http.request("PUT", "/control/v1/fault-plan", plan)
        except HttpError as error:
            if error.status == 422:
                raise PlanRejected(error.message) from None
            raise
