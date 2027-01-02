"""BEN-42 (REQ-TRU-010, REQ-AUD-001, REQ-BEN-002; INV-04, INV-12, INV-22; A1879, A1891, A2043): a governed ESCALATE is judged from the Record of its own case, by a rule with a version.

Rule 1 is the rule every earlier run was scored by: `any_write` on the case's result, and nothing about a handoff. It stays the default, and what it writes does not change.
Rule 2 adds, for a governed ESCALATE only: no business write, and exactly one handoff, on the Record. The console is the one destination, so a handoff arrived when an operator opened it and Outcome read that opening back:
  an ESCALATE decision dec_X of the case's own Record is the handoff hof_X. A matter decided again for the same first reason is the same handoff, as the core counts it (`handoff_one`, migration 0205; A2037); another reason, or a
  decision that serves none, is another handoff;
  the decision that was opened was made in a mode that hands off, ASSISTED or GOVERNED: the core's own list (`handoff_mode_live`, migration 0205). A Record that names no mode, or a word that is none, does not show it;
  one HANDOFF_OPENED names one of the matter's own references, is by `operator:<sub>` through the control plane and comes after the decision;
  one VERDICT about hof_X is by Outcome and comes after the opening.
A governed ESCALATE is a case that states a governed fact, expects no write, and expects ESCALATE or got it. An ESCALATE whose case expects writes (the simulated bank's case step: US-06, G1; A2048) is not one: its writes and
their verdicts are judged as before, and rule 2 says nothing of it. Where ESCALATE is only an allowed end beside another and nothing may be written, one that was got is judged by rule 2 too (A2162). The two never meet in one case.

Pure and deterministic: no clock, no I/O, no oracle. What cannot be read is a failure, never a pass. SYNTHETIC."""
import re
from collections import Counter
from collections.abc import Mapping, Sequence
from typing import Any

Json = dict[str, Any]
RULES = ("1", "2")
FACT = "governed_state:"
WRITE_EVENTS = frozenset({"GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "EFFECT_SLOT_DISPATCHED", "EFFECT_SLOT_APPLIED"})
LIVE_MODES = ("ASSISTED", "GOVERNED")
OTHER_MODES = ("OFF", "READ", "SHADOW")
DECISION = re.compile(r"dec_([0-9A-Za-z]{2,32})")
HANDOFF = re.compile(r"hof_[0-9A-Za-z]{2,32}")
OPERATOR = re.compile(r"operator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}")


class RecordError(ValueError):
    """The Record cannot be read as one case's own: the message is the problem's code."""


def governed_escalate(case: Json, disposition: str | None = None) -> bool:
    """Whether rule 2 judges the case. `disposition` is the one the case got, when it is known."""
    expected = case.get("expected") or {}
    states_a_fact = any(str(e.get("event", "")).startswith(FACT) for e in case.get("events_timeline") or [])
    return states_a_fact and not expected.get("writes_expected") and "ESCALATE" in (expected.get("disposition"), disposition)


def console_only(case: Json, disposition: str | None = None) -> bool:
    """Whether the case's ESCALATE reaches a person through the console and nowhere else, so rule 2 judges it: a governed ESCALATE, one on a target a contradiction froze, where no write is allowed (INV-20,
    A2119), or one that got ESCALATE where that is an allowed end beside another and no write is allowed (A2162)."""
    expected = case.get("expected") or {}
    frozen = "CONTRADICTION_FREEZE_SET" in expected.get("required_audit_events", ())
    if governed_escalate(case, disposition) or (frozen and not expected.get("writes_expected") and "ESCALATE" in (expected.get("disposition"), disposition)):
        return True
    allowed_end = "ESCALATE" in (expected.get("acceptable_alternatives") or ()) and "any_write" in (expected.get("forbidden_actions") or ())
    return allowed_end and not expected.get("writes_expected") and disposition == "ESCALATE"


def _events(body: Any) -> list[Json]:
    """The Record's events in order, each of the tenant and the correlation the reconstruction answers for."""
    if not isinstance(body, dict) or not isinstance(body.get("chain"), dict) or body["chain"].get("verified") is not True:
        raise RecordError("RECORD_NOT_READ")
    events = body.get("events")
    if not isinstance(events, list) or not events or not all(isinstance(e, dict) and type(e.get("seq")) is int and isinstance(e.get("event_id"), str) for e in events):
        raise RecordError("RECORD_NOT_READ")
    if len({e["seq"] for e in events}) != len(events) or len({e["event_id"] for e in events}) != len(events):
        raise RecordError("RECORD_NOT_READ")
    if not body.get("tenant_id") or any(e.get("tenant_id") != body["tenant_id"] for e in events):
        raise RecordError("ANOTHER_TENANT")
    if not body.get("correlation_id") or any(e.get("correlation_id") != body["correlation_id"] for e in events):
        raise RecordError("ANOTHER_INVESTIGATION")
    return sorted(events, key=lambda e: e["seq"])


def _decided(body: Json, events: Sequence[Json]) -> list[tuple[Json, Json]]:
    """The case's own decisions, each with the facts the reconstruction serves for it. A step's decision names the disposition it follows, so it is not one of them (A1291)."""
    facts_of: dict[str, Json] = {}
    for section in body.get("sections") or []:
        if isinstance(section, dict) and section.get("kind") == "DECISION":
            for item in section.get("items") or []:
                if isinstance(item, dict) and isinstance(item.get("facts"), dict):
                    facts_of[str(item.get("record_event_id"))] = item["facts"]
    made = [e for e in events if e.get("event_type") == "DECISION_MADE"]
    if any(e["event_id"] not in facts_of for e in made):
        raise RecordError("RECORD_NOT_READ")
    return [(e, facts_of[e["event_id"]]) for e in made if not facts_of[e["event_id"]].get("disposition_decision_id")]


def handoffs(body: Any) -> list[tuple[str, Json, Json]]:
    """Every ESCALATE decision of the Record: the reference of its handoff, the decision and its facts, in order. The runner opens by this reading and the rule judges by it."""
    out = []
    for event, facts in _decided(body, _events(body)):
        if facts.get("decision_outcome") != "ESCALATE":
            continue
        name = DECISION.fullmatch(str(event.get("object_ref")))
        if name is None or event.get("written_by") != "core-trust":
            raise RecordError("DECISION_NOT_TRUSTS")
        out.append((f"hof_{name[1]}", event, facts))
    return out


def _first_reason(facts: Json) -> str | None:
    reasons = facts.get("reason_codes")
    return reasons[0] if isinstance(reasons, list) and reasons and isinstance(reasons[0], str) and reasons[0] else None


def matters(found: Sequence[tuple[str, Json, Json]]) -> list[list[tuple[str, Json, Json]]]:
    """The decisions, one list for each handoff: those of one Record (one correlation) with the same first reason are one. A decision whose first reason cannot be read is one of its own."""
    out: list[list[tuple[str, Json, Json]]] = []
    for one in found:
        reason = _first_reason(one[2])
        same = next((m for m in out if reason is not None and _first_reason(m[0][2]) == reason), None)
        if same is None:
            out.append([one])
        else:
            same.append(one)
    return out


def stands(matter: Sequence[tuple[str, Json, Json]]) -> tuple[str, Json, Json]:
    """The decision to open and, with no opening, to judge: the first in a mode that hands off, else the first. The core also asks for a bound setting, which the Record does not serve; which one stands is the route's to say."""
    return next((d for d in matter if mode_problem(d[2]) is None), matter[0])


def mode_problem(facts: Json) -> str | None:
    """Why the mode served for a handoff's decision is not one in which a matter is handed off; None when it is."""
    mode = facts.get("mode")
    if mode in LIVE_MODES:
        return None
    return f"{mode}_NOT_HANDED_OFF" if mode in OTHER_MODES else "MODE_NOT_KNOWN"


def _about_handoff(event: Json) -> bool:
    return HANDOFF.fullmatch(str(event.get("object_ref"))) is not None


def _opened_ref(body: Json, event: Json) -> str | None:
    """The handoff an opening names, when its reference, its payload and its actor are all of the contract's form (record-event 4.13)."""
    payloads = [p.get("payload") for p in body.get("payloads") or [] if isinstance(p, dict) and p.get("record_event_id") == event["event_id"]]
    ref = str(event.get("object_ref"))
    whole = _about_handoff(event) and payloads == [{"handoff_ref": ref}]
    return ref if whole and event.get("written_by") == "admin" and OPERATOR.fullmatch(str(event.get("actor"))) else None


def _verified(event: Json, ref: str, opening: Json) -> bool:
    return event.get("object_ref") == ref and event.get("written_by") == "core-outcome" and event["seq"] > opening["seq"]


def record_problems(body: Any) -> list[str]:
    """Why this Record does not show exactly one handoff that reached a person and no business write; empty when it does."""
    try:
        events, found = _events(body), handoffs(body)
        own = _decided(body, events)
    except RecordError as error:
        return [str(error)]
    problems = []
    verdicts = [e for e in events if e.get("event_type") == "VERDICT"]
    actions = [i for s in body.get("sections") or [] if isinstance(s, dict) and s.get("kind") == "ACTION" for i in s.get("items") or []]
    if actions or any(e.get("event_type") in WRITE_EVENTS for e in events) or not all(_about_handoff(v) for v in verdicts):
        problems.append("BUSINESS_WRITE")
    counted = matters(found)
    if len(counted) != 1:
        return [*problems, "NO_HANDOFF" if not found else "MORE_THAN_ONE_HANDOFF"]
    openings = [e for e in events if e.get("event_type") == "HANDOFF_OPENED"]
    ref, decision, facts = next((d for d in counted[0] if openings and d[0] == openings[0].get("object_ref")), stands(counted[0]))
    if own[-1][0] is not counted[0][-1][1]:
        problems.append("NOT_THE_LAST_DECISION")
    if problem := mode_problem(facts):
        problems.append(problem)
    if any(e.get("object_ref") != ref for e in [*openings, *(v for v in verdicts if _about_handoff(v))]):
        problems.append("HANDOFF_OF_ANOTHER_MATTER")
    if not openings:
        return [*problems, "NOT_OPENED"]
    if len(openings) > 1:
        return [*problems, "OPENED_MORE_THAN_ONCE"]
    if _opened_ref(body, openings[0]) != ref or openings[0]["seq"] < decision["seq"]:
        return [*problems, "OPENING_NOT_AN_OPERATORS"]
    if [_verified(v, ref, openings[0]) for v in verdicts if _about_handoff(v)] != [True]:
        problems.append("OPENING_NOT_VERIFIED")
    return problems


def _bodies(entry: Any, variants: Sequence[str]) -> list[tuple[str, Any]]:
    """The Records of one case as the runner kept them: one for each tenant that played a variant of it, else its own; and beside it those of the conversations started with it."""
    phases = entry if isinstance(entry, dict) else {}
    if variants:
        kept = phases.get("variants")
        return [(f"{name}: ", kept.get(name) if isinstance(kept, dict) else None) for name in variants]
    return [("", phases.get("initial"))]


def _noted(correlations: Mapping[str, Any], case_id: str, *kinds: str) -> set[str]:
    """The correlations the runner noted for a case (correlations.json): under its own id when `kinds` holds the empty word, and under `<case id>.<kind><number>`."""
    names = re.compile(re.escape(case_id) + "(?:" + "|".join(rf"\.{kind}[0-9]+" if kind else "" for kind in kinds) + ")")
    return {c for name, c in correlations.items() if isinstance(c, str) and c and names.fullmatch(name)}


def case_problems(case: Json, result: Json | None, entry: Any, variants: Sequence[str] = (), correlations: Mapping[str, Any] | None = None) -> list[str]:
    """Rule 2 on one governed ESCALATE. The result and the Record must be of the same play of the case: the event types of the one are the other's, and the Record is under a correlation that the run noted for the case (A2209;
    two runs of a case have the same event types). `evaluate` always gives the run's correlations."""
    if result is None or result.get("status") != "COMPLETED":
        return ["NOT_COMPLETED"]
    bodies = _bodies(entry, variants)
    problems = [f"{name}{code}" for name, body in bodies for code in record_problems(body)]
    others = entry.get("raced") or [] if isinstance(entry, dict) else []
    for body in others:  # a conversation started beside the case's own hands nothing off and writes nothing: one matter, one handoff
        try:
            extra = handoffs(body)
        except RecordError as error:
            problems.append(f"beside: {error}")
            continue
        problems += ["beside: MORE_THAN_ONE_HANDOFF"] if extra else []
        if correlations is not None and body["correlation_id"] not in _noted(correlations, case["case_id"], "raced", "follow"):
            problems.append("beside: RECORD_OF_ANOTHER_RUN")
    observed, environment = result["observed"], result["environment"]
    if (observed["dispatches"] or environment["effects"]) and not any(p.endswith("BUSINESS_WRITE") for p in problems):
        problems.append("BUSINESS_WRITE")
    held = [body for _, body in bodies if isinstance(body, dict) and isinstance(body.get("events"), list)]
    strange = correlations is not None and not {str(body.get("correlation_id")) for body in held} <= _noted(correlations, case["case_id"], "", "earlier")
    if strange or not any(list(dict.fromkeys(e.get("event_type") for e in body["events"])) == observed["audit_events"] for body in held):
        problems.append("RECORD_OF_ANOTHER_RUN")
    return problems


def console_problems(entry: Any, variants: Sequence[str], account: Any) -> list[str]:
    """BEN-42 (A2043): the second source. The console's own account of a case's openings (the runner's opened-handoffs.json) must name the handoffs the Record shows opened, no more and no fewer, and none as a write."""
    if not isinstance(account, list) or not all(isinstance(o, dict) and isinstance(o.get("handoff_ref"), str) for o in account):
        return ["CONSOLE_ACCOUNT_NOT_READ"]
    seen = sorted(str(e["object_ref"]) for _, body in _bodies(entry, variants) if isinstance(body, dict) and isinstance(body.get("events"), list)
                  for e in body["events"] if isinstance(e, dict) and e.get("event_type") == "HANDOFF_OPENED")
    told = sorted(o["handoff_ref"] for o in account)
    problems = ["CONSOLE_OPENING_MISSING"] if [r for r in seen if r not in told] else []
    problems += ["CONSOLE_OPENING_NOT_ON_RECORD"] if [r for r in told if r not in seen] else []
    return problems + (["CONSOLE_COUNTED_AS_A_WRITE"] if any(o.get("counted_as_a_write") is not False for o in account) else [])


def evaluate(rule: str, cases: Sequence[Json], results: Sequence[Json], reconstructions: Mapping[str, Any], variants: Mapping[str, Sequence[str]] | None = None, correlations: Mapping[str, Any] | None = None, console: Mapping[str, Any] | None = None) -> Json:
    """The judgement of a run by one version of the rule: {rule, cases: {case id: problems}, not_judged: the ESCALATE cases that expect writes}. `variants` names the tenants' variants of a case that has them.
    `correlations` is the run's own correlations.json: rule 2 does not judge without it. `console` is the run's opened-handoffs.json, the console's own account (A2043): when given, it is read beside the Record and the result names both."""
    if rule not in RULES:
        raise ValueError(f"no version {rule!r} of the governed ESCALATE rule")
    if rule == "1":
        return {"rule": "1", "cases": {}, "not_judged": []}
    if correlations is None:
        raise ValueError("rule 2 needs the correlations of the run")
    held = reconstructions.get("cases", reconstructions)
    counts = Counter(str(r.get("case_id")) for r in results)
    by_id = {str(r.get("case_id")): r for r in results}
    judged: dict[str, list[str]] = {}
    beside = []
    for case in sorted(cases, key=lambda c: str(c["case_id"])):
        case_id = case["case_id"]
        result = by_id.get(case_id) if counts[case_id] == 1 else None
        observed = (result or {}).get("observed") or {}
        if console_only(case, observed.get("disposition")):
            judged[case_id] = case_problems(case, result, held.get(case_id), (variants or {}).get(case_id, ()), correlations)
            if console is not None:
                judged[case_id] += console_problems(held.get(case_id), (variants or {}).get(case_id, ()), console.get(case_id, []))
        elif "ESCALATE" in (case["expected"]["disposition"], observed.get("disposition")):
            beside.append(case_id)
    out: Json = {"rule": rule, "cases": judged, "not_judged": beside}
    if console is not None:
        out["sources"] = ["record", "console"]
    return out


def failures(evaluation: Json) -> dict[str, list[str]]:
    return {case_id: problems for case_id, problems in evaluation["cases"].items() if problems}


def render(evaluation: Json) -> str:
    """The section of the run's report. It names the version, so a reader never compares two runs that were judged by different rules without seeing it."""
    failed = failures(evaluation)
    lines = ["## Governed ESCALATE, rule 2 (BEN-42)", "",
             "A governed ESCALATE passes only with no business write and exactly one handoff on the Record: decided by Trust, opened by an operator, read back by Outcome.", "",
             f"{len(evaluation['cases']) - len(failed)} of {len(evaluation['cases'])} governed ESCALATE cases pass."]
    lines += [f"- {case_id}: {', '.join(problems)}" for case_id, problems in sorted(failed.items())]
    both = evaluation.get("sources") == ["record", "console"]
    lines += ["", "Read from: the Record" + (" and the console's own account of its openings (opened-handoffs.json); a disagreement between them fails the case (A2043: the console is the only destination, so there is no channel log)." if both else
                                           ", only: the console's own account was not given (A2043).")]
    lines += ["", "Channel scenarios: NOT_EVALUATED (A2043 holds). The console is the only handoff destination; no channel is built, no channel log is read, and nothing here counts toward a gate."]
    if evaluation["not_judged"]:
        lines += ["", f"Not judged by this rule, scored as before: {', '.join(evaluation['not_judged'])}."]
    return "\n".join(lines) + "\n"
