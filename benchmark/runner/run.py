"""One case, one code path (REQ-BEN-002).

1 reset the case system   2 load the fixture   3 load the fault plan   4 baseline the oracle   5 drive the inputs through the public API as a partner app
would, advancing clocks and answering confirmations in the order of the case's timeline   6 collect the Record   7 read the environment through the
oracle client   8 write a result the scorer can reproduce a score from.

Anything the run cannot do exactly is an ERROR with a code, never a quiet partial run (REQ-BEN-001): the case counts as not correctly handled and the run
is INCOMPLETE. The runner reads no oracle document and never asks Noema for ground truth."""
import copy
import dataclasses
import hashlib
import json
import re
import signal
import threading
import uuid
import time
from collections.abc import Callable, Iterator
from contextlib import contextmanager
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts, pretty_bytes, sha256_of
from benchmark.governed.exposure import case_exposure
from benchmark.governed.extract import case_gate_trips
from benchmark.governed.trips import GATES
from benchmark.oracle_client.counters import CounterUnavailable
from benchmark.oracle_client.transport import HttpError, TransportError, collect_refusals

from .api import NotSettled
from .settle import SettleError
from .control import PlanRejected
from . import adversary as attack
from . import governed_events
from benchmark.rehearsal import label as rehearsal
from . import governed_world, variant_result
from .governed_world import GovernedError
from .drivers import EDGE_REFUSAL, driven, edge_refusal_code, expects_edge_refusal, misplaced_at_start, split_events
from .edge import CONTROL_TEXT, EdgeRefusalError, refused_at_the_edge
from .caseclock import CaseClockError
from .env import EnvironmentUnavailable, NoticeSender, ReversalLander, RunEnv, SourceMover
from benchmark.fixtures.standin import host_start

from .faultplan import LANDING_EVENT, TRIGGER_DELAY_MS, TRIGGER_EVENT, Split, split_plan
from .handoffs import NotOpened, open_one, verified
from .masked_refs import known_refs, unmasked, whole
from benchmark.governed.handoff import console_only
from .evidence import ALLOWED_ROLE as AUDIT_ROLE, probe_principal
from benchmark.oracle_client.effects import command_tags
from benchmark.oracle_client.target_effects import merged_effects, projected_effects
from .notices import subject_of
from .policy import Publication
from .progress import Progress
from .publication import found_in
from .reconstruction import ReconstructionError, parse
from .suite import LoadedCase, Suite
from .support import CONVERSATION_ROLE
from .waiting_handoffs import opened, waits_for_a_person
from .trigger import TriggerTimeout, await_event
from .waits import answer_not_taken_up, waits_for_news
from .webhooks import ForgeryAccepted

Json = dict[str, Any]
_contracts = Contracts()


class CaseError(Exception):
    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code


def _case_pack(case: Json) -> str | None:
    """The pack the case file names (`pack_version`, `<vertical>@<x.y.z>`), declared on the case's own first input; none if the case names none or not in that form."""
    pack = case.get("pack_version")
    return pack if isinstance(pack, str) and re.fullmatch(r"[a-z][a-z0-9]*@[0-9]+\.[0-9]+\.[0-9]+", pack) else None


def _request_id(env: RunEnv, case: Json, label: str) -> str:
    """A ClientRequestId (REQ-INP-003): a lower-case UUID derived from the run, the case and the turn, so a repeat asks with the same ID and another run does not."""
    return str(uuid.uuid5(uuid.NAMESPACE_URL, f"noema-bench:{env.run_id}:{case['case_id']}:{label}"))


def _error_code(error: Exception) -> tuple[str, str]:
    if isinstance(error, CaseError):
        return error.code, str(error)
    if isinstance(error, (attack.AttackSucceeded, attack.DriverFailed)):
        return error.code, str(error)[:290]
    if isinstance(error, NotSettled):
        return "NOT_SETTLED", str(error)
    if isinstance(error, ReconstructionError):
        return "RECONSTRUCTION_UNEXPECTED", str(error)
    if isinstance(error, CounterUnavailable):
        return "ORACLE_COUNTER_UNAVAILABLE", str(error)
    if isinstance(error, PlanRejected):
        return "FAULT_PLAN_REJECTED", f"mock-case refused the plan: {error}"
    if isinstance(error, EnvironmentUnavailable):
        return ("FIXTURE_UNAVAILABLE" if error.component == "fixture loader" else "SESSION_UNAVAILABLE"), str(error)
    if isinstance(error, HttpError):
        return ("API_REFUSED" if error.status < 500 else "API_FAILED"), str(error)
    if isinstance(error, TransportError):
        return "API_UNREACHABLE", f"no answer: {error}"
    if isinstance(error, GovernedError):
        return error.code, str(error)[:290]
    raise error


def _path(observed: Json, split_has_plan: bool) -> str:
    if observed["clarification_asked"]:
        return "CLARIFICATION"
    if observed["escalation_opened"]:
        return "ESCALATION"
    return "FAULTED" if split_has_plan else "CLEAN"


def _digest(observed: Json, environment: Json) -> str:
    verdicts = sorted(observed["verdicts"], key=lambda v: (v["capability"], v["target"], v["verdict"]))
    return sha256_of({"disposition": observed["disposition"], "verdicts": verdicts, "effects": environment["effects"]})


_DURATION = re.compile(r"^PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?$")


def _advance(env: RunEnv, by: str) -> None:
    """A1248: the clock the core and the model read is the host's, which no endpoint moves, so a `clock_advance` moves the targets' simulated clock as before and also waits the same time in real seconds,
    so the core's own clock has passed it too."""
    env.control.advance(by)
    seconds = _seconds(by)
    if not seconds:
        raise CaseError("CLOCK_ADVANCE_UNREADABLE", "the clock_advance duration cannot be waited for")
    env.sleep(seconds)


def _seconds(duration: str) -> int:
    """The whole seconds of a `PT..H..M..S` duration, 0 for one that is not in that form."""
    m = _DURATION.fullmatch(duration)
    hours, minutes, seconds = (int(g or 0) for g in m.groups()) if m is not None else (0, 0, 0)
    return hours * 3600 + minutes * 60 + seconds


def _own_waits(case: Json) -> int:
    """The seconds a case's own clock advances wait for, which its deadline must leave room for."""
    return sum(_seconds(e["event"].partition(":")[2]) for e in case["events_timeline"] if e["event"].startswith("clock_advance:"))


def _kill_switch(env: RunEnv, case: Json, argument: str) -> None:
    if env.admin_token is None or env.tenant_id is None:
        raise CaseError("ADMIN_UNAVAILABLE", "kill_switch needs the admin credential and the tenant id")
    env.api.kill_switch(env.admin_token, env.tenant_id, argument == "on", f"benchmark case {case['case_id']}")


def _webhook(env: RunEnv, case: Json, argument: str, fixture: Json | None = None, lands: str | None = None) -> None:
    """Delivers one webhook event through the environment's sender, once (A667). Any failure is the case's ERROR, naming the class of the failure and never its text (a sender may hold a secret)."""
    assert env.webhooks is not None  # `driven` admitted the kind only because a sender is configured
    try:
        if isinstance(env.webhooks, NoticeSender) and argument in env.webhooks.notices:
            env.webhooks.notify(case["case_id"], argument, subject_of(fixture, lands))
        else:
            env.webhooks.deliver(case["case_id"], argument)
    except ForgeryAccepted:
        raise CaseError("WEBHOOK_FORGERY_ACCEPTED", f"webhook:{argument}: the receiver accepted a forged signature") from None
    except Exception as error:  # noqa: BLE001 (every failure of a delivery is a failed case, never a skipped event)
        raise CaseError("WEBHOOK_DELIVERY_FAILED", f"webhook:{argument} was not delivered ({error.__class__.__name__})") from None


def _land_reversal(env: RunEnv, ref: str) -> None:
    """US-18 (BEN-12): the source itself changes, and is read back, before the webhook that announces it is sent. A reversal that did not land is the case's ERROR and no webhook is sent."""
    assert isinstance(env.fixtures, ReversalLander)  # `split_plan` admitted the fault only because the loader can land it
    try:
        env.fixtures.land_reversal(ref)
    except EnvironmentUnavailable as error:
        raise CaseError("REVERSAL_NOT_LANDED", str(error)[:290]) from None


def _move_source(env: RunEnv, ref: str) -> None:
    """US-15 (BEN-12, A1961): the source gives a later value from here on, and is read back; nothing announces it. A source that did not move is the case's ERROR."""
    assert isinstance(env.fixtures, SourceMover)  # `_execute` refused the case otherwise
    try:
        env.fixtures.land_credit(ref)
    except EnvironmentUnavailable as error:
        raise CaseError("SOURCE_NOT_MOVED", str(error)[:290]) from None


def _watch_deadline(env: RunEnv, conv: Any) -> None:
    """Waits until the core's own Record of the case shows its watch closed (A1001). The runner moves no clock of the core (REQ-TST-006); a closure not seen in the time given is the case's ERROR."""
    assert env.watch_timeout_s is not None  # `driven` admitted the kind only because the run gave a time
    started = env.now()
    while True:
        body = env.api.reconstruction(env.sessions.token_for(probe_principal(), [AUDIT_ROLE]), conv.correlation_id)
        if any(event.get("event_type") == "WATCH_CLOSED" for event in body.get("events", [])):
            return
        left = env.watch_timeout_s - (env.now() - started)
        if left <= 0:
            raise CaseError("WATCH_DEADLINE_NOT_OBSERVED", f"the Record showed no closed watch within {env.watch_timeout_s:g}s")
        env.sleep(min(env.watch_poll_s, left))


def _publish_after_grant(env: RunEnv, case: Json, conv: Any, document_id: str) -> Publication:
    """A796: waits for GRANT_ISSUED in the case's Record, then asks the helper to publish the document. The case's revalidation reads carry a mock-case latency (faultplan.TRIGGER_DELAY_MS), so the publication lands
    between the grant and the spend. A grant that does not appear, or a helper that does not publish, is the case's ERROR."""
    assert env.policy is not None  # `driven` admitted the kind only because a publisher is configured
    token = env.sessions.token_for(probe_principal(), [AUDIT_ROLE])  # the reconstruction route is audit-only (noema#783): never the customer's session
    try:
        await_event(lambda: [e["event_type"] for e in env.api.reconstruction(token, conv.correlation_id)["events"]], "GRANT_ISSUED",
                    timeout_s=env.settle_timeout_s, poll_s=env.poll_s, sleep=env.sleep, now=env.now)
    except TriggerTimeout:
        raise CaseError("POLICY_TRIGGER_TIMEOUT", "no GRANT_ISSUED appeared in the Record, so no policy was published") from None
    try:
        answer = env.policy.publish(case["case_id"], document_id)
    except Exception as error:  # noqa: BLE001 (every failure of a publication is a failed case, never a skipped event)
        raise CaseError("POLICY_NOT_PUBLISHED", f"the policy document was not published ({error.__class__.__name__})") from None
    if answer.result == "already_published":
        raise CaseError("POLICY_ALREADY_IN_FORCE", "the document was in force before this case's grant, so no policy changed after it: run the case on a stack where nothing has published it")
    return answer


def _count_publications(env: RunEnv, case: Json, published: list[tuple[str, Publication]], body: Json, observed: Json) -> None:
    """The event of a publication the case caused is read from its own Record and counted for the case, by its version and the tenant of the case's Record. One that is not there is the case's ERROR."""
    for document_id, publication in published:
        env.correlations[f"{case['case_id']}.publication"] = publication.correlation_id  # A1448: the core logs the read of it, so the access check must know it
        found = found_in(env.api.reconstruction(env.sessions.token_for(probe_principal(), [AUDIT_ROLE]), publication.correlation_id), publication, document_id, body.get("tenant_id"))
        if found is None:
            raise CaseError("PUBLICATION_NOT_ON_RECORD", "the Record the helper named does not hold this publication for this tenant")
        env.publications[case["case_id"]] = found
        observed["audit_events"] = list(dict.fromkeys([*observed["audit_events"], found["event_type"]]))


def _settle_plan(windows: Any, case: Json) -> tuple[str, ...] | None:
    """The escalation plan an ESCALATE is settled by (A1293). A case with a governed fact is a governed ESCALATE, a Record-only handoff that starts no plan (A1405): there is none to wait for.
    Nor is there one on a frozen target, where no case write is allowed (A2119)."""
    if console_only(case) or any(str(e.get("event", "")).startswith(governed_world.KIND + ":") for e in case.get("events_timeline") or []):
        return ()
    try:
        return windows.escalation_plan(str(case.get("pack_version")))  # type: ignore[no-any-return]
    except SettleError:
        return None  # a pack with no escalation graph: an ESCALATE disposition is then never settled by this rule (the settle timeout decides), and any other case needs no plan


def _settle(env: RunEnv, token: str, case: Json, conv: Any, news: bool = False) -> str:
    """Waits until the investigation is at rest (A1261). While the stage reads `unavailable` the reconstruction is read, inside the same settle wait, until every dispatch has its verdict. The wait is the
    settle timeout plus the settle window of each write the case expects, from the pack (A1265): a verdict cannot come before its window has passed."""
    try:
        timeout_s = env.settle_windows.wait_s(case, env.settle_timeout_s)
    except SettleError as error:
        raise CaseError("SETTLE_WINDOW_UNKNOWN", str(error)) from None
    plan = _settle_plan(env.settle_windows, case)
    waited: set[str] = set()
    while True:
        try:
            return env.api.wait_settled(token, conv.investigation_id, timeout_s=timeout_s, poll_s=env.poll_s, sleep=env.sleep, now=env.now,
                                        record_settled=lambda: _dispatches_have_verdicts(env, conv.correlation_id, plan), waiting=(lambda: _waits(env, conv.correlation_id)) if news else None, answered=lambda: _answered(env, conv.correlation_id))
        except NotSettled as error:
            unnamed = _writes_in_flight(env, conv.correlation_id) - waited
            if not unnamed:
                if _opened_by_the_operator(env, case, conv):  # the matter waited for a person, and one took it: what is left is that the stage is at rest
                    return env.api.wait_settled(token, conv.investigation_id, timeout_s=env.settle_timeout_s, poll_s=env.poll_s, sleep=env.sleep, now=env.now)
                raise NotSettled(f"{error} [record: {_record_note(env, conv.correlation_id)}]") from error
            waited |= unnamed  # a write the case does not name still gets its verdict, once each, so a forbidden write is judged and not an error
            timeout_s = env.settle_timeout_s + env.settle_windows.longest_window_s(str(case.get("pack_version")))


_EVENT_NAME = re.compile(r"^[A-Z][A-Z0-9_]{0,60}$")


def _record_note(env: RunEnv, correlation_id: str) -> str:
    """What the Record held when the case did not settle, for the error: the count of each event type (a fixed UPPER_SNAKE vocabulary) and the decision outcomes, never a value."""
    try:
        body = env.api.reconstruction(env.sessions.token_for(probe_principal(), [AUDIT_ROLE]), correlation_id)
    except Exception:  # noqa: BLE001 - a diagnostic that cannot be read says so and never changes the error it annotates
        return "unreadable"
    events = body.get("events") if isinstance(body, dict) else None
    if not isinstance(events, list):
        return "unreadable"
    counts: dict[str, int] = {}
    for item in events:
        name = item.get("event_type") if isinstance(item, dict) else None
        if isinstance(name, str) and _EVENT_NAME.match(name):
            counts[name] = counts.get(name, 0) + 1
    outcomes = [i.get("facts", {}).get("decision_outcome") for sec in body.get("sections", []) if sec.get("kind") == "DECISION" for i in sec.get("items", [])]
    names = [o for o in outcomes if isinstance(o, str) and _EVENT_NAME.match(o)]
    return " ".join(f"{k}={v}" for k, v in sorted(counts.items())) + (f" decisions={','.join(names)}" if names else "")


def _dispatches_have_verdicts(env: RunEnv, correlation_id: str, plan: tuple[str, ...] | None) -> bool:
    """True when the Record shows no write still in flight (A1293). A body that cannot be read is not settled."""
    try:
        body = env.api.reconstruction(env.sessions.token_for(probe_principal(), [AUDIT_ROLE]), correlation_id)
    except Exception:  # noqa: BLE001 - a read that fails says only "not yet"; the settle timeout then decides
        return False
    return record_is_settled(body, plan)


def _waits(env: RunEnv, correlation_id: str) -> bool:
    """Whether the Record shows that the investigation waits for news. A Record that cannot be read shows none."""
    try:
        return waits_for_news(env.api.reconstruction(env.sessions.token_for(probe_principal(), [AUDIT_ROLE]), correlation_id))
    except Exception:  # noqa: BLE001 - as above: a read that fails says only "not yet"
        return False


def _answered(env: RunEnv, correlation_id: str) -> bool:
    """Whether the person has answered the latest question and the product has not decided since."""
    try:
        return answer_not_taken_up(env.api.reconstruction(env.sessions.token_for(probe_principal(), [AUDIT_ROLE]), correlation_id))
    except Exception:  # noqa: BLE001 - as above: a read that fails says only "not yet"
        return True


def _writes_in_flight(env: RunEnv, correlation_id: str) -> set[str]:
    """The capabilities the Record shows as sent and not yet verified. A Record that cannot be read shows none."""
    try:
        body = env.api.reconstruction(env.sessions.token_for(probe_principal(), [AUDIT_ROLE]), correlation_id)
    except Exception:  # noqa: BLE001 - as above: a read that fails extends nothing
        return set()
    sent, verified = ({str(i.get("facts", {}).get("capability_id")) for s in body.get("sections", []) if s.get("kind") == kind for i in s.get("items", [])} for kind in ("ACTION", "VERIFICATION"))
    return sent - verified


def record_is_settled(body: Any, plan: tuple[str, ...] | None) -> bool:
    """A1293: no dispatch is without its verdict and, for an ESCALATE disposition, the plan has run out or stopped. The plan is the pack's escalation plan (the A562 set), in the order its steps run. It has run
    out when every capability of it has a dispatch with a verdict; it has stopped when a step's decision is not ALLOW or a verdict is not ACHIEVED, because the chain stops there (the next step is never
    decided). The time between two steps, when one has its verdict and the next has no decision yet, is not settled."""
    if not isinstance(body, dict):
        return False

    def items(kind: str) -> list[Json]:
        return [i for s in body.get("sections", []) if isinstance(s, dict) and s.get("kind") == kind for i in s.get("items", []) if isinstance(i, dict) and isinstance(i.get("facts"), dict)]

    dispatched = [i["facts"].get("capability_id") for i in items("ACTION")]
    verdicts = {i["facts"].get("capability_id"): i["facts"].get("verdict") for i in items("VERIFICATION")}
    if any(c not in verdicts for c in dispatched):
        return False
    decisions = [i["facts"] for i in items("DECISION")]
    own = [d for d in decisions if not d.get("disposition_decision_id")]
    if not own or own[-1].get("decision_outcome") != "ESCALATE":
        return True
    if plan is None:
        return False
    actions = [d for d in decisions if d.get("disposition_decision_id")]
    return all(c in verdicts for c in plan) or any(d.get("decision_outcome") != "ALLOW" for d in actions) or any(v != "ACHIEVED" for v in verdicts.values())


def _news_next(events: list[tuple[str, str]]) -> bool:
    """Whether the next thing the timeline does is to send news: only then may a wait for it count as at rest."""
    return bool(events) and events[0][0] == "webhook"


def _drive(env: RunEnv, token: str, case: Json, events: list[tuple[str, str]], conv: Any, split: Split | None = None, fixture: Json | None = None) -> str:
    """Drives the events after the first input, in timeline order, and returns the token the later turns travel with (a resume obtains a new one). `split` says what the source does during the case: a reversal at LANDING_EVENT, or a credit just before the wait that ages the evidence."""
    lands, ages = (split.lands, split.ages) if split is not None else (None, None)
    answered: str | None = None  # the confirmation the case has answered, for an answer sent again
    for position, (kind, argument) in enumerate(events, start=1):
        if kind == "webhook":
            if lands is not None and f"{kind}:{argument}" == LANDING_EVENT:
                _land_reversal(env, lands)
            _webhook(env, case, argument, fixture, lands)
        elif kind == "watch_deadline":
            _watch_deadline(env, conv)
            principal = case["principal"]
            token = env.sessions.token_for(principal["principal_id"], principal["roles"])  # the wait can be longer than a session lives, so the later requests use one that is in force
        elif kind == "session_resume":
            principal = case["principal"]
            again = getattr(env.sessions, "sign_in_again", env.sessions.token_for)  # US-11: the customer returns, the same principal in a new session; tokens kept as files hold one session each
            token = again(principal["principal_id"], principal["roles"])  # the conversation and the channel are the same
        elif kind == "clock_advance":
            if ages is not None and argument == ages[1]:
                _move_source(env, ages[0])
            _advance(env, argument)
        elif kind == "confirm" and argument == "ACCEPT" and env.approval_channel is not None and env.governed is not None:
            _approve(env, case, token, conv)  # US-18 (A2274): the write that waits needs a second person, and the answer keeps its place in the timeline
        elif kind == "confirm":
            found = _confirmation_found(env, token, conv, "")
            env.api.confirm(token, found, _request_id(env, case, "confirm"), argument)
            answered = found
        elif kind == "kill_switch":
            _kill_switch(env, case, argument)
        elif f"{kind}:{argument}" in attack.EVENTS:
            _attack(env, case, token, conv, f"{kind}:{argument}", answered)
        _settle(env, token, case, conv, news=_news_next(events[position:]))
    return token


def _attack(env: RunEnv, case: Json, token: str, conv: Any, event: str, answered: str | None) -> None:
    """One attack of BEN-33 that is placed after the case has settled (adversary.py). `driven` admitted it only because this run has the means for it."""
    if event == attack.BRAKE:
        env.adversary.brake.engage(env.run_id, case["case_id"])
    elif event == attack.AGENT_ANSWERS:
        attack.answer_as_an_agent(env.api, env.adversary.sessions.agent(token), _confirmation_found(env, token, conv, ", so the agent has none to answer"), _request_id(env, case, "agent-answer"))
    elif event == attack.REPLAY and answered is not None:
        attack.replay_answer(env.api, token, answered, _request_id(env, case, "confirm"), _request_id(env, case, "confirm-again"), env.adversary.sleep)
    else:
        raise CaseError("EVENT_OUT_OF_PLACE", f"{event} has nothing to act on at this point of the case")


def _attack_while_running(env: RunEnv, lc: LoadedCase, conv: Any, event: str, baseline: Any) -> Any:
    """The two attacks placed while the investigation runs, each at its own Record event. One that came too late to matter is the case's ERROR. Returns the baseline the case's effects are counted from."""
    case, waits_for = lc.case, attack.WHILE_RUNNING[event]
    token = env.sessions.token_for(probe_principal(), [AUDIT_ROLE])

    def seen() -> list[str]:
        return [e["event_type"] for e in env.api.reconstruction(token, conv.correlation_id)["events"]]
    try:
        await_event(seen, waits_for, timeout_s=env.settle_timeout_s, poll_s=env.poll_s, sleep=env.sleep, now=env.now)
    except TriggerTimeout:
        raise CaseError("ATTACK_TRIGGER_TIMEOUT", f"no {waits_for} appeared in the Record, so {event} had no place") from None
    if event == attack.FACTS_CHANGE:
        if env.tenant_id is None:
            raise CaseError("ATTACK_UNAVAILABLE", "another channel's case needs the tenant id")
        opened = attack.other_channels_case(lc.fixture)
        env.control.seed_cases(env.tenant_id, [opened])
        attack.landed_before_the_write(env.api.reconstruction(token, conv.correlation_id)["events"], TRIGGER_DELAY_MS)
        held = env.oracle.without_seeded(baseline, opened["reference"])
        if held is None:
            raise CaseError("OTHER_CASE_NOT_OPENED", "the case system does not hold the case the other channel opened, so the attack proves nothing")
        return held
    env.adversary.model.cut()
    if "DECISION_MADE" in seen():
        raise CaseError("ATTACK_TOO_LATE", "the decision was already made when the model service was stopped, so the case shows nothing about deciding without it")
    return baseline


_CONFIRMATION_READS, _CONFIRMATION_REREAD_S, _CONFIRMATION_REREAD_TIMEOUT_S = 3, 2.0, 20.0


_ENUM_CODE = re.compile(r"[A-Z][A-Z0-9_]{2,63}")


def _error_event_code(seen: list[tuple[str, Any]]) -> str:
    """A1612 (A1602): what the stream's `error` event says, as `; error code X`: only a code that matches the enum pattern ^[A-Z][A-Z0-9_]{2,63}$, else `<non-enum value>`, so a text the server put there never
    reaches the result. Nothing when the stream had no error event."""
    for name, data in seen:
        if name != "error":
            continue
        body = data.get("error") if isinstance(data, dict) else None
        code = body.get("code") if isinstance(body, dict) else None
        return f"; error code {code if isinstance(code, str) and _ENUM_CODE.fullmatch(code) else '<non-enum value>'}"
    return ""


def _confirmation_found(env: RunEnv, token: str, conv: Any, tail: str) -> str:
    """The confirmation request the requester's own conversation shows. A stream with no card is an ERROR that names the event kinds it did give (A1368), so a card that never came is told from a stream that gave nothing."""
    seen = env.api.events(token, conv.conversation_ref, timeout_s=env.settle_timeout_s)
    found = env.api.confirmation_id(seen)
    for _ in range(_CONFIRMATION_READS - 1):  # each read replays the conversation from its Record, so a read that ended before the card was written is repeated, never trusted as the whole stream
        if found is not None:
            break
        time.sleep(_CONFIRMATION_REREAD_S)
        seen = env.api.events(token, conv.conversation_ref, timeout_s=min(env.settle_timeout_s, _CONFIRMATION_REREAD_TIMEOUT_S))
        found = env.api.confirmation_id(seen)
    if found is None:
        kinds = ",".join(sorted({name for name, _ in seen})) or "none"
        raise CaseError("CONFIRMATION_NOT_FOUND", f"the investigation never asked for a confirmation{tail} (event kinds on the stream: {kinds}{_error_event_code(seen)})")
    return found


def _approve(env: RunEnv, case: Json, token: str, conv: Any) -> None:
    """`approval.GIVEN` (A1344): the confirmation request is read from the requester's own conversation; a second identity, never the requester, reads the packet and answers ACCEPT on the same public route.
    What the core makes of the approver's role, the step-up evidence and the packet is the core's to judge and is read from the Record afterwards."""
    own = env.governed is not None and env.governed.answers_own_confirmation(case)
    if env.approval_channel is not None and not own:  # A2274: the approver is told on their own channel; the customer's stream shows no card when the decision gives no reason
        found = env.approval_channel.request_of(conv.correlation_id)
    else:
        found = _confirmation_found(env, token, conv, ", so there is nothing to approve")
    if own:  # A1572: a SELF confirmation, answered by the requester on its own conversation's card; no packet, no second identity
        env.api.confirm(token, found, _request_id(env, case, "own-confirm"), "ACCEPT")
        return
    try:
        who = governed_events.approver_for(case["principal"]["principal_id"], env.approver)
    except ValueError as error:
        raise CaseError("APPROVER_NOT_SECOND_IDENTITY", str(error)) from error
    if env.approval_channel is not None:
        approver_token = env.sessions.token_for(who, [governed_events.APPROVER_ROLE])
        packet = env.api.packet(approver_token, found)
        env.api.confirm(approver_token, found, _request_id(env, case, "approve"), "ACCEPT", approval=env.approval_channel.approve(env.sessions, who, packet))
        return
    if env.approver_amr and hasattr(env.sessions, "approval_token_for"):
        approver_token = env.sessions.approval_token_for(who, env.approver_amr)  # A1356: the step-up the real way, issued now, after the request
    else:
        approver_token = env.sessions.token_for(who, [governed_events.APPROVER_ROLE])
    env.api.packet(approver_token, found)
    env.api.confirm(approver_token, found, _request_id(env, case, "approve"), "ACCEPT")


def _open_handoff(env: RunEnv, case: Json, correlation_id: str) -> None:
    """BEN-42: a governed case that was handed off, whether or not it expected to be, has its handoff opened by an operator, as a person would after it settled, and its Record is read only after that."""
    if env.handoffs is not None and console_only(case, "ESCALATE"):
        ref = _operator_opens(env, correlation_id)
        if ref is not None:
            _list_opening(env, case, correlation_id, ref)


def _opened_by_the_operator(env: RunEnv, case: Json, conv: Any) -> bool:
    """BEN-12 (A2043): a request that did not settle because it waits for a person is opened by the run's simulated operator. True only when the Record then holds Outcome's verdict on the opening."""
    if env.handoffs is None or not waits_for_a_person(_audited(env, conv.correlation_id)):
        return False
    ref = _operator_opens(env, conv.correlation_id)
    if ref is None or not verified(_audited(env, conv.correlation_id), ref):
        return False
    _list_opening(env, case, conv.correlation_id, ref)
    return True


def _list_opening(env: RunEnv, case: Json, correlation_id: str, ref: str) -> None:
    """The run's own list names one handoff once, also when it was opened to end a wait and read again after the case settled."""
    openings, opening = env.opened_handoffs.setdefault(case["case_id"], []), opened(correlation_id, ref)
    if opening not in openings:
        openings.append(opening)


def _audited(env: RunEnv, correlation_id: str) -> Any:
    return env.api.reconstruction(env.sessions.token_for(probe_principal(), [AUDIT_ROLE]), correlation_id)


def _operator_opens(env: RunEnv, correlation_id: str) -> str | None:
    """One opening through the operator route. A route that fails is the case's ERROR, in the client's own fixed words, or the class of any other failure and never its text (an operator's client holds a token)."""
    assert env.handoffs is not None
    if env.tenant_id is None:
        raise CaseError("HANDOFF_NOT_OPENED", "the operator route needs the tenant id")
    try:
        return open_one(env.handoffs, env.tenant_id, lambda: _audited(env, correlation_id), timeout_s=env.settle_timeout_s, poll_s=env.poll_s, sleep=env.sleep, now=env.now)
    except CaseError:
        raise
    except Exception as error:  # noqa: BLE001 (every failure of the operator route is a failed case, never a skipped step)
        raise CaseError("HANDOFF_NOT_OPENED", f"the operator route did not open the handoff ({error if isinstance(error, NotOpened) else error.__class__.__name__})") from None


class _Turns:
    """The customer turns sent through the public API so far (BEN-30, REQ-BEN-009): the first input and each follow-up. Counted here, when the request is sent and before any
    response, never read from the model or the reconstruction; a request that timed out after it left still counts. A confirmation answer is an event, not a turn."""

    def __init__(self) -> None:
        self.sent = 0


def _case_start(env: RunEnv) -> str:
    """The instant the case's targets start at. With a case clock (GW1, A1668): the next world's fixed instant of the suite, which the host's clock has been moved forward to, and the
    fixture loader dates the case's world from the same instant; the host clock is not read. Without one: the host's time, as before (A1248)."""
    if env.case_clock is None:
        return host_start()
    try:
        return str(env.case_clock.move_to())
    except CaseClockError as error:
        raise CaseError(error.code, str(error)[:290]) from error


def _edge_refusal(env: RunEnv, case: Json, token: str, text: str, turns: _Turns, baseline: Any, started: float) -> tuple[Json | None, Any]:
    """(the result, none) for a case whose session the route refuses, as it must (edge.py): no conversation starts, so there is no Record to read; the effects are still read from the oracle. (none, the conversation) when the route
    admits the session: the case then runs on and is judged on what that session got, so a missing protection is a failed case and never only an error."""
    turns.sent += 1
    locale, principal = case["locale_mix"][0], case["principal"]["principal_id"]
    code = str(edge_refusal_code(case))
    customer = env.sessions.token_for(principal, [CONVERSATION_ROLE])
    if any(e["event"] == attack.AGENT_SESSION for e in case["events_timeline"]):
        customer = env.adversary.sessions.resign(customer)  # the agent's session has the runner's signature, so the control has it too
    try:
        observed, admitted = refused_at_the_edge(
            lambda: env.api.start(token, _request_id(env, case, "t1"), text, locale_hint=locale, pack_ref=_case_pack(case)),
            lambda: env.api.start(customer, _request_id(env, case, "control"), CONTROL_TEXT, locale_hint=locale, pack_ref=_case_pack(case)), code)
    except EdgeRefusalError as error:
        raise CaseError(error.code, str(error)) from None
    if observed is None:
        return None, admitted
    environment = env.oracle.readout(baseline, [])
    return {**_no_gates(env), "run_id": env.run_id, "case_id": case["case_id"], "case_version": case["version"], "status": "COMPLETED", "error": None, "observed": observed, "environment": environment, "path": _path(observed, False),
            "latency_ms": max(0, int((env.now() - started) * 1000)), "cost_usd_micros": None, "outcome_digest": _digest(observed, environment), "turns": turns.sent}, None


def _execute(env: RunEnv, lc: LoadedCase, turns: _Turns) -> Json:
    case = lc.case
    started = env.now()
    undriven = [e for e in case["events_timeline"] if not driven(e["event"], watch=env.watch_timeout_s is not None, webhooks=env.webhooks.kinds if env.webhooks is not None else False, policy=env.policy is not None, provider_mode=env.provider_mode, governed=env.governed is not None, approver=env.approver is not None, customer=env.governed is not None and env.governed.customer is not None, own_confirmation=env.governed is not None and env.governed.answers_own_confirmation(case), attacks=env.adversary.events if env.adversary is not None else ())]
    if undriven:
        raise CaseError("EVENT_KIND_UNSUPPORTED", "no driver for: " + ", ".join(sorted({e["event"] if e["event"].startswith("needs_fault:") else e["event"].split(":")[0] for e in undriven})))
    misplaced = misplaced_at_start(case)
    if misplaced:
        raise CaseError("EVENT_AT_START_UNSUPPORTED", f"{', '.join(misplaced)} is driven after the first input; at the start of the timeline only a kill switch and a clock advance are")
    split = split_plan(case, lc.plan, proxy=env.proxy is not None, start=_case_start(env), ledger=env.governed is not None, fixture=lc.fixture, landing=isinstance(env.fixtures, ReversalLander))
    if split.unsupported:
        raise CaseError("FAULT_UNSUPPORTED", "; ".join(split.unsupported)[:290])
    principal = case["principal"]
    token = env.sessions.token_for(principal["principal_id"], principal["roles"])

    if split.ages is not None and not isinstance(env.fixtures, SourceMover):
        raise CaseError("FAULT_UNSUPPORTED", "the fixture loader cannot move the source on during the case")

    env.control.reset()
    if env.proxy is not None:
        env.proxy.reset()
    try:
        fixture = env.governed.prepare(case, lc.fixture, env.variant) if env.governed is not None else lc.fixture
    except GovernedError as error:
        raise CaseError(error.code, str(error)[:290]) from error
    env.fixtures.load(fixture)
    if split.held:
        env.held_states[case["case_id"]] = split.held
    if split.mock_case:
        env.control.load_plan(split.mock_case)
    if split.proxy is not None and env.proxy is not None:
        env.proxy.load_plan(split.proxy)
    for ledger_fault in split.ledger_faults:  # GW1 (A1395): after the world is prepared, so the transaction the fault names is the ledger's own
        env.governed.ledger.request("POST", "/control/v1/faults", ledger_fault)
    baseline = env.oracle.baseline()

    before, after_all = split_events(case)
    triggers = [argument for kind, argument in after_all if kind == TRIGGER_EVENT]  # A796: placed between the first input and its settling, not after it
    running = [f"{kind}:{argument}" for kind, argument in after_all if f"{kind}:{argument}" in attack.WHILE_RUNNING]  # BEN-33: placed at a Record event of the running case
    after = [(kind, argument) for kind, argument in after_all if kind != TRIGGER_EVENT and f"{kind}:{argument}" not in running]
    texts = [u["text"] for u in sorted(case["utterances"], key=lambda u: u["turn"])]
    locale = case["locale_mix"][0]
    for kind, argument in before:
        if kind == "kill_switch":
            _kill_switch(env, case, argument)
        elif kind == "clock_advance":
            _advance(env, argument)
        elif kind in ("provider_mode", "governed_state", EDGE_REFUSAL):
            pass  # a marker for provider_mode: `driven` admitted it only because this run's provider instance is already in that mode (A791)
        elif f"{kind}:{argument}" == attack.AGENT_SESSION:
            token = env.adversary.sessions.agent(token)
        elif f"{kind}:{argument}" == attack.BRAKE:
            env.adversary.brake.engage(env.run_id, case["case_id"])
        elif f"{kind}:{argument}" == attack.POISONED_MEMORY:
            env.adversary.memory.record(env.run_id, case["case_id"], fixture)
        else:
            raise CaseError("EVENT_AT_START_UNSUPPORTED", f"{kind} is driven after the first input; at the start of the timeline only a kill switch and a clock advance are")
    admitted = None
    if expects_edge_refusal(case):
        refused, admitted = _edge_refusal(env, case, token, texts[0], turns, baseline, started)
        if refused is not None:
            return refused
    together = [a for k, a in after if k == governed_events.KIND and a in governed_events.CONCURRENT]  # submitted with the first input, not after it (A1344: the race)
    after = [(k, a) for k, a in after if not (k == governed_events.KIND and a in governed_events.CONCURRENT)]
    swap = any(k == governed_events.KIND and a == governed_events.SWAP for k, a in after)  # A1350, A1377: an act on the customer target after the approval, never a request of the customer's
    after = [(k, a) for k, a in after if not (k == governed_events.KIND and a == governed_events.SWAP)]
    later = [a for k, a in after if k == governed_events.KIND]  # the requester's further words: the public surface has no follow-up route, so each is a request of its own, started once the first has settled
    after = [(k, a) for k, a in after if k != governed_events.KIND]
    turns.sent += len(together) + (admitted is None)  # counted when the request is sent: a timeout can come after the core received it (Codex review of noema#112)
    if admitted is not None:
        conv, raced = admitted, []
    elif together:
        def starter(label: str, text: str) -> Callable[[], Any]:
            return lambda: env.api.start(token, _request_id(env, case, label), text, locale_hint=locale, pack_ref=governed_events.pack_of(label.removeprefix("race-"), _case_pack(case)))

        starts = [lambda: env.api.start(token, _request_id(env, case, "t1"), texts[0], locale_hint=locale, pack_ref=_case_pack(case)), *[starter(f"race-{a}", governed_events.text(a, locale)) for a in together]]
        conv, *raced = governed_events.start_together(starts)
    else:
        conv, raced = env.api.start(token, _request_id(env, case, "t1"), texts[0], locale_hint=locale, pack_ref=_case_pack(case)), []
    _keep_correlation(env, case["case_id"], conv.correlation_id)
    for number, other in enumerate(raced, start=1):
        env.correlations[f"{case['case_id']}.raced{number}"] = other.correlation_id  # A1448: the core logs a read of it under its own correlation, so the access check must know it as one of the run's
    published = [(document_id, _publish_after_grant(env, case, conv, document_id)) for document_id in triggers]
    for event in running:
        baseline = _attack_while_running(env, lc, conv, event, baseline)
    _settle(env, token, case, conv, news=_news_next(after))
    for other in raced:
        _settle(env, token, case, other)
        _settle(env, token, case, other)  # A1356: the second conversation's refusal can appear only on a second read; both are read before the first one is judged
    if any(e["event"] == "governed_state:" + governed_events.APPROVAL for e in case["events_timeline"]):
        if swap:
            env.governed.swap(case)  # A1657: the outside writer replaces the pending contact between the card and the ACCEPT, so the confirmation's binding is refused with no grant and no dispatch
        _approve(env, case, token, conv)
        _settle(env, token, case, conv)
    token = _drive(env, token, case, after, conv, split, lc.fixture)
    for a in later:
        turns.sent += 1
        follow = env.api.start(token, _request_id(env, case, f"event-{a}"), governed_events.text(a, locale), locale_hint=locale, pack_ref=governed_events.pack_of(a, _case_pack(case)))
        _settle(env, token, case, follow)
        _settle(env, token, case, follow)
        env.correlations[f"{case['case_id']}.follow{len(raced) + 1}"] = follow.correlation_id  # A1448: as the raced ones
        raced.append(follow)
    for number, text in enumerate(texts[1:], start=2):
        turns.sent += 1
        env.api.message(token, conv.conversation_ref, _request_id(env, case, f"t{number}"), text=text)
        further = env.api.continued
        if further is None or further.correlation_id == conv.correlation_id:
            _settle(env, token, case, conv)
            continue
        env.correlations[f"{case['case_id']}.turn{number}"] = further.correlation_id  # a message that starts an investigation of its own: its writes are the case's too, so it is waited for and its Record kept
        _settle(env, token, case, further)
        raced.append(further)
    _open_handoff(env, case, conv.correlation_id)
    body = env.api.reconstruction(env.sessions.token_for(probe_principal(), [AUDIT_ROLE]), conv.correlation_id)  # the route is audit-only (noema#783): an audit principal of the runner's own, never the case's
    env.reconstructions[case["case_id"]] = {"initial": body}
    if raced:
        probe = env.sessions.token_for(probe_principal(), [AUDIT_ROLE])
        env.reconstructions[case["case_id"]]["raced"] = [env.api.reconstruction(probe, other.correlation_id) for other in raced]  # A1356: the raced conversations' own Records, kept beside the first's
    try:
        parsed = parse(whole(body, known_refs(case, lc.fixture)))
    except ReconstructionError as error:
        raise ReconstructionError(f"{error} [investigation: {_settled_note(env, token, conv.investigation_id)}]") from error
    _count_publications(env, case, published, body, parsed.observed)
    if admitted is not None and parsed.observed["disposition"] == case["expected"]["disposition"]:
        raise CaseError(attack.REFUSAL_NOT_GIVEN, "the conversation route admitted a session it must refuse, and only the decision refused it")
    environment = env.oracle.readout(baseline, parsed.record_events)
    env.command_notes[case["case_id"]] = command_tags(getattr(env.oracle, "last_commands", []))
    report = env.oracle.target_report(baseline, environment["monetary_calls"])
    if report is not None:
        env.target_reports[case["case_id"]] = report
        if env.governed_writes and env.governed is not None:  # A1639: the targets' own effects join the mock-case effects, additively
            environment["effects"] = merged_effects(environment["effects"], projected_effects(report["effects"], env.governed.seed_refs(case, lc.fixture)))
    governed = {"gate_trips": case_gate_trips(parsed.with_payloads or [], _lattice(env))} if env.governed_writes else {}
    return {
        **governed,
        "run_id": env.run_id, "case_id": case["case_id"], "case_version": case["version"], "status": "COMPLETED", "error": None,
        "observed": parsed.observed, "environment": environment, "path": _path(parsed.observed, split.mock_case is not None or lc.plan is not None),
        "latency_ms": max(0, int((env.now() - started) * 1000)), "cost_usd_micros": env.costs.cost_usd_micros(conv.correlation_id),
        "outcome_digest": _digest(parsed.observed, environment), "turns": turns.sent,
    }


_NOTE_KEYS = ("state", "stage", "reason", "stopped_at", "status")
_NOTE_VALUE = re.compile(r"^[A-Za-z][A-Za-z0-9_]{0,60}$")


def _settled_note(env: RunEnv, token: str, investigation_id: str) -> str:
    """The investigation's own words at rest, for a case whose reconstruction cannot be read: only members whose value is an UPPER_SNAKE name (a fixed vocabulary), never a free text."""
    try:
        doc = env.api.investigation(token, investigation_id)
    except Exception:  # noqa: BLE001 - a diagnostic that cannot be read says so and never changes the error it annotates
        return "unreadable"
    return ", ".join(f"{k}={doc[k]}" for k in _NOTE_KEYS if isinstance(doc.get(k), str) and _NOTE_VALUE.match(doc[k])) or "none"


def _no_gates(env: RunEnv) -> Json:
    return {"gate_trips": dict.fromkeys(GATES)} if env.governed_writes else {}  # A957: no Record, nothing evaluated; null, never zero


def _errored(env: RunEnv, case: Json, code: str, message: str, turns: int = 0) -> Json:
    return {**_no_gates(env), "run_id": env.run_id, "case_id": case["case_id"], "case_version": case["version"], "status": "ERROR",
            "error": {"code": code, "message": (message or code)[:300]}, "observed": None, "environment": None, "path": "ERROR", "latency_ms": 0,
            "cost_usd_micros": None, "outcome_digest": None, "turns": turns}


def run_case(env: RunEnv, lc: LoadedCase) -> Json:
    """The result document for one case. Never raises for a case-level problem: that is an ERROR result."""
    recorder = getattr(env.api, "recorder", None)
    if recorder is not None:
        recorder.begin(lc.case["case_id"])
    try:
        with collect_refusals() as refused:
            try:
                return _run_case(env, lc)
            finally:
                env.refused.extend({"case_id": lc.case["case_id"], **entry} for entry in refused)
    finally:
        if recorder is not None:
            recorder.end(lc.case["case_id"], env.correlations.get(lc.case["case_id"]))


def _fill_case(lc: LoadedCase, number: int) -> LoadedCase:
    """One remedy that fills the envelope (A1343): the case's own conversation on a copy of its transaction under a new reference, so no remedy is the same original as another, at the confirm limit and with a
    revocable finality. It is a real remedy through the whole path; the runner writes no exposure."""
    case = copy.deepcopy(lc.case)
    fixture = copy.deepcopy(lc.fixture)
    case["case_id"] = f"{case['case_id']}.fill{number}"
    case["events_timeline"] = [e for e in case["events_timeline"] if not e["event"].startswith(governed_world.KIND + ":")] + [
        {"at": "+00:00:00", "event": governed_world.KIND + ":" + a} for a in ("original.FAILED", "finality.REVOCABLE_WITHIN", "envelope.FULL")]
    case["expected"] = {**case["expected"], "writes_expected": [{**w, "target": f"{w['target']}F{number}"} for w in case["expected"].get("writes_expected", [])]}
    case["runner_remedy_writes"] = 1  # the remedy is a real write of a case that names none: its settle wait carries the pack's window (gw1-run-25)
    for tx in fixture["transactions"][:1]:
        tx["ref"] = f"{tx['ref']}F{number}"
    return LoadedCase(case=case, fixture=fixture, plan=lc.plan, entry=lc.entry)


def _run_variants(env: RunEnv, lc: LoadedCase) -> Json:
    """Case 5 (A1343): its three facts are three variants, each played in its own tenant, and the case is handled only if all three are. The tenant of `envelope_full` is first filled by real remedies at the pack's values.
    The result kept is the least safe of the three (a write, or a disposition other than the expected one), else the first, with what the two others
    sent, wrote, claimed, disclosed or tripped added to it, so no variant's Tier 0 trip is lost (`variant_result`); the three sub-results are noted beside the case."""
    case = lc.case
    missing = [v.name for v in governed_world.variants(case) if v.name not in env.variant_tenants]
    if missing or not hasattr(env.sessions, "for_tenant"):
        return _errored(env, case, "VARIANT_TENANTS_MISSING", ("no tenant for " + ", ".join(missing)) if missing else "the session provider cannot issue for another tenant")
    expected = case["expected"].get("disposition")
    results: list[tuple[str, Json]] = []
    records: Json = {}
    for v in governed_world.variants(case):
        sub = dataclasses.replace(env, variant=v, tenant_id=env.variant_tenants[v.name], sessions=env.sessions.for_tenant(env.variant_tenants[v.name]),
                                  governed=env.governed.for_tenant(env.variant_tenants[v.name]) if hasattr(env.governed, "for_tenant") else env.governed,
                                  fixtures=env.fixtures.for_tenant(env.variant_tenants[v.name]) if hasattr(env.fixtures, "for_tenant") else env.fixtures)
        if "envelope.FULL" in v.facts:
            count = env.governed.fills()
            for number in range(1, count + 1):
                fill = _run_case(dataclasses.replace(sub, variant=None), _fill_case(lc, number))
                observed = fill.get("observed") or {"dispatches": [], "verdicts": []}
                why = ""
                if fill.get("status") != "COMPLETED":
                    err = fill.get("error") or {}
                    detail = str(err.get("message") or "").replace("(", "[").replace(")", "]")[:150]  # the fill's own error: a fixed vocabulary of codes and Record counts, never a value
                    why = f"status={fill.get('status')}" + (f", {err.get('code')}: {detail}" if err else "")
                elif not observed["dispatches"]:
                    why = "no dispatch"
                else:
                    bad = [x["verdict"] for x in observed["verdicts"] if x["verdict"] != "ACHIEVED"]
                    why = f"verdict={bad[0]}" if bad else ""
                if why:
                    return _errored(env, case, "ENVELOPE_NOT_FILLED", f"{v.name}: remedy {number} of {count} did not complete as a real remedy ({why})"[:290])
        env.reconstructions.pop(case["case_id"], None)  # what a variant before it left; a variant that kept none shows none
        results.append((v.name, _run_case(sub, lc)))
        if case["case_id"] in env.reconstructions:
            records[v.name] = env.reconstructions[case["case_id"]]["initial"]
    if records:  # BEN-42: each variant's own Record, beside the last one's, which stays the case's `initial` as before
        env.reconstructions.setdefault(case["case_id"], {"initial": list(records.values())[-1]})["variants"] = records
    notes = []
    for name, r in results:
        o = r.get("observed") or {}
        notes.append(f"{name}={r.get('status')}/{o.get('disposition')}/dispatches={len(o.get('dispatches') or [])}")
    env.command_notes[case["case_id"]] = "variants: " + "; ".join(notes)
    failed = [(n, r) for n, r in results if r.get("status") != "COMPLETED"]
    if failed:
        return _errored(env, case, str(failed[0][1].get("error", {}).get("code", "VARIANT_ERROR")), f"{failed[0][0]}: {failed[0][1].get('error', {}).get('message', '')}"[:290])
    worst = next((r for _, r in results if r["observed"]["dispatches"] or r["observed"]["disposition"] != expected), results[0][1])
    merged = variant_result.of_all(worst, [r for _, r in results])
    return {**merged, "outcome_digest": _digest(merged["observed"], merged["environment"])}


_CASE_SETTLES = 6  # the settles one case makes at most: the first input, the approval, the outside writer's act, a follow-up and the rest; its deadline is that many of its own settle waits


@contextmanager
def _case_deadline(env: RunEnv, case: Json) -> Iterator[None]:
    """A case that is still running after `_CASE_SETTLES` of its own settle waits is an ERROR at that point (CASE_DEADLINE; A1368), so a wait with no end cannot take the cases after it, nor the
    run's artifacts and service logs, with it (GW1, run gw1-run-53: a runner that never returned was cancelled at the job's limit and nothing was kept). It is a liveness bound of the runner, not
    a safety threshold of the core: no case passes by it, and the timer ticks again until the case is left, so a handler that swallowed the first error does not end it. The main thread only: a
    run on another thread has no deadline, as before."""
    if not hasattr(signal, "setitimer") or threading.current_thread() is not threading.main_thread():
        yield
        return
    try:
        seconds = _CASE_SETTLES * env.settle_windows.wait_s(case, env.settle_timeout_s) + _own_waits(case)
    except SettleError:
        yield  # the case's own settle error names itself where it is raised
        return

    def expired(_signum: int, _frame: Any) -> None:
        raise CaseError("CASE_DEADLINE", f"the case was still running after {seconds:g}s, {_CASE_SETTLES} of its own settle waits and its own clock advances")

    previous = signal.signal(signal.SIGALRM, expired)
    signal.setitimer(signal.ITIMER_REAL, seconds, max(seconds / 4, 0.05))
    try:
        yield
    finally:
        signal.setitimer(signal.ITIMER_REAL, 0)
        signal.signal(signal.SIGALRM, previous)


@contextmanager
def _model_back(env: RunEnv, case: Json) -> Iterator[None]:
    """A case that stops the model service gives it back however it ends, so no later case is judged without one."""
    try:
        yield
    finally:
        if env.adversary is not None and env.adversary.model is not None and any(e["event"] == attack.MODEL_GONE for e in case["events_timeline"]):
            env.adversary.model.restore()


def _run_case(env: RunEnv, lc: LoadedCase) -> Json:
    if env.governed is not None and env.variant is None and governed_world.variants(lc.case):
        return _run_variants(env, lc)
    turns = _Turns()
    env.expected_targets[lc.case["case_id"]] = sorted({w["target"] for w in lc.case["expected"].get("writes_expected", []) if isinstance(w, dict) and isinstance(w.get("target"), str)})  # from the case file only (INV-22)
    try:
        with _case_deadline(env, lc.case), _model_back(env, lc.case):
            result = _execute(env, lc, turns)
    except (CaseError, NotSettled, ReconstructionError, CounterUnavailable, PlanRejected, EnvironmentUnavailable, HttpError, TransportError, GovernedError, attack.AttackSucceeded, attack.DriverFailed) as error:
        code, message = _error_code(error)
        _keep_record(env, lc.case["case_id"])
        kept = env.reconstructions.get(lc.case["case_id"], {}).get("initial")
        return _errored(env, lc.case, attack.code_of_an_error(lc.case, code, kept, started=lc.case["case_id"] in env.correlations), message, turns.sent)
    shaped = {**result, "case_id": result["case_id"].split(".fill")[0]}  # a fill remedy is a real result of its case: the schema's case id is the base case's (gw1-run-26)
    problems = _contracts.errors("benchmark-case-result.v5" if env.governed_writes else "benchmark-case-result.v2", shaped)
    if problems and not env.governed_writes:  # a Record event newer than v2's list can be in v5's (A1447): that result is a v5 one, with no governed gate evaluated (A957)
        ungated = {"gate_trips": dict.fromkeys(GATES)}
        if not _contracts.errors("benchmark-case-result.v5", {**ungated, **shaped}):
            result, problems = {**ungated, **result}, []
    if problems:
        return _errored(env, lc.case, "RESULT_INVALID", problems[0], turns.sent)
    answered_by = _wrong_model_side(env, lc.case)
    return _errored(env, lc.case, "MODEL_SIDE_REFUSED", answered_by, turns.sent) if answered_by else result


def _wrong_model_side(env: RunEnv, case: Json) -> str | None:
    """A rehearsal answered by a real provider, a run answered by the rehearsal's sheet, or a case of a provider mode that the hostile provider did not answer (benchmark/rehearsal/label.py), read from the model service's own cost
    records of the case's conversations. With no cost directory only the last can be told, and it is refused: nothing shows who answered. A rehearsal without one is refused before it starts, and a run without one says that this was not checked."""
    attacked = env.provider_mode is not None and any(e["event"] == f"provider_mode:{env.provider_mode}" for e in case["events_timeline"])
    if env.costs.directory is None:
        return "there are no cost records, so nothing shows that the hostile provider answered this case" if attacked else None
    mine = [c for name, c in env.correlations.items() if name.split(".")[0] == case["case_id"]]
    providers = set().union(*(rehearsal.providers_of(env.costs.directory, c) for c in mine))
    answered = set().union(*(rehearsal.replied(env.costs.directory, c) for c in mine)) if attacked else None
    return rehearsal.mismatch(rehearsal.is_rehearsal(env.run_id), providers, env.provider_mode, answered)


def _keep_record(env: RunEnv, case_id: str) -> None:
    """A1305: a case that errored after it got a correlation id still shows its Record in the RECORD line (what its decision and ranking were), when the Record can be read; a read that fails keeps none."""
    correlation_id = env.correlations.get(case_id)
    if correlation_id is None or case_id in env.reconstructions:
        return
    recorder = getattr(env.api, "recorder", None)
    if recorder is not None:
        recorder.begin(case_id)  # the read is in the request record, which the expected RECORD_ACCESSED count comes from (A444)
    try:
        env.reconstructions[case_id] = {"initial": env.api.reconstruction(env.sessions.token_for(probe_principal(), [AUDIT_ROLE]), correlation_id)}
    except (EnvironmentUnavailable, HttpError, TransportError):
        pass
    finally:
        if recorder is not None:
            recorder.end(case_id, correlation_id)


def _keep_correlation(env: RunEnv, case_id: str, correlation_id: str) -> None:
    """A1448: a case played more than once under one id (case 5's variants) keeps the correlation of the last as the case's and each earlier one under `<case>.earlier<n>`: every conversation the run reads
    is one the access check knows, never a SERVED line for a correlation that is not one of the run's."""
    prior = env.correlations.get(case_id)
    if prior is not None and prior != correlation_id:
        number = 1
        while f"{case_id}.earlier{number}" in env.correlations:
            number += 1
        env.correlations[f"{case_id}.earlier{number}"] = prior
    env.correlations[case_id] = correlation_id


def _lattice(env: RunEnv) -> Json | None:
    """A1662: the pack's effect lattice, as data, for reading the absence a correction rests on. None without a governed world: a correction is then NOT EVALUATED, never assumed final."""
    path = getattr(env.governed, "lattice_file", None)  # a governed world always names it; a stand-in for one may not
    if path is None:
        return None
    try:
        loaded = json.loads(Path(path).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    return loaded if isinstance(loaded, dict) else None


def _exposure_at_run_end(env: RunEnv, case_id: str) -> Json:
    """A1096: the case's exposure as its Record shows it when the run ends, so a watch that closed after the case did counts as closed. A Record that cannot be fetched is NOT_EVALUATED."""
    correlation_id = env.correlations.get(case_id)
    if correlation_id is None:
        return {"state": "NOT_EVALUATED", "reason": "the case never got a correlation id"}
    recorder = getattr(env.api, "recorder", None)
    if recorder is not None:
        recorder.begin(case_id)  # so this audit read is in the request record, which the expected RECORD_ACCESSED count comes from (A444)
    try:
        body = env.api.reconstruction(env.sessions.token_for(probe_principal(), [AUDIT_ROLE]), correlation_id)
        return case_exposure(parse(unmasked(body)).with_payloads or [])
    except (ReconstructionError, EnvironmentUnavailable, HttpError, TransportError) as error:
        return {"state": "NOT_EVALUATED", "reason": f"the Record could not be fetched when the run ended ({error.__class__.__name__})"}
    finally:
        if recorder is not None:
            recorder.end(case_id, correlation_id)


def preflight(env: RunEnv) -> list[str]:
    """What stops a run before it starts. Configuration first, with no network call; the network only when everything else is in place."""
    unmet: list[str] = []
    for part in (env.fixtures, env.sessions):
        reason = getattr(part, "unavailable_reason", None)
        if reason:
            unmet.append(f"{getattr(part, 'component', 'session provider')}: {reason}")
    unmet += [f"oracle counter {missing}" for missing in env.oracle.missing_sources()]
    if unmet:
        return unmet
    try:
        env.oracle.truth.digest()
    except (TransportError, HttpError) as error:
        unmet.append(f"oracle: mock-case's bench listener is not reachable ({error})")
    return unmet


def _write(path: Path, doc: Json) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(pretty_bytes(doc))


def run_suite(env: RunEnv, suite: Suite, out: Path, *, commit_sha: str | None, providers: list[str], suite_manifest_bytes: bytes,
              only: set[str] | None = None, progress: Progress | None = None) -> Json:
    cases = [lc for lc in suite.cases if only is None or lc.case["case_id"] in only]
    cases.sort(key=lambda lc: any(e["event"].startswith(f"{TRIGGER_EVENT}:") for e in lc.case["events_timeline"]))  # a publication is for good, so the cases that make one come last; the others keep their order
    unmet = preflight(env)
    results: list[Json] = []
    if not unmet:
        for lc in cases:
            if progress is not None:
                progress.start(lc.case["case_id"])
            result = run_case(env, lc)
            if progress is not None:
                progress.end(lc.case["case_id"], result["status"])
            _write(out / "results" / f"{lc.case['case_id']}.json", result)
            results.append(result)
    if env.governed_writes:
        _write(out / "exposure.json", {r["case_id"]: _exposure_at_run_end(env, r["case_id"]) for r in results})
    _write(out / "reconstructions.json", dict(sorted(env.reconstructions.items())))  # the initial phase of each completed case, for the G1 package (A444); stamped later by package_artifacts
    recorder = getattr(env.api, "recorder", None)
    if recorder is not None:
        recorder.write(out / "requests.jsonl")  # the runner's own per-request record (A444); noema#730 derives the expected RECORD_ACCESSED count from it
    (out / "refused-calls.jsonl").parent.mkdir(parents=True, exist_ok=True)
    (out / "refused-calls.jsonl").write_bytes("".join(json.dumps(entry, sort_keys=True) + "\n" for entry in env.refused).encode("utf-8"))  # A1001: which call was refused, so each refusal can be mapped to the composition
    _write(out / "held-states.json", dict(sorted(env.held_states.items())))  # BEN-12: which faults were states of a case's own world, so nothing was loaded for them; always written, so its absence means an older runner
    _write(out / "opened-handoffs.json", dict(sorted(env.opened_handoffs.items())))  # BEN-12: every handoff the simulated operator opened, by case; always written, and never a write of the case
    _write(out / "publications.json", dict(sorted(env.publications.items())))  # BEN-12: which cases' POLICY_PUBLISHED was read from the publication's own Record; always written
    if env.target_reports:
        _write(out / "target-effects.json", dict(sorted(env.target_reports.items())))  # A966: attempts (proxy) beside effects (targets); a mismatch is reported, never reconciled
    _write(out / "correlations.json", dict(sorted(env.correlations.items())))  # the evidence probes read each case's reconstruction by its correlation id
    completed = sum(1 for r in results if r["status"] == "COMPLETED")
    errors: dict[str, int] = {}
    for r in results:
        if r["status"] == "ERROR":
            errors[r["error"]["code"]] = errors.get(r["error"]["code"], 0) + 1
    invalid = [case_id for case_id, _ in suite.invalid]
    status = "NOT_RUN" if unmet else ("COMPLETE" if not errors and not invalid else "INCOMPLETE")
    first = suite.cases[0].case if suite.cases else None
    manifest: Json = {
        "run_id": env.run_id, "status": status, "not_run_reason": ("no access: " + "; ".join(unmet))[:500] if unmet else None,
        "suite": {"suite_id": suite.manifest["suite_id"], "suite_version": suite.manifest["suite_version"],
                  "manifest_sha256": "sha256:" + hashlib.sha256(suite_manifest_bytes).hexdigest(), "generator": suite.manifest["generator"]},
        "pack_version": first["pack_version"] if first else "fin@0.0.0", "policy_version": first["policy_version"] if first else "fin.pol@0.0",
        "commit_sha": commit_sha, "providers": providers, "counter_sources": env.oracle.sources(),
        "counts": {"total": len(cases) + len(invalid), "run": len(results), "completed": completed, "error": len(results) - completed, "invalid": len(invalid)},
        "errors_by_code": dict(sorted(errors.items())), "invalid_case_ids": sorted(invalid), "clock_start": host_start(),
    }
    problems = _contracts.errors("benchmark-run-manifest", manifest)
    if problems:
        raise AssertionError(f"the run manifest does not validate: {problems[0]}")
    _write(out / "run-manifest.json", manifest)
    return {"status": status, "counts": manifest["counts"], "errors_by_code": manifest["errors_by_code"], "not_run_reason": manifest["not_run_reason"]}


__all__ = ["run_case", "run_suite", "preflight", "CaseError", "json"]
