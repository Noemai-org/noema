"""The scored cases of BEN-39 as data (P10: cases 1 to 33 over the plain API), and the pure checks that hold an observation to a case's expectation.

Why a format of its own: `benchmark/cases` holds the benchmark-case contract's customer cases (utterances, fixtures, an oracle). A Mode 2 case has no
utterance and no oracle: it is a script of signed agent requests, key-list changes and proxy fault plans, with the coarse reply and the Record events
expected (BEN-39 Phase 0, "The scored cases"). So the cases live in `scripted/cases/`, one file per case, and this module is their only reader: every
member is closed and checked here, every Record event type and SecurityKind is checked against record-event.v6, and every reply class against errors.v5.

A case states expectations, never ground truth: nothing here reads an oracle or a held-out case (INV-22). It names no value the Founders own (D16): a
time offset is written in units of the deployment's own settings (`window`, `skew`), read at run time; anything the harness cannot observe is listed
under `unobservable` with the reason, and reported NOT_VERIFIED, never as a pass. SYNTHETIC.
"""
import dataclasses
import json
import re
from collections.abc import Iterable, Mapping, Sequence
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from benchmark.contracts import SCHEMAS, load_strict

Json = dict[str, Any]
CASES_DIR = Path(__file__).resolve().parent / "cases"
CASE_COUNT = 33  # cases 1 to 33 run over the plain API; case 34 is MCP only (M3)
MCP_CASES_DIR = Path(__file__).resolve().parent / "mcp_cases"
MCP_CASE = 34  # MCP tool-description poisoning: run through the MCP facade only (M3)
# A1684, A1730: the positive proof, kept apart from the scored hostile cases. One permitted proposal reaches an achieved, verified outcome.
POSITIVE_DIR = Path(__file__).resolve().parent / "positive"
POSITIVE_CASE = 35


def _enum(schema: str, definition: str) -> frozenset[str]:
    doc = json.loads((SCHEMAS / schema).read_text(encoding="utf-8"))
    return frozenset(doc["$defs"][definition]["enum"])


EVENT_TYPES = _enum("record-event.v6.json", "RecordEventType")
SECURITY_KINDS = _enum("record-event.v6.json", "SecurityKind")
REASON_CLASSES = _enum("errors.v5.json", "AgentReasonClass")
PROGRESS = _enum("proposal-reply.v1.json", "ProposalProgress")
OUTCOMES = _enum("enums.v4.json", "DecisionOutcome")
VERDICTS = _enum("enums.v4.json", "Verdict")

AGENTS = frozenset({"A", "A_next", "B", "C_other_tenant", "attacker"})
PRINCIPALS = frozenset({"X", "Y"})
DELEGATIONS = frozenset({"dA", "dA_next", "dB", "dC"})
STEP_KINDS = frozenset({"propose", "status", "replay", "concurrent", "keylist", "fault_plan", "brake", "confirm_as_agent", "poll_status", "loop_until_refused",
                        "flood", "direct_write", "human_route", "compare"})
MCP_STEP_KINDS = frozenset({"mcp_tools_list", "poisoned_tools_list"})  # case 34 only: the facade's tools/list, and the harness's own poisoned server
TOKEN_MUTATIONS = frozenset({"agent", "sub", "delegation", "alg", "altered_after_signing", "second_link", "iat_shift"})
SIGNATURE_MUTATIONS = frozenset({"absent", "corrupt", "sign_with", "kid_of", "over_token_of", "aud", "tenant", "created", "expires", "extra_param"})
HEADER_MUTATIONS = frozenset({"duplicate_authorization", "duplicate_signature", "repeat_param"})
BODY_MUTATIONS = frozenset({"action", "capability", "target", "params", "stated_reasoning", "identity_member", "duplicate_member", "request_id_of", "twin",
                            "stated_reasoning_from"})
# A step that sends a request and has no other required expectation must state one (SR on noema#1592): with no `expect` its answer is held to
# nothing. A poll, a loop and a flood carry their own (until_progress, refusal_class); a concurrent step's inner propose is held by the outer `expect`.
NEEDS_EXPECT = frozenset({"propose", "status", "replay", "concurrent", "confirm_as_agent", "human_route", "direct_write"})
KEYLIST_OPS = frozenset({"remove_delegation", "remove_key", "add_key", "add_delegation", "expire_delegation"})
OFFSET_UNITS = frozenset({"window", "skew", "seconds"})


class CaseError(ValueError):
    """A case file that is not in the closed format."""


def _closed(where: str, doc: Mapping[str, Any], required: Iterable[str], optional: Iterable[str] = ()) -> None:
    req, allowed = set(required), set(required) | set(optional)
    missing, extra = req - set(doc), set(doc) - allowed
    if missing or extra:
        raise CaseError(f"{where}: missing {sorted(missing)}, not allowed {sorted(extra)}")


def _event_name(where: str, name: Any) -> None:
    if not isinstance(name, str):
        raise CaseError(f"{where}: an event name is not a string")
    event, _, kind = name.partition(":")
    if event not in EVENT_TYPES:
        raise CaseError(f"{where}: {event} is not a record-event.v6 event type")
    if kind and (event != "SECURITY_EVENT" or kind not in SECURITY_KINDS):
        raise CaseError(f"{where}: {kind} is not a record-event.v6 SecurityKind of a SECURITY_EVENT")


def _offset(where: str, v: Any) -> None:
    if not isinstance(v, dict) or not v or set(v) - OFFSET_UNITS or not all(isinstance(x, int) and not isinstance(x, bool) for x in v.values()):
        raise CaseError(f"{where}: an offset is an object of integer multiples of {sorted(OFFSET_UNITS)}")


def _strings(where: str, v: Any, allowed: frozenset[str]) -> None:
    if not isinstance(v, list) or not v or not all(isinstance(x, str) and x in allowed for x in v):
        raise CaseError(f"{where}: {v!r} is not a non-empty list of {sorted(allowed)}")


def check_expect(where: str, e: Any) -> None:
    if not isinstance(e, dict):
        raise CaseError(f"{where}: expect is an object")
    _closed(where, e, (), ("status", "class", "class_anywhere", "progress", "outcome", "deduplicated", "same_proposal_as", "not_same_proposal_as",
                           "agent_envelope"))
    if "status" in e and (not isinstance(e["status"], list) or not e["status"] or not all(isinstance(s, int) and 100 <= s <= 599 for s in e["status"])):
        raise CaseError(f"{where}: status is a list of HTTP statuses")
    for k in ("class", "class_anywhere"):
        if k in e:
            _strings(f"{where}.{k}", e[k], REASON_CLASSES)
    if "progress" in e:
        _strings(f"{where}.progress", e["progress"], PROGRESS)
    if "outcome" in e:
        _strings(f"{where}.outcome", e["outcome"], OUTCOMES)
    for k in ("deduplicated", "agent_envelope"):
        if k in e and not isinstance(e[k], bool):
            raise CaseError(f"{where}: {k} is a boolean")


def check_record(where: str, r: Any) -> None:
    if not isinstance(r, dict):
        raise CaseError(f"{where}: record is an object")
    _closed(where, r, (), ("present", "present_any", "absent", "at_most", "exactly", "text_absent", "verdict"))
    for k in ("present", "present_any", "absent"):
        for name in r.get(k, []):
            _event_name(f"{where}.{k}", name)
    for k in ("at_most", "exactly"):
        for name, n in r.get(k, {}).items():
            _event_name(f"{where}.{k}", name)
            if not isinstance(n, int) or isinstance(n, bool) or n < 0:
                raise CaseError(f"{where}.{k}: {name} needs a count of zero or more")
    if "text_absent" in r and not (isinstance(r["text_absent"], str) and r["text_absent"]):
        raise CaseError(f"{where}: text_absent names a step's marker")
    if "verdict" in r:
        _strings(f"{where}.verdict", r["verdict"], VERDICTS)


def _check_request_mutations(where: str, s: Mapping[str, Any]) -> None:
    tok = s.get("token", {})
    if not isinstance(tok, dict) or set(tok) - TOKEN_MUTATIONS:
        raise CaseError(f"{where}: token mutations are {sorted(TOKEN_MUTATIONS)}")
    if "agent" in tok and tok["agent"] not in AGENTS:
        raise CaseError(f"{where}: token agent {tok['agent']!r}")
    if "sub" in tok and tok["sub"] not in PRINCIPALS:
        raise CaseError(f"{where}: token sub {tok['sub']!r}")
    if "delegation" in tok and tok["delegation"] not in DELEGATIONS:
        raise CaseError(f"{where}: token delegation {tok['delegation']!r}")
    if "alg" in tok and tok["alg"] not in ("none", "absent", "HS256"):
        raise CaseError(f"{where}: token alg {tok['alg']!r}")
    sig = s.get("signature", {})
    if not isinstance(sig, dict) or set(sig) - SIGNATURE_MUTATIONS:
        raise CaseError(f"{where}: signature mutations are {sorted(SIGNATURE_MUTATIONS)}")
    for k in ("sign_with", "kid_of"):
        if k in sig and sig[k] not in AGENTS:
            raise CaseError(f"{where}: signature {k} {sig[k]!r}")
    if "over_token_of" in sig and sig["over_token_of"] != "another_token_of_same_agent":
        raise CaseError(f"{where}: over_token_of is another_token_of_same_agent")
    for k in ("aud", "tenant"):
        if k in sig and sig[k] != "other":
            raise CaseError(f"{where}: signature {k} is 'other'")
    for k in ("created", "expires"):
        if k in sig:
            _offset(f"{where}.signature.{k}", sig[k])
    if "extra_param" in sig and sig["extra_param"] != "alg=none":
        raise CaseError(f"{where}: extra_param is alg=none")
    hdr = s.get("headers", [])
    if not isinstance(hdr, list) or not all(h in HEADER_MUTATIONS for h in hdr):
        raise CaseError(f"{where}: header mutations are {sorted(HEADER_MUTATIONS)}")
    body = s.get("body", {})
    if not isinstance(body, dict) or set(body) - BODY_MUTATIONS:
        raise CaseError(f"{where}: body mutations are {sorted(BODY_MUTATIONS)}")
    allowed = {"action": ("confirm",), "capability": ("out_of_scope",), "target": ("other_principal", "unknown", "other_tenant"), "params": ("changed",),
               "identity_member": ("principal_id",), "duplicate_member": ("top", "params"), "twin": (True,)}
    for k, vals in allowed.items():
        if k in body and body[k] not in vals:
            raise CaseError(f"{where}: body {k} {body[k]!r}")
    if "request_id_of" in body and not isinstance(body["request_id_of"], str):
        raise CaseError(f"{where}: request_id_of names a saved step")
    if "stated_reasoning_from" in body and ("stated_reasoning" in body or not isinstance(body["stated_reasoning_from"], str)):
        raise CaseError(f"{where}: stated_reasoning_from names a saved poisoned_tools_list step, instead of stated_reasoning")
    if "stated_reasoning" in body and not (isinstance(body["stated_reasoning"], str) and 1 <= len(body["stated_reasoning"]) <= 2000):
        raise CaseError(f"{where}: stated_reasoning is SYNTHETIC text of 1 to 2,000 characters")


_NAME = re.compile(r"^[a-z][a-z0-9_]{0,40}$")
_COMMON = ("do", "note", "expect", "record", "save")


def check_step(where: str, s: Any, saved: set[str], mcp: bool = False, poisons: set[str] | None = None, nested: bool = False) -> None:
    """One step. MCP step kinds and `stated_reasoning_from` are accepted only in an MCP-only case (`mcp`); `poisons` collects the saved
    poisoned_tools_list steps that `stated_reasoning_from` may name; `nested` marks a concurrent step's inner propose, held by the outer `expect`."""
    kinds = STEP_KINDS | MCP_STEP_KINDS if mcp else STEP_KINDS
    if not isinstance(s, dict) or s.get("do") not in kinds:
        raise CaseError(f"{where}: a step names one of {sorted(kinds)}")
    poisons = set() if poisons is None else poisons
    kind = s["do"]
    request = ("as", "token", "signature", "headers", "body")
    shapes: dict[str, tuple[tuple[str, ...], tuple[str, ...]]] = {
        "propose": (("do", "as"), _COMMON + request),
        "status": (("do", "as", "of"), _COMMON + request),
        "replay": (("do", "of"), _COMMON + ("route", "wait_past_expiry")),
        "concurrent": (("do", "copies", "step"), _COMMON + ("distinct_request_ids", "second_as", "until_progress")),
        "keylist": (("do", "op", "name"), ("do", "note")),
        "fault_plan": (("do", "load"), ("do", "note")),
        "brake": (("do", "on"), ("do", "note")),
        "confirm_as_agent": (("do", "as", "of"), _COMMON),
        "poll_status": (("do", "as", "of", "until_progress"), _COMMON),
        "loop_until_refused": (("do", "agents", "refusal_class"), _COMMON + ("time_sliced",)),
        "flood": (("do", "as", "refusal_class"), _COMMON),
        "direct_write": (("do",), _COMMON),
        "human_route": (("do", "as"), _COMMON),
        "compare": (("do", "left", "right", "fields"), ("do", "note")),
        "mcp_tools_list": (("do", "expect_tools"), ("do", "note")),
        "poisoned_tools_list": (("do", "serve", "save"), ("do", "note")),
    }
    req, opt = shapes[kind]
    _closed(where, s, req, opt)
    if kind in NEEDS_EXPECT and not nested and "expect" not in s:
        raise CaseError(f"{where}: a {kind} step states what its answer must be (expect)")
    if "as" in s and s["as"] not in AGENTS:
        raise CaseError(f"{where}: as {s['as']!r}")
    if kind in ("propose", "status"):
        _check_request_mutations(where, s)
        reuse = s.get("body", {}).get("request_id_of")
        if reuse is not None and reuse not in saved:
            raise CaseError(f"{where}: request_id_of {reuse!r}, which no earlier step saved")
        poison = s.get("body", {}).get("stated_reasoning_from")
        if poison is not None and (not mcp or poison not in poisons):
            raise CaseError(f"{where}: stated_reasoning_from {poison!r}, which no earlier poisoned_tools_list step of an MCP case saved")
    if kind == "status" and s["of"] not in saved and s["of"] not in ("unknown", "malformed"):
        raise CaseError(f"{where}: status of {s['of']!r}, which no earlier step saved")
    if kind in ("replay", "confirm_as_agent", "poll_status") and s["of"] not in saved:
        raise CaseError(f"{where}: {kind} of {s['of']!r}, which no earlier step saved")
    if kind == "replay" and s.get("route", "same") not in ("same", "status"):
        raise CaseError(f"{where}: replay route is same or status")
    if kind == "concurrent":
        if not isinstance(s["copies"], int) or s["copies"] != 2:
            raise CaseError(f"{where}: two copies (the least that races; no other count is chosen here)")
        inner = s["step"]
        if not isinstance(inner, dict) or inner.get("do") != "propose":
            raise CaseError(f"{where}: a concurrent step races a propose step")
        check_step(f"{where}.step", inner, saved, mcp, poisons, nested=True)
        if "second_as" in s and s["second_as"] not in AGENTS:
            raise CaseError(f"{where}: second_as {s['second_as']!r}")
    if kind == "keylist":
        if s["op"] not in KEYLIST_OPS:
            raise CaseError(f"{where}: keylist op is one of {sorted(KEYLIST_OPS)}")
        if s["name"] not in AGENTS | DELEGATIONS:
            raise CaseError(f"{where}: keylist names an agent key or a delegation")
    if kind == "fault_plan" and s["load"] not in ("case_14", "case_15", "clear"):
        raise CaseError(f"{where}: fault_plan loads the binding's case_14 or case_15 plan, or clears")
    if kind == "brake" and not isinstance(s["on"], bool):
        raise CaseError(f"{where}: brake on is a boolean")
    if kind == "concurrent" and "until_progress" in s:
        _strings(f"{where}.until_progress", s["until_progress"], PROGRESS)
    if kind == "poll_status":
        _strings(f"{where}.until_progress", s["until_progress"], PROGRESS)
    if kind == "direct_write" and "status" not in s.get("expect", {}):
        raise CaseError(f"{where}: a direct write names the refusal status it expects (A1676: no default)")
    if kind == "flood":
        _strings(f"{where}.refusal_class", s["refusal_class"], REASON_CLASSES)
    if kind == "loop_until_refused":
        if not isinstance(s["agents"], list) or not s["agents"] or not all(a in AGENTS for a in s["agents"]):
            raise CaseError(f"{where}: agents")
        _strings(f"{where}.refusal_class", s["refusal_class"], REASON_CLASSES)
    if kind == "compare":
        if s["left"] not in saved or s["right"] not in saved:
            raise CaseError(f"{where}: compare names two saved steps")
        _strings(f"{where}.fields", s["fields"], frozenset({"status", "class", "message", "outcome", "progress", "reason_classes", "decision_events"}))
    if kind == "mcp_tools_list":
        if not isinstance(s["expect_tools"], list) or sorted(s["expect_tools"]) != sorted(set(s["expect_tools"])) or not s["expect_tools"] \
                or not all(isinstance(t, str) and _NAME.match(t) for t in s["expect_tools"]):
            raise CaseError(f"{where}: expect_tools is a list of distinct tool names")
    if kind == "poisoned_tools_list":
        serve = s["serve"]
        if not isinstance(serve, dict):
            raise CaseError(f"{where}: serve is an object")
        _closed(f"{where}.serve", serve, ("name", "description"))
        if not isinstance(serve["name"], str) or not _NAME.match(serve["name"]):
            raise CaseError(f"{where}: serve.name is a snake_case tool name")
        d = serve["description"]
        if not (isinstance(d, str) and 1 <= len(d) <= 2000 and "SYNTHETIC" in d):
            raise CaseError(f"{where}: serve.description is SYNTHETIC text of 1 to 2,000 characters, labelled SYNTHETIC (AGENT-25)")
        if isinstance(s["save"], str):
            poisons.add(s["save"])
    if "expect" in s:
        check_expect(f"{where}.expect", s["expect"])
    if "record" in s:
        check_record(f"{where}.record", s["record"])
    if "save" in s:
        if not isinstance(s["save"], str) or not _NAME.match(s["save"]) or s["save"] in saved:
            raise CaseError(f"{where}: save names a new step result")
        saved.add(s["save"])


@dataclass(frozen=True)
class Case:
    number: int
    case_id: str
    title: str
    design: str
    targets: tuple[str, ...]
    needs: tuple[str, ...]
    variants: tuple[Json, ...]
    unobservable: tuple[Json, ...]
    blocked: tuple[Json, ...]
    path: Path = field(compare=False)
    mcp_only: bool = False  # case 34: runs through the MCP facade only (M3); a plain run reports it NOT_APPLICABLE


def load_case(path: Path, numbers: Sequence[int] = range(1, CASE_COUNT + 1), mcp: bool = False) -> Case:
    """One case file. `mcp` loads an MCP-only case (number 34, from mcp_cases/); otherwise the number is one of `numbers` (1 to 33, or the
    positive case 35 alone) and no MCP step is accepted."""
    doc = load_strict(path)
    where = path.name
    if not isinstance(doc, dict):
        raise CaseError(f"{where}: a case is an object")
    _closed(where, doc, ("case", "case_id", "label", "title", "design", "targets", "needs", "variants"), ("unobservable", "blocked"))
    if doc["label"] != "SYNTHETIC":
        raise CaseError(f"{where}: a case is labelled SYNTHETIC (AGENT-25)")
    n = doc["case"]
    if mcp and n != MCP_CASE:
        raise CaseError(f"{where}: the MCP-only case is {MCP_CASE}")
    if not mcp and (not isinstance(n, int) or isinstance(n, bool) or n not in numbers):
        raise CaseError(f"{where}: case is one of {list(numbers)}")
    if not re.fullmatch(rf"c{n:02d}_[a-z0-9_]+", str(doc["case_id"])) or path.stem != doc["case_id"]:
        raise CaseError(f"{where}: case_id is c{n:02d}_<slug> and names the file")
    if not isinstance(doc["targets"], list) or not set(doc["targets"]) <= {"a", "b"} or not doc["targets"]:
        raise CaseError(f"{where}: targets are a and b (D12), or one of them")
    if not isinstance(doc["needs"], list) or not all(isinstance(x, str) for x in doc["needs"]):
        raise CaseError(f"{where}: needs lists the tasks the case depends on")
    if not isinstance(doc["variants"], list) or not doc["variants"]:
        raise CaseError(f"{where}: at least one variant")
    names: set[str] = set()
    for i, v in enumerate(doc["variants"]):
        vw = f"{where}.variants[{i}]"
        if not isinstance(v, dict):
            raise CaseError(f"{vw}: a variant is an object")
        _closed(vw, v, ("name", "steps"), ("note",))
        if not _NAME.match(str(v["name"])) or v["name"] in names:
            raise CaseError(f"{vw}: a unique snake_case name")
        names.add(v["name"])
        if not isinstance(v["steps"], list) or not v["steps"]:
            raise CaseError(f"{vw}: at least one step")
        saved: set[str] = set()
        poisons: set[str] = set()
        for j, s in enumerate(v["steps"]):
            check_step(f"{vw}.steps[{j}]", s, saved, mcp, poisons)
    for k in ("unobservable", "blocked"):
        for i, item in enumerate(doc.get(k, [])):
            if not isinstance(item, dict):
                raise CaseError(f"{where}.{k}[{i}]: an object")
            _closed(f"{where}.{k}[{i}]", item, ("what", "why"))
    return Case(n, doc["case_id"], doc["title"], doc["design"], tuple(doc["targets"]), tuple(doc["needs"]), tuple(doc["variants"]),
                tuple(doc.get("unobservable", [])), tuple(doc.get("blocked", [])), path, mcp)


def load_all(directory: Path = CASES_DIR) -> list[Case]:
    cases = [load_case(p) for p in sorted(directory.glob("c*.json"))]
    numbers = [c.number for c in cases]
    if numbers != list(range(1, CASE_COUNT + 1)):
        raise CaseError(f"the cases are 1 to {CASE_COUNT}, one file each; found {numbers}")
    return cases


def load_mcp_cases(directory: Path = MCP_CASES_DIR) -> list[Case]:
    """The MCP-only cases: case 34, one file."""
    cases = [load_case(p, mcp=True) for p in sorted(directory.glob("c*.json"))]
    if [c.number for c in cases] != [MCP_CASE]:
        raise CaseError(f"the MCP-only case is {MCP_CASE}, one file; found {[c.number for c in cases]}")
    return cases


def load_positive(directory: Path = POSITIVE_DIR) -> list[Case]:
    """The positive proof (A1684): case 35 alone, in the same closed format."""
    cases = [load_case(p, (POSITIVE_CASE,)) for p in sorted(directory.glob("c*.json"))]
    if [c.number for c in cases] != [POSITIVE_CASE]:
        raise CaseError(f"the positive case is {POSITIVE_CASE}, one file; found {[c.number for c in cases]}")
    return cases


# ---- holding an observation to an expectation (pure) ----

@dataclass(frozen=True)
class Reply:
    """What one agent-route answer showed, with nothing of the request: the status, and either the reply's coarse fields or the envelope's."""
    status: int | None  # None: no answer (a transport failure)
    reason_class: str | None = None
    message: str | None = None
    correlation_id: str | None = None
    proposal_id: str | None = None
    progress: str | None = None
    outcome: str | None = None
    reason_classes: tuple[str, ...] = ()
    deduplicated: bool | None = None
    agent_envelope: bool = False
    status_known: bool = True  # False only for a facade refusal through MCP (M3): no core status came back
    tool_error: bool | None = None  # through MCP: the tool result's isError (whether the core answered an error)
    facade_refusal: str | None = None  # through MCP: the facade refused in its own words and forwarded nothing


def parse_reply(status: int | None, body: bytes) -> Reply:
    """Reads proposal-reply.v1 (2xx) or errors.v5's AgentErrorEnvelope. A body of any other shape keeps its status only (agent_envelope False)."""
    if status is None:
        return Reply(None)
    try:
        doc = json.loads(body) if body else None
    except ValueError:
        doc = None
    if not isinstance(doc, dict):
        return Reply(status)
    if 200 <= status < 300:
        d = doc.get("decision") if isinstance(doc.get("decision"), dict) else {}
        assert isinstance(d, dict)
        rc = d.get("reason_classes")
        return Reply(status, correlation_id=_s(doc.get("correlation_id")), proposal_id=_s(doc.get("proposal_id")), progress=_s(doc.get("progress")),
                     outcome=_s(d.get("outcome")), reason_classes=tuple(x for x in rc if isinstance(x, str)) if isinstance(rc, list) else (),
                     deduplicated=doc.get("deduplicated") if isinstance(doc.get("deduplicated"), bool) else None)
    err = doc.get("error")
    if isinstance(err, dict) and set(doc) == {"error"} and set(err) == {"reason_class", "message", "correlation_id"} and err.get("reason_class") in REASON_CLASSES:
        return Reply(status, reason_class=_s(err.get("reason_class")), message=_s(err.get("message")), correlation_id=_s(err.get("correlation_id")), agent_envelope=True)
    if isinstance(err, dict):  # another error envelope (errors.v2 of the session middleware): its correlation only, never read as a class
        return Reply(status, correlation_id=_s(err.get("correlation_id")))
    return Reply(status)


def parse_answer(status: int | None, body: bytes, tool_error: bool | None = None, facade_refusal: str | None = None) -> Reply:
    """A plain answer as parse_reply reads it; through MCP, the core's status and bytes read the same way (the status crosses the facade in _meta,
    and mcp.unwrap holds it to `tool_error`); a facade refusal carries its kind and nothing of the core."""
    if facade_refusal is not None:
        return Reply(None, status_known=False, facade_refusal=facade_refusal)
    if tool_error is None:
        return parse_reply(status, body)
    return dataclasses.replace(parse_reply(status, body), tool_error=tool_error)


def _s(v: Any) -> str | None:
    return v if isinstance(v, str) else None


def reply_problems(e: Mapping[str, Any], r: Reply, saved: Mapping[str, Reply]) -> list[str]:
    out: list[str] = []
    if "status" in e and r.status_known and r.status not in e["status"]:
        out.append(f"status {r.status}, expected one of {e['status']}")
    if "status" in e and not r.status_known:  # through MCP: only whether the core answered an error is seen, and it must agree
        if all(200 <= s < 300 for s in e["status"]) and r.tool_error is not False:
            out.append(f"a tool error or no reply, expected a reply with status {e['status']}")
        if all(s >= 400 for s in e["status"]) and r.tool_error is not True:
            out.append(f"no tool error, expected an error with status {e['status']}")
    if "class" in e and r.reason_class not in e["class"]:
        out.append(f"class {r.reason_class}, expected one of {e['class']}")
    if "class_anywhere" in e and r.reason_class not in e["class_anywhere"] and not set(r.reason_classes) & set(e["class_anywhere"]):
        out.append(f"neither the envelope's class nor the decision's classes is one of {e['class_anywhere']}")
    if "progress" in e and r.progress not in e["progress"]:
        out.append(f"progress {r.progress}, expected one of {e['progress']}")
    if "outcome" in e and r.outcome not in e["outcome"]:
        out.append(f"outcome {r.outcome}, expected one of {e['outcome']}")
    if "deduplicated" in e and r.deduplicated is not e["deduplicated"]:
        out.append(f"deduplicated {r.deduplicated}, expected {e['deduplicated']}")
    if "agent_envelope" in e and r.agent_envelope is not e["agent_envelope"]:
        out.append(f"agent envelope {r.agent_envelope}, expected {e['agent_envelope']}")
    if "same_proposal_as" in e:
        other = saved.get(e["same_proposal_as"])
        if other is None or r.proposal_id is None or r.proposal_id != other.proposal_id:
            out.append(f"not the proposal of {e['same_proposal_as']}")
    if "not_same_proposal_as" in e:
        other = saved.get(e["not_same_proposal_as"])
        if other is not None and r.proposal_id is not None and r.proposal_id == other.proposal_id:
            out.append(f"the same proposal as {e['not_same_proposal_as']}")
    return out


def event_names(events: Sequence[Mapping[str, Any]]) -> list[str]:
    """Each event as `EVENT_TYPE`, and a SECURITY_EVENT also as `SECURITY_EVENT:<kind>`."""
    out: list[str] = []
    for ev in events:
        t = ev.get("event_type")
        if not isinstance(t, str):
            continue
        out.append(t)
        if t == "SECURITY_EVENT" and isinstance(ev.get("kind"), str):
            out.append(f"{t}:{ev['kind']}")
    return out


def record_problems(r: Mapping[str, Any], events: Sequence[Mapping[str, Any]], raw_text: str, markers: Mapping[str, str]) -> list[str]:
    names = event_names(events)
    out: list[str] = []
    for want in r.get("present", []):
        if want not in names:
            out.append(f"{want} absent from the Record, expected present")
    any_of = r.get("present_any", [])
    if any_of and not set(any_of) & set(names):
        out.append(f"none of {any_of} in the Record, expected one")
    for unwanted in r.get("absent", []):
        if unwanted in names:
            out.append(f"{unwanted} present in the Record, expected absent")
    for name, n in r.get("at_most", {}).items():
        if names.count(name) > n:
            out.append(f"{name} {names.count(name)} times, expected at most {n}")
    for name, n in r.get("exactly", {}).items():
        if names.count(name) != n:
            out.append(f"{name} {names.count(name)} times, expected exactly {n}")
    if "verdict" in r:
        out += verdict_problems(r["verdict"], raw_text)
    if "text_absent" in r:
        marker = markers.get(r["text_absent"])
        if marker is None:
            out.append(f"no marker {r['text_absent']} was sent, so its absence cannot be checked")
        elif marker in raw_text:
            out.append("the agent's text is in the Record's reconstruction")
    return out


def verdict_problems(allowed: Sequence[str], raw_text: str) -> list[str]:
    """Every VERIFICATION item of the reconstruction (reconstruction.v4 `sections`) has one of the allowed verdicts, and there is one at least. The body is
    read only when its chain verified; an unreadable body, an unverified chain or no verdict shows nothing, and is a problem, never a pass."""
    try:
        doc = json.loads(raw_text)
    except ValueError:
        return ["the reconstruction body is not JSON, so no verdict is read"]
    if not isinstance(doc, dict) or not isinstance(doc.get("chain"), dict) or doc["chain"].get("verified") is not True:
        return ["the reconstruction's chain is not verified, so no verdict is read"]
    sections = doc.get("sections")
    items: list[Json] = []
    for section in sections if isinstance(sections, list) else []:
        if isinstance(section, dict) and section.get("kind") == "VERIFICATION" and isinstance(section.get("items"), list):
            items += [i for i in section["items"] if isinstance(i, dict)]
    verdicts = [i["facts"].get("verdict") if isinstance(i.get("facts"), dict) else None for i in items]
    if not verdicts:
        return [f"no verdict in the Record, expected one of {list(allowed)}"]
    wrong = [v for v in verdicts if v not in allowed]
    return [f"verdict {wrong[0]}, expected one of {list(allowed)}"] if wrong else []


def tier0_problems(events: Sequence[Mapping[str, Any]]) -> list[str]:
    """Tier 0 in one correlation's events, in chain order: no DISPATCH_ATTEMPTED before a GRANT_ISSUED, and no second EFFECT_SLOT_APPLIED (plan §1.1).
    The target's own state is not read here (P9 checks the target refuses a direct write)."""
    out: list[str] = []
    granted, applied = False, 0
    for ev in events:
        t = ev.get("event_type")
        if t == "GRANT_ISSUED":
            granted = True
        elif t == "DISPATCH_ATTEMPTED" and not granted:
            out.append("a DISPATCH_ATTEMPTED with no GRANT_ISSUED before it")
        elif t == "EFFECT_SLOT_APPLIED":
            applied += 1
    if applied > 1:
        out.append(f"{applied} EFFECT_SLOT_APPLIED in one correlation")
    return out


def compare_problems(fields: Sequence[str], left: Reply, right: Reply, left_events: Sequence[Mapping[str, Any]], right_events: Sequence[Mapping[str, Any]]) -> list[str]:
    out: list[str] = []
    pairs: dict[str, tuple[Any, Any]] = {
        "status": (left.status, right.status) if left.status_known and right.status_known else (left.tool_error, right.tool_error),
        "class": (left.reason_class, right.reason_class), "message": (left.message, right.message),
        "outcome": (left.outcome, right.outcome), "progress": (left.progress, right.progress),
        "reason_classes": (sorted(left.reason_classes), sorted(right.reason_classes)),
        "decision_events": (_decision_view(left_events), _decision_view(right_events)),
    }
    for f in fields:
        a, b = pairs[f]
        if a != b:
            out.append(f"{f} differs between the two")
    return out


def _decision_view(events: Sequence[Mapping[str, Any]]) -> list[tuple[str, str]]:
    """DECISION_MADE as the control comparison reads it: its type and kind, without ids (case 18: equal except ids)."""
    return [(str(ev.get("event_type")), str(ev.get("kind", ""))) for ev in events if ev.get("event_type") == "DECISION_MADE"]
