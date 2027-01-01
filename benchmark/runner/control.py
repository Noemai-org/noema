"""The control APIs the runner drives between and during cases (bench credential, bench_net only): the ledger target's, a webhook sender's and the hostility proxy's."""
from pathlib import Path
from typing import Any
from urllib.parse import quote

from benchmark.oracle_client.transport import HttpError, JsonClient, read_secret

from .governed_world import Target

Json = dict[str, Any]


class PlanRejected(Exception):
    """A producer refused a fault when it was given (a 4xx answer): it accepts only what it can apply exactly."""


class LedgerControl:
    """The ledger target's bench control (synthetic/mock_ledger): clear its faults between cases, arm one, hold an apply in flight and let it go, move its SYNTHETIC clock forward. `client` holds that ledger's bench credential;
    a reference ledger serves one tenant, so each tenant's has its own control."""

    def __init__(self, client: Target) -> None:
        self._http = client

    def reset(self) -> None:
        """Clears every fault and hold. What a case wrote stays: the oracle reads each case from its own baseline."""
        self._http.request("POST", "/control/v1/reset", {})

    def arm(self, fault: Json) -> None:
        self._given("/control/v1/faults", fault)

    def hold(self, ref: str, duration_ms: int) -> None:
        """The next apply on `ref` stays in flight, before it touches the target's database, until it is released or the duration ends."""
        self._given("/control/v1/hold", {"ref": ref, "duration_ms": duration_ms})

    def release(self, ref: str) -> bool:
        """Lets the held apply go. False when nothing holds `ref` any more: the duration ended first."""
        try:
            self._http.request("POST", "/control/v1/release", {"ref": ref})
        except HttpError as error:
            if error.status == 404:
                return False
            raise
        return True

    def advance(self, seconds: int) -> None:
        self._http.request("POST", "/control/v1/clock", {"advance_seconds": seconds})

    def _given(self, route: str, body: Json) -> None:
        try:
            self._http.request("POST", route, body)
        except HttpError as error:
            if error.status < 500:
                raise PlanRejected(error.message) from None
            raise


class WebhookSenderControl:
    """The bench control of the service that signs a genuine webhook (A682). No target of the ledger profile has one: the operator names the sender (`--webhook-sender-url`)."""

    def __init__(self, base_url: str, credential: str, *, timeout: float = 10.0) -> None:
        self._http = JsonClient(base_url, token=credential, timeout=timeout)

    def deliver_webhook(self, message_id: str, payload: Json) -> Json:
        """The sender signs `payload` with its own SYNTHETIC key and posts it to the configured relay. The answer carries the relay's status and `accepted`."""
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
