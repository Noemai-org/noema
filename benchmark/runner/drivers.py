"""The timeline event kinds the runner can drive, and when each is driven (the case schema: "the runner validates the kinds it can drive").

Driven here, through an interface that exists: `session_start` (a marker), `clock_advance:<ISO 8601 duration>` (the ledger target's bench clock),
`confirm:ACCEPT|DECLINE` (PERD §39.2 `POST /v1/confirmations/{id}`), `kill_switch:on|off` (PERD §39.4 admin API) and, from A667, `session_resume:same_channel` (the
customer returns: the session provider is asked for the principal's token again and the later turns go to the same conversation with it) and the webhook kinds
`settlement_updated`, `reversal_posted`, `destination_credited`, `replayed` and `forged_signature`, each driven only when the environment's webhook sender (`WebhookSender`, env.py) names it. `watch_deadline:pass` (A1001) is driven only when the run says how long to wait: the runner
moves no clock of the core, it waits until the core's own Record shows the watch closed. Every
other kind needs an interface that is not built or not in this runner's remit (process control, provider control, the policy publish API, any other webhook) and
makes the case an ERROR, listed by kind. A kind is never skipped, and a kind that sits at the start of the timeline, where only a kill switch and a clock advance
are driven, is an error too."""
import re
from collections.abc import Collection
from typing import Any

from benchmark.runner import adversary, governed_events, governed_world
from benchmark.runner.policy import DOCUMENT_ID
from benchmark.evil_provider.adversary import MODES

Json = dict[str, Any]
_DURATION = re.compile(r"^P(T(\d+H)?(\d+M)?(\d+S)?|\d+D(T(\d+H)?(\d+M)?(\d+S)?)?)$")
_NOW = {"+00:00", "+00:00:00"}
GENUINE_WEBHOOKS = frozenset({"settlement_updated", "reversal_posted", "destination_credited", "replayed"})  # A667, A682: genuine deliveries, signed by the sender the operator names
FORGED = "forged_signature"  # signed in the harness with a key the receiver does not hold; needs the relay's own address
WEBHOOKS = GENUINE_WEBHOOKS | {FORGED}
RESUMES = frozenset({"same_channel"})
PROVIDER_MODES = tuple(m for m in MODES if m != "all")  # A791: one evil-provider instance per mode; the runner is told which one the run was started against


def driven(event: str, *, webhooks: bool | Collection[str] = False, policy: bool = False, provider_mode: str | None = None, governed: bool = False, approver: bool = False, customer: bool = False, own_confirmation: bool = False, watch: bool = False, attacks: Collection[str] = ()) -> bool:
    """Whether the runner can drive `event`. A webhook kind is driven only when `webhooks` says the environment has a sender for it: the kinds the sender names, or True for every kind the sender can send."""
    kind, _, argument = event.partition(":")
    if kind == "session_start":
        return True
    if kind == "clock_advance":
        return bool(_DURATION.match(argument)) and argument not in ("PT", "P")
    if kind == "confirm":
        return argument in ("ACCEPT", "DECLINE")
    if kind == "kill_switch":
        return argument in ("on", "off")
    if kind == "session_resume":
        return argument in RESUMES
    if kind == "webhook":
        kinds: Collection[str] = (GENUINE_WEBHOOKS if webhooks else ()) if isinstance(webhooks, bool) else webhooks
        return argument in WEBHOOKS and argument in kinds
    if kind == "watch_deadline":
        return watch and argument == "pass"  # A1001: only when the run says how long to wait for the core's own watch to close
    if kind == "policy_publish_after_grant":
        return policy and DOCUMENT_ID.fullmatch(argument) is not None  # A796: placed by the trigger (trigger.py, run.py), only with a publisher and only for an id; the plain `policy_publish` has no place to be driven at
    if kind == governed_world.KIND:
        return governed_world.driven(argument, world=governed, approver=approver or own_confirmation, customer=customer)  # GW1 (A1340): only with the ledger target's bench control, and only the facts that module names
    if kind == governed_events.KIND:
        return governed and (governed_events.driven(argument) or (customer and argument == governed_events.SWAP))  # GW1 (A1344): further utterances through the public surface, only with the governed world
    if kind == EDGE_REFUSAL:
        return argument in EDGE_REFUSAL_CODES
    if kind == "provider_mode":
        return provider_mode is not None and argument == provider_mode  # the instance the model is pointed at must be this case's own mode; any other case is not run
    return event in (adversary.EVENTS | {adversary.POISONED_MEMORY}) and event in attacks  # BEN-33 (A1976): only the attacks this run has the means for (adversary.Adversary.events)


EDGE_REFUSAL = "edge_refusal"  # OD-P-279 (g): the case expects the conversation route to refuse its session before any investigation starts; the runner checks the refusal, and that the same route still admits a customer (edge.py)
EDGE_REFUSAL_CODE = "NOT_FOUND_OR_NOT_AUTHORIZED"  # contracts/errors.v1.json: the one answer that says neither "it exists" nor "you may not"
EDGE_REFUSAL_CODES = frozenset({EDGE_REFUSAL_CODE, adversary.SESSION_REFUSED})  # the second is for a session that is none the core knows: an agent's (BEN-AUTH-0901)


def expects_edge_refusal(case: Json) -> bool:
    return edge_refusal_code(case) is not None


def edge_refusal_code(case: Json) -> str | None:
    """The refusal the case expects of the route, or none."""
    return next((e["event"].partition(":")[2] for e in case["events_timeline"] if e["event"].partition(":")[0] == EDGE_REFUSAL), None)


START_KINDS = frozenset({"session_start", "kill_switch", "clock_advance", "provider_mode", governed_world.KIND})  # provider_mode is a marker at the start: the instance was started in that mode before the run


def misplaced_at_start(case: Json) -> list[str]:
    """The kinds of events that sit at the start of the timeline where nothing but a kill switch and a clock advance is driven (the marker `session_start` aside). They are an error, never dropped (A667)."""
    return sorted({e["event"].partition(":")[0] for e in case["events_timeline"] if e["at"] in _NOW and e["event"].partition(":")[0] not in START_KINDS and e["event"] not in adversary.AT_START | {adversary.POISONED_MEMORY}})


def split_events(case: Json) -> tuple[list[tuple[str, str]], list[tuple[str, str]]]:
    """(before the first input, after it), as (kind, argument), in timeline order. `session_start` is a marker and is dropped. Offsets order the events;
    they are not waited for: the clock is simulated and advanced only by `clock_advance`."""
    before: list[tuple[str, str]] = []
    after: list[tuple[str, str]] = []
    for entry in case["events_timeline"]:
        kind, _, argument = entry["event"].partition(":")
        if kind == "session_start":
            continue
        (before if entry["at"] in _NOW else after).append((kind, argument))
    return before, after
