"""The runner's WebhookSender (A667, A682): the bench control routes of the webhook sender the operator names deliver a signed webhook to the relay. SYNTHETIC.

The runner invents no event body. Tushe's event names and body members are not stated in any governing document (status/ENV-05.md, "Not stated", item 1), so the object for each kind comes from
a file the caller gives (`--webhook-payloads`). An object that asks for an `inbound_event` is made into one about the case's own transaction (notices.py, REQ-API-008); any other is sent as it is.

`replayed` is one genuine delivery and then the sender's replay of it (A682: same id and body, signed again). The relay acknowledges a repeat, so acceptance is expected; whether it changed any state is the case's to judge.
`forged_signature` does not go through the sender, which would sign it: the harness signs it with a random key and posts it to the relay itself. The message id is `<run id>:<case id>:<kind>` (A758), so the same run, case and kind give the same id and the relay stores a repeat once, and another run never meets an earlier run's id with a different body."""
import base64
import hashlib
import hmac
import json
import re
import secrets
import time
import urllib.error
import urllib.request
from collections.abc import Callable
from datetime import datetime, timezone
from datetime import datetime, timezone
from email.utils import parsedate_to_datetime
from pathlib import Path
from typing import Any

from . import notices
from .control import WebhookSenderControl
from .drivers import FORGED, WEBHOOKS

Json = dict[str, Any]


_ID_PART = re.compile(r"[A-Za-z0-9_.-]+")  # the sender accepts `[A-Za-z0-9_.:-]{1,128}` for a whole id; the colon is the separator here, so no part holds one
MAX_ID = 128


class WebhookNotDelivered(Exception):
    """The delivery did not happen, or the relay did not accept it. The runner turns this into the case's ERROR."""


class ForgeryAccepted(Exception):
    """The receiver let a forged signature through. A security failure of the receiver, never a passed event."""


# The relay refuses a timestamp more than five minutes from its clock (synthetic/webhook_relay, verify.Tolerance) with the same answer as a bad signature. A refusal proves
# something about the signature only when the receiver's own clock is well inside that window; the margin below the five minutes is this harness's.
MAX_SKEW_S = 240
_REFUSAL = {"error": "delivery_refused"}  # the relay's one answer for every verification refusal
_PAST_VERIFICATION = frozenset({409, 500})  # the relay answers these only after the signature passed: it reached its store


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args: Any, **kwargs: Any) -> None:
        return None


def forge(relay_url: str, message_id: str, payload: Json, *, key: bytes | None = None, now: Callable[[], float] = time.time, timeout: float = 15.0) -> None:
    """Posts one well-formed Standard Webhooks delivery, signed with a random key, to `<relay_url>/webhooks`. Returns only when the receiver refused it. `key` exists for the
    control in the tests: the same request under the receiver's own key must pass."""
    body = json.dumps(payload).encode("utf-8")
    sent = int(now())
    mac = hmac.new(secrets.token_bytes(32) if key is None else key, f"{message_id}.{sent}.".encode("ascii") + body, hashlib.sha256)
    request = urllib.request.Request(relay_url.rstrip("/") + "/webhooks", data=body, method="POST", headers={
        "Content-Type": "application/json", "webhook-id": message_id, "webhook-timestamp": str(sent),
        "webhook-signature": "v1," + base64.b64encode(mac.digest()).decode("ascii")})
    try:
        try:
            with urllib.request.build_opener(_NoRedirect).open(request, timeout=timeout) as response:
                status, headers, raw = int(response.status), response.headers, response.read(4096)
        except urllib.error.HTTPError as error:
            with error:
                status, headers, raw = int(error.code), error.headers, error.read(4096)
    except OSError as error:
        raise WebhookNotDelivered(f"the receiver gave no answer ({type(error).__name__})") from None
    if 200 <= status < 300 or status in _PAST_VERIFICATION:
        raise ForgeryAccepted(f"the receiver answered {status} to a forged signature")
    try:
        answer = json.loads(raw)
        skew = abs(parsedate_to_datetime(headers["Date"]).timestamp() - sent)
    except (ValueError, TypeError):
        raise WebhookNotDelivered(f"the answer {status} is not the receiver's refusal") from None
    if status != 400 or answer != _REFUSAL:
        raise WebhookNotDelivered(f"the answer {status} is not the receiver's refusal")
    if skew > MAX_SKEW_S:
        raise WebhookNotDelivered("the two clocks are too far apart for the refusal to say anything about the signature")


def read_payloads(path: Path) -> dict[str, Json]:
    """A JSON object of kind to object, for the kinds the runner drives only. An unknown kind, an empty object or a non-object is refused, never guessed."""
    data = json.loads(Path(path).read_text(encoding="utf-8"))
    if not isinstance(data, dict) or not data:
        raise ValueError("the webhook payload file must be a non-empty JSON object of kind to object")
    for kind, body in data.items():
        if kind not in WEBHOOKS:
            raise ValueError(f"the webhook payload file names a kind the runner does not drive: {kind}")
        if not isinstance(body, dict) or not body:
            raise ValueError(f"the payload for {kind} must be a non-empty JSON object")
        wrong = notices.problem(body) if notices.is_template(body) else None
        if wrong is not None:
            raise ValueError(f"the payload for {kind} makes no inbound event: {wrong}")
    return data


def sent_kinds(payloads: dict[str, Json], *, sender: bool, relay: bool) -> frozenset[str]:
    """The kinds a run can deliver of those it has a payload for: a genuine one needs the sender that signs it, a forged one the relay's own address."""
    return frozenset(k for k in payloads if (relay if k == FORGED else sender))


class SignedWebhooks:
    def __init__(self, control: WebhookSenderControl | None, payloads: dict[str, Json], run_id: str, *, relay_url: str | None = None) -> None:
        if _ID_PART.fullmatch(run_id) is None:
            raise ValueError("the run id must be letters, digits, underscore, dot or hyphen, for a webhook message id")
        if relay_url is not None and not relay_url.startswith(("http://", "https://")):
            raise ValueError("only http and https URLs are accepted for the relay")
        self._control, self._payloads, self._run_id, self._relay_url = control, payloads, run_id, relay_url
        self.kinds = sent_kinds(payloads, sender=control is not None, relay=relay_url is not None)
        self.notices = frozenset(kind for kind, body in payloads.items() if notices.is_template(body))
        self.clock: Callable[[], datetime] = lambda: datetime.now(timezone.utc)  # the bench host's, which is SYNTHETIC; the event says so
        self._sent: dict[str, tuple[str, Json]] = {}  # an event has one body: the core takes no second one under the same id

    def message_id(self, case_id: str, event: str) -> str:
        parts = (self._run_id, case_id, event)
        if not all(_ID_PART.fullmatch(part) for part in parts) or len(":".join(parts)) > MAX_ID:
            raise WebhookNotDelivered("the run id, case id and kind do not make a valid webhook message id")
        return ":".join(parts)

    def _accepted(self, answer: Json) -> None:
        if answer.get("accepted") is not True:
            raise WebhookNotDelivered(f"the relay did not accept the delivery (status {answer.get('relay_status')})")

    def deliver(self, case_id: str, event: str) -> None:
        payload = self._payloads.get(event)
        if payload is None:
            raise WebhookNotDelivered(f"no payload was given for {event}")
        if event in self.notices:
            raise WebhookNotDelivered(f"{event} is an inbound event and needs its subject")
        self._send(case_id, event, self.message_id(case_id, event), payload)

    def notify(self, case_id: str, event: str, subject: str) -> None:
        """Delivers the inbound event of this kind about `subject`, a reference of the case's fixture."""
        if event not in self.notices:
            raise WebhookNotDelivered(f"no inbound event was given for {event}")
        message_id = self.message_id(case_id, event)
        if message_id not in self._sent:
            try:
                self._sent[message_id] = subject, notices.event(self._payloads[event], message_id, subject, self.clock())
            except ValueError as error:
                raise WebhookNotDelivered(str(error)) from None
        about, body = self._sent[message_id]
        if about != subject:
            raise WebhookNotDelivered("this event was already sent about another subject")
        self._send(case_id, event, message_id, body)

    def _send(self, case_id: str, event: str, message_id: str, payload: Json) -> None:
        if event == FORGED:
            if self._relay_url is None:
                raise WebhookNotDelivered("a forged delivery needs the relay's address")
            forge(self._relay_url, message_id, payload)
            return
        self._accepted(self._sender().deliver_webhook(message_id, payload))
        if event == "replayed":
            self.replay(case_id, event)

    def replay(self, case_id: str, event: str) -> None:
        self._accepted(self._sender().replay_webhook(self.message_id(case_id, event)))

    def _sender(self) -> WebhookSenderControl:
        if self._control is None:
            raise WebhookNotDelivered("a genuine delivery needs the sender that signs it")
        return self._control
