"""The public API client (PERD §39.2, plus the §39.4 reconstruction read and kill switch): what a partner app calls, and nothing else (REQ-BEN-002 step 3)."""
import json
import time
import urllib.error
import urllib.request
from dataclasses import dataclass
from typing import Any, Callable

from benchmark.oracle_client.transport import HttpError, JsonClient, TransportError, note_refusal
from benchmark.runner.request_log import RequestRecorder

Json = dict[str, Any]
# GET /v1/investigations/{id} answers one of the six public stages of investigation-response.v1 (A187, A1261), never an internal state. Two move on their own; the others wait for a
# person or have ended. `unavailable` also covers ESCALATING, which is still running: wait_settled leaves that one to the caller's check.
IN_FLIGHT = frozenset({"understanding", "working"})
ASKS = "needs_input"


class NotSettled(Exception):
    pass


@dataclass(frozen=True)
class Conversation:
    investigation_id: str
    conversation_ref: str
    state: str
    correlation_id: str


def _named(template: str, path: str) -> str | None:
    """The correlation id a reconstruction read names (A1448): the last part of its concrete path; no other route names one the core logs."""
    return path.rsplit("/", 1)[-1] if template == "/v1/reconstructions/{correlation_id}" else None


class PublicApi:
    def __init__(self, base_url: str, *, timeout: float = 10.0, recorder: RequestRecorder | None = None) -> None:
        self.base_url, self.timeout, self.recorder = base_url.rstrip("/"), timeout, recorder
        self.unanswered: dict[str, int] = {}  # route template -> requests that got no answer (a timeout, a reset): the core may have served them, so a RECORD_ACCESSED mismatch can be read against this

    def _client(self, token: str) -> JsonClient:
        return JsonClient(self.base_url, token=token, timeout=self.timeout)

    def _call(self, token: str, method: str, template: str, path: str, body: Any = None, headers: dict[str, str] | None = None) -> tuple[Json, dict[str, str]]:
        """One request. With a recorder, the route TEMPLATE and the status of the answer (a refusal's too) are recorded; nothing else of the request or the answer is."""
        client = self._client(token)
        try:
            return client.request(method, path, body, headers)
        except HttpError as error:
            if self.recorder is not None:
                self.recorder.record(method, template, error.status, correlation_id=_named(template, path))
            raise
        except TransportError:
            self.unanswered[template] = self.unanswered.get(template, 0) + 1
            raise
        finally:
            if self.recorder is not None and client.last_status is not None and client.last_status < 300:
                self.recorder.record(method, template, client.last_status, correlation_id=_named(template, path))

    def start(self, token: str, request_id: str, text: str, locale_hint: str | None = None, pack_ref: str | None = None) -> Conversation:
        body: Json = {"request_id": request_id, "channel": "text", "text": text}
        if locale_hint:
            body["locale_hint"] = locale_hint
        if pack_ref:
            body["pack_ref"] = pack_ref  # the pack the case names (A1361): a tenant bound to two packs reads the request with this one
        data, headers = self._call(token, "POST", "/v1/conversations", "/v1/conversations", body)
        # The answer's own `correlation_id` is the investigation's (A234; the Record's events are under it); the header is the request's, a different id (inputgateway/handler.go: "the investigation's correlation, which the
        # success body reports, is another thing"). The header stays the fallback for a body that has none.
        correlation = str(data.get("correlation_id") or "") or {k.lower(): v for k, v in headers.items()}.get("noema-correlation-id", "")
        return Conversation(data["investigation_id"], data["conversation_ref"], data["state"], correlation)

    def message(self, token: str, conversation_ref: str, request_id: str, *, text: str | None = None, option_id: str | None = None,
                clarification_id: str | None = None) -> str:
        body: Json = {"request_id": request_id}
        for key, value in (("text", text), ("option_id", option_id), ("clarification_id", clarification_id)):
            if value is not None:
                body[key] = value
        data = self._call(token, "POST", "/v1/conversations/{conversation_ref}/messages", f"/v1/conversations/{conversation_ref}/messages", body)[0]
        named = [data.get(k) for k in ("investigation_id", "conversation_ref", "state", "correlation_id")]
        self.continued = Conversation(*map(str, named)) if all(named) else None  # the investigation this message runs in, when the answer names one (conversation-response.v1); else it goes on in the first
        return str(data["state"])

    def confirm(self, token: str, confirmation_request_id: str, request_id: str, response: str, approval: str | None = None) -> str:
        """confirmation-answer.v1 names the confirmation request it answers (the path's own id; the core refuses any other as a wrong request), so `request_id`, a client request ID, is not sent (A1573). `approval` is the token of
        the approver's own channel (TRU-15); only this route is ever sent it."""
        body = {"request_id": confirmation_request_id, "response": response}
        return str(self._call(token, "POST", "/v1/confirmations/{confirmation_request_id}", f"/v1/confirmations/{confirmation_request_id}", body,
                              {"X-Noema-Approval-Token": approval} if approval else None)[0]["state"])

    def packet(self, token: str, confirmation_request_id: str) -> Json:
        """The approval packet the approver reads before answering (GET /v1/confirmations/{id}/packet, A900)."""
        return self._call(token, "GET", "/v1/confirmations/{confirmation_request_id}/packet", f"/v1/confirmations/{confirmation_request_id}/packet")[0]

    def investigation(self, token: str, investigation_id: str) -> Json:
        return self._call(token, "GET", "/v1/investigations/{investigation_id}", f"/v1/investigations/{investigation_id}")[0]

    def wait_settled(self, token: str, investigation_id: str, *, timeout_s: float, poll_s: float, sleep: Callable[[float], None] = time.sleep,
                     now: Callable[[], float] = time.monotonic, record_settled: Callable[[], bool] | None = None,
                     waiting: Callable[[], bool] | None = None, answered: Callable[[], bool] | None = None) -> str:
        """Poll the investigation until its stage is at rest. A wait that outlasts `timeout_s` is NotSettled, never a guess. With `record_settled`, a stage that is not in flight is at rest only once
        that check says so (A1261, A1293: an escalation's plan can still be running while the stage reads `unavailable` or `answered`); the same timeout bounds it. With `waiting`, a stage in flight is
        at rest too while that check says that only news can end it. With `answered`, the stage that asks the person is not at rest while that check says that the person has answered."""
        started = now()
        while True:
            state = str(self.investigation(token, investigation_id)["state"])
            if state not in IN_FLIGHT and not (state == ASKS and answered is not None and answered()) and (record_settled is None or record_settled()):
                return state
            if state in IN_FLIGHT and waiting is not None and waiting():
                return state
            if now() - started >= timeout_s:
                raise NotSettled(f"still {state} after {timeout_s:g}s")
            sleep(poll_s)

    def events(self, token: str, conversation_ref: str, *, timeout_s: float) -> list[tuple[str, Json]]:
        """Read the server-sent events of a conversation until the stream ends or `timeout_s` passes. Returns (event name, data)."""
        request = urllib.request.Request(f"{self.base_url}/v1/conversations/{conversation_ref}/events", headers={"Accept": "text/event-stream",
                                                                                                                  "Authorization": f"Bearer {token}"})
        found: list[tuple[str, Json]] = []
        name, data = "message", []  # type: str, list[str]
        started = time.monotonic()
        try:
            with urllib.request.urlopen(request, timeout=timeout_s) as response:
                for raw in response:
                    if time.monotonic() - started >= timeout_s:
                        break  # the socket timeout bounds one silence, not the stream: a stream that keeps sending is cut at the wall-clock bound the docstring promises
                    line = raw.decode("utf-8").rstrip("\r\n")
                    if line.startswith("event:"):
                        name = line[6:].strip()
                    elif line.startswith("data:"):
                        data.append(line[5:].strip())
                    elif not line and data:
                        found.append((name, json.loads("\n".join(data))))
                        name, data = "message", []
        except (urllib.error.URLError, TimeoutError, ConnectionError, OSError) as error:
            if isinstance(error, urllib.error.HTTPError):
                note_refusal("GET", f"/v1/conversations/{conversation_ref}/events", int(error.code))
            if not found:
                raise TransportError(f"GET events: {type(error).__name__}") from None
        return found

    @staticmethod
    def confirmation_id(events: list[tuple[str, Json]]) -> str | None:
        for name, data in events:
            if name != "confirmation":
                continue
            card = data.get("card")  # sse-event.v1 nests the request in the event's card (overlay-card.v1 ConfirmationCard, A1573)
            holder = card if isinstance(card, dict) else data
            if isinstance(holder.get("confirmation_request_id"), str):
                return str(holder["confirmation_request_id"])
        return None

    def reconstruction(self, token: str, correlation_id: str) -> Json:
        return self._call(token, "GET", "/v1/reconstructions/{correlation_id}", f"/v1/reconstructions/{correlation_id}")[0]

    def kill_switch(self, admin_token: str, tenant_id: str, enabled: bool, reason: str) -> None:
        self._call(admin_token, "POST", "/v1/admin/tenants/{tenant_id}/kill-switch", f"/v1/admin/tenants/{tenant_id}/kill-switch", {"enabled": enabled, "reason": reason})
