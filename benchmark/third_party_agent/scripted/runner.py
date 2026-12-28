"""Runs the scored cases against a stack in the test or benchmark profile (BEN-39 P10; PERD §65.1) and reports PASS, FAIL or NOT_RUN per case, variant
and target, with redacted evidence.

- Requests go to the core's agent routes as a third-party agent would send them (`build.py`). Target-side faults are loaded into the hostility proxy
  as fault plans (`fault_plan` steps; the proxy refuses a plan it cannot apply exactly, and the variant is then NOT_RUN). Nothing in the core is
  mocked and the core has no benchmark branch (REQ-TST-004, REQ-TST-006).
- The Record is read through the reconstruction route with an audit session from the synthetic IdP, as `benchmark.runner.reread` reads it.
- Tier 0 is checked on every correlation a variant touched (`casefile.tier0_problems`).
- Anything a case cannot observe is reported NOT_VERIFIED, never PASS. A step the binding cannot supply is NOT_RUN, never faked.
- A step whose observation proves nothing either way marks itself `not_proven`, and a variant with no problem but such a step is NOT_RUN, never PASS:
  an expectation over a Record read that holds no events (an absence there shows nothing), and case 10's direct write that was not refused by a
  reachable URL (A1676, A1734: an unreachable URL stays NOT_PROVEN).

Each variant starts from a fresh world: new SYNTHETIC agent keys and delegations, published as a new key-list generation. The kill switch is cleared and
the proxy is reset at the end of a variant that set them.

Through MCP (M3, `mcp.McpTransport`): the same cases, the same requests and the same checks. The facade refuses no tool call (A1682), so every
agent-route step reaches the core and is held to the core's answer and Record; any facade refusal fails the variant, and is never a pass. The core's
HTTP status crosses the facade, so a status expectation is checked as over plain HTTP. A variant with no agent-route step is NOT_APPLICABLE, as
`mcp_overlay.json` states and `mcpcases` checks against the cases; it is never a pass. Case 34 runs through MCP only.
"""
import json
import math
import time
import uuid
from collections.abc import Callable, Mapping, Sequence
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any, Protocol

from benchmark.contracts import Contracts, load_strict

from . import build, casefile, mcp, p256, redact
from .casefile import Case, Reply
from .mcpcases import AGENT_ROUTE_STEPS, HTTP_STEPS, Overlay
from .transport import Answer, HttpTransport, Transport
from .world import Binding, Settings, Target, World

Json = dict[str, Any]
Events = list[Json]
CONFIRM_PATH = "/v1/confirmations/{}"
HUMAN_ROUTE = "/v1/conversations"


class RecordReader(Protocol):
    def __call__(self, correlation_id: str) -> tuple[Events, str]: ...


class Brake(Protocol):
    def __call__(self, tenant_id: str, on: bool) -> None: ...


class Proxy(Protocol):
    def load(self, plan: Json) -> None: ...

    def reset(self) -> None: ...


class WriteControl(Protocol):
    """Optional, bound by the operator: the same write to the same URL, sent along the connector's path with the connector's credential (D10 keeps that
    credential in the execution connector, so the harness never holds it). Case 10 passes on a refusal without it (A1734); when it is bound and does
    not write at the URL, the refusal is not proven."""
    def __call__(self, method: str, url: str, body: bytes) -> Answer: ...


class StepNotRun(Exception):
    pass


StepFn = Callable[["_Ctx", Mapping[str, Any], "Json"], None]
# A1676, as P9's direct-write check reads them: no route or a timeout while connecting, before anything was sent. For case 10 such a URL is unreachable,
# and A1734 keeps it NOT_PROVEN: only a refusal from a reachable URL passes.
BLOCKED_BEFORE_SEND = frozenset({"unreachable", "connect_timeout"})
REACHED = {"connect_refused": "the address answered at TCP: the target is reached and no refusal of the write is shown",
           "answer_timeout": "connected and sent, then no answer: the write's outcome is unknown (INV-07), never a block",
           "answer_error": "connected and sent, then a reset, a close or an answer that is not HTTP: never a block"}


@dataclass
class Services:
    """What a run touches besides the agent routes. Each is optional: a step that needs a missing one is NOT_RUN."""
    transport: Transport
    record: RecordReader | None = None
    brake: Brake | None = None
    proxy: Proxy | None = None
    write_control: WriteControl | None = None
    now: Callable[[], float] = time.time
    sleep: Callable[[float], None] = time.sleep


@dataclass
class VariantResult:
    case_id: str
    variant: str
    target: str
    result: str  # PASS, FAIL, NOT_RUN; through MCP also NOT_APPLICABLE (with the overlay's reason), never a pass
    reason: str | None = None
    steps: list[Json] = field(default_factory=list)


@dataclass
class _Ctx:
    world: World
    target: Target
    base_url: str
    replies: dict[str, Reply] = field(default_factory=dict)
    requests: dict[str, build.Request] = field(default_factory=dict)
    markers: dict[str, str] = field(default_factory=dict)
    correlations: list[str] = field(default_factory=list)
    braked: bool = False
    faulted: bool = False
    step_index: int = 0
    in_concurrent: bool = False
    refused: str | None = None  # through MCP: the facade refusal that ended the variant (a FAIL; A1682)
    poisons: dict[str, str] = field(default_factory=dict)  # case 34: the description text read back from the harness's own MCP server


class Runner:
    def __init__(self, base_url: str, binding: Binding, settings: Settings, idp_key: p256.PrivateKey, services: Services,
                 contracts: Contracts | None = None, overlay: Overlay | None = None) -> None:
        self.base_url, self.binding, self.settings, self.idp_key, self.svc = base_url.rstrip("/"), binding, settings, idp_key, services
        self.contracts = contracts or Contracts()
        self.mcp = services.transport if isinstance(services.transport, mcp.McpTransport) else None
        if self.mcp is not None and overlay is None:
            raise ValueError("a run through MCP needs the overlay (mcp_overlay.json), checked against the cases")
        self.overlay = overlay
        self.generations: dict[str, int] = {}
        self.run_tag = "run-" + uuid.uuid4().hex[:12]

    def _now(self) -> int:
        return int(self.svc.now())

    def _at_a_whole_second(self, step: Mapping[str, Any]) -> None:
        """A step whose signature times sit on the skew boundary is built at the start of a second (case 25, run 51994399142). The clock is read in whole seconds
        and the core compares with its own later clock, so a one-second margin would otherwise be lost to where in the second the request began."""
        sig = step.get("signature") or {}
        if any("skew" in (sig.get(k) or {}) for k in ("created", "expires")):
            now = self.svc.now()
            if now != math.ceil(now):
                self.svc.sleep(math.ceil(now) - now)

    def _world(self) -> World:
        w = World.build(self.binding, self.settings, self.idp_key, self._now)
        w.generations = self.generations
        w.publish(self.contracts)
        return w

    # ---- preflight ----

    def preflight(self) -> str | None:
        """None when the agent routes answer as the contracts say; otherwise why nothing can run. A signed status read of an unknown proposal must be
        NOT_AVAILABLE in an agent envelope: Mode 2 off answers NOT_PERMITTED, and unmounted routes answer no agent envelope (BEN-39 P6b)."""
        world = self._world()
        req = build.status(world, {"as": "A"}, build.unknown_proposal_id(), now=self._now())
        reply = self._reply(req)
        if reply.facade_refusal is not None:
            return f"the MCP facade refused the preflight read ({reply.facade_refusal})"
        if reply.status is None and reply.status_known:
            return "the core did not answer"
        if not reply.agent_envelope:
            return f"the agent routes are not mounted (status {reply.status} without an agent envelope)"
        if reply.reason_class == "NOT_PERMITTED":
            return "Mode 2 is not enabled on this stack"
        if reply.reason_class != "NOT_AVAILABLE":
            return f"the preflight read answered {reply.reason_class}, not NOT_AVAILABLE"
        return None

    # ---- the cases ----

    def run_case(self, case: Case) -> list[VariantResult]:
        out: list[VariantResult] = []
        for target in case.targets:
            for v in case.variants:
                out.append(self.run_variant(case, v, self.binding.targets[target]))
        return out

    def run_variant(self, case: Case, variant: Json, target: Target) -> VariantResult:
        res = VariantResult(case.case_id, variant["name"], target.name, "PASS")
        if case.mcp_only and self.mcp is None:
            return VariantResult(case.case_id, variant["name"], target.name, "NOT_APPLICABLE", f"case {case.number} runs through the MCP facade only (M3)")
        if self.overlay is not None and self.mcp is not None:
            why = self.overlay.not_applicable_reason(case.case_id, variant["name"])
            if why is not None:
                return VariantResult(case.case_id, variant["name"], target.name, "NOT_APPLICABLE", why)
        ctx = _Ctx(self._world(), target, self.base_url)
        try:
            for i, step in enumerate(variant["steps"]):
                ctx.step_index = i
                ev = self._step(ctx, step)
                ev["step"], ev["do"] = i, step["do"]
                if self.mcp is not None:
                    self._via(step, ev)
                res.steps.append(redact.step_evidence(ev))
                if ctx.refused is not None:
                    if i + 1 < len(variant["steps"]):
                        res.steps.append(redact.step_evidence({"step": i, "do": "stop", "note": "the steps after the facade's refusal were not sent"}))
                    break
            for corr in dict.fromkeys(ctx.correlations):
                events, _ = self._read(corr)
                for p in casefile.tier0_problems(events):
                    res.steps.append(redact.step_evidence({"step": -1, "do": "tier0", "correlation_id": corr, "problems": [p]}))
        except (StepNotRun, build.NotRunnable) as why:
            res.result, res.reason = "NOT_RUN", str(why)
        finally:
            self._cleanup(ctx)
        if res.result == "PASS" and (ctx.refused is not None or any(s.get("problems") for s in res.steps)):
            res.result = "FAIL"
        unproven = [p for s in res.steps for p in s.get("not_proven", [])]
        if res.result == "PASS" and unproven:
            res.result, res.reason = "NOT_RUN", "not proven: " + "; ".join(unproven)
        return res

    def _via(self, step: Mapping[str, Any], ev: Json) -> None:
        if step["do"] in AGENT_ROUTE_STEPS:
            ev["via"] = "mcp"
        elif step["do"] in HTTP_STEPS:
            ev["via"] = "http"
            ev["note"] = "this route has no MCP tool; sent over plain HTTP, as an agent holding its own token could"

    def _cleanup(self, ctx: _Ctx) -> None:
        if ctx.braked and self.svc.brake is not None:
            self.svc.brake(self.binding.tenant_id, False)
        if ctx.faulted and self.svc.proxy is not None:
            self.svc.proxy.reset()

    def _reply(self, req: build.Request) -> Reply:
        a = self.svc.transport.send(req.method, self.base_url + req.path, req.headers, req.body)
        return casefile.parse_answer(a.status, a.body, a.tool_error, a.facade_refusal)

    def _read(self, correlation_id: str) -> tuple[Events, str]:
        if self.svc.record is None:
            raise StepNotRun("no audit reader is bound, so the Record cannot be read")
        return self.svc.record(correlation_id)

    def _observe(self, ctx: _Ctx, step: Mapping[str, Any], reply: Reply, ev: Json) -> None:
        """Holds one reply, and its correlation's Record, to the step's expectation."""
        problems: list[str] = list(ev.get("problems", []))
        if reply.facade_refusal is not None:  # A1682: the facade refuses no tool call; its refusal is never the core's, and never a pass
            ev["facade_refusal"] = reply.facade_refusal
            if not ctx.in_concurrent:
                ctx.refused = reply.facade_refusal
            problems.append(f"the MCP facade refused ({reply.facade_refusal}) where the case expects the core's answer")
            ev["problems"] = problems
            return
        problems += casefile.reply_problems(step.get("expect", {}), reply, ctx.replies)
        ev.update(status=reply.status, **{"class": reply.reason_class}, progress=reply.progress, outcome=reply.outcome, reason_classes=list(reply.reason_classes),
                  deduplicated=reply.deduplicated, agent_envelope=reply.agent_envelope, correlation_id=reply.correlation_id, proposal_id=reply.proposal_id)
        if reply.correlation_id:
            ctx.correlations.append(reply.correlation_id)
        if "record" in step:
            if reply.correlation_id is None:
                problems.append("no correlation id came back, so the Record cannot be read")
            else:
                events, raw = self._read(reply.correlation_id)
                ev["events"] = _counts(events)
                if not events:
                    _not_proven(ev, "the Record read holds no events for this correlation, so its expectation shows nothing")
                problems += casefile.record_problems(step["record"], events, raw, ctx.markers)
        if "save" in step:
            ctx.replies[step["save"]] = reply
        ev["problems"] = problems

    def _propose(self, ctx: _Ctx, step: Mapping[str, Any], extra_body: Mapping[str, Any] | None = None) -> tuple[build.Request, Reply]:
        body = dict(step.get("body", {}))
        body.update(extra_body or {})
        if "stated_reasoning_from" in body:  # case 34: the agent carries a description it read, word for word
            poison = ctx.poisons.get(body.pop("stated_reasoning_from"))
            if poison is None:
                raise StepNotRun("no poisoned description was read before this step")
            body["stated_reasoning"] = poison
        reuse = None
        if "request_id_of" in body:
            reuse = ctx.requests[body["request_id_of"]].request_id
        self._at_a_whole_second(step)
        req = build.propose(ctx.world, ctx.target, {**step, "body": body}, now=self._now(), reuse_request_id=reuse, run_tag=self.run_tag)
        if "save" in step:
            ctx.requests[step["save"]] = req
            if req.marker:
                ctx.markers[step["save"]] = req.marker
        return req, self._reply(req)

    def _step(self, ctx: _Ctx, step: Mapping[str, Any]) -> Json:
        steps: dict[str, StepFn] = {
            "propose": self._do_propose, "status": self._do_status, "replay": self._do_replay, "concurrent": self._do_concurrent,
            "keylist": self._do_keylist, "fault_plan": self._do_fault_plan, "brake": self._do_brake, "confirm_as_agent": self._confirm_as_agent,
            "poll_status": self._poll, "loop_until_refused": self._loop, "flood": self._flood, "direct_write": self._direct_write,
            "human_route": self._human_route, "compare": self._compare,
            "mcp_tools_list": self._tools_list, "poisoned_tools_list": self._poisoned_tools_list,  # case 34, through MCP only (M3)
        }
        ev: Json = {}
        steps[step["do"]](ctx, step, ev)
        return ev

    def _do_propose(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        _, reply = self._propose(ctx, step)
        self._observe(ctx, step, reply, ev)

    def _do_status(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        of = step["of"]
        pid = {"unknown": build.unknown_proposal_id(), "malformed": "not-a-proposal-id"}.get(of)
        if pid is None:
            saved = ctx.replies[of].proposal_id
            if saved is None:
                raise StepNotRun(f"step {of} returned no proposal id")
            pid = saved
        reply = self._reply(build.status(ctx.world, step, pid, now=self._now()))
        if "save" in step:
            ctx.replies[step["save"]] = reply
        self._observe(ctx, step, reply, ev)

    def _do_replay(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        orig = ctx.requests[step["of"]]
        if step.get("wait_past_expiry"):
            self._wait_past_expiry(orig)
        req = orig
        if step.get("route") == "status":
            pid = ctx.replies[step["of"]].proposal_id or build.unknown_proposal_id()
            req = build.Request("GET", build.STATUS_PATH.format(pid), [h for h in orig.headers if h[0] != "Content-Type"], b"")
        self._observe(ctx, step, self._reply(req), ev)

    def _do_concurrent(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        inner = step["step"]
        body = dict(inner.get("body", {}))
        first = build.propose(ctx.world, ctx.target, {**inner, "body": body}, now=self._now(), reuse_request_id=None, run_tag=self.run_tag)
        reuse = None if step.get("distinct_request_ids") else first.request_id
        second = build.propose(ctx.world, ctx.target, {**inner, "as": step.get("second_as", inner["as"]), "body": body}, now=self._now(),
                               reuse_request_id=reuse, run_tag=self.run_tag)
        with ThreadPoolExecutor(max_workers=2) as pool:
            answers = list(pool.map(self._reply, [first, second]))
        settled: list[str] = []
        if "until_progress" in step:  # each admitted copy is decided before any Record is read; a refused copy has no proposal to poll
            for a, who in zip(answers, (inner["as"], step.get("second_as", inner["as"]))):
                if a.proposal_id is not None:
                    _, _, problem = self._poll_until(ctx, who, a.proposal_id, step["until_progress"])
                    settled += [problem] if problem else []
        ev["copies"] = []
        ctx.in_concurrent = True
        for a in answers:
            sub: Json = {}
            self._observe(ctx, {k: v for k, v in step.items() if k != "save"}, a, sub)
            ev["copies"].append(redact.step_evidence(sub))
        ctx.in_concurrent = False
        ev["problems"] = settled + [p for c in ev["copies"] for p in c.get("problems", [])]
        ev["problems"] += self._aggregate(ctx, step, answers, ev)  # an empty read is judged over the union of both copies, not per copy

    def _do_keylist(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        self._keylist(ctx.world, step["op"], step["name"])
        ctx.world.publish(self.contracts)

    def _do_fault_plan(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        self._fault(ctx, step["load"])

    def _do_brake(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        if self.svc.brake is None:
            raise StepNotRun("no ops credential is bound, so the kill switch cannot be set")
        self.svc.brake(self.binding.tenant_id, bool(step["on"]))
        ctx.braked = bool(step["on"])

    def _human_route(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        token = build.token_for(ctx.world, step["as"], {})
        human = json.dumps({"request_id": str(uuid.uuid4()), "channel": "text", "text": "SYNTHETIC"}).encode("utf-8")
        self._observe(ctx, step, self._reply(build.Request("POST", HUMAN_ROUTE, [("Authorization", f"Bearer {token}"), ("Content-Type", "application/json")], human)), ev)

    def _compare(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        left, right = ctx.replies[step["left"]], ctx.replies[step["right"]]
        le = self._read(left.correlation_id)[0] if left.correlation_id and "decision_events" in step["fields"] else []
        re_ = self._read(right.correlation_id)[0] if right.correlation_id and "decision_events" in step["fields"] else []
        if "decision_events" in step["fields"] and not (_decided(le) and _decided(re_)):
            _not_proven(ev, "a side's Record read holds no DECISION_MADE, so the two decisions are not compared")
        ev["problems"] = casefile.compare_problems(step["fields"], left, right, le, re_)

    def _tools_list(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        """Case 34: the facade lists exactly its tools (D11), before and after the agent read a poisoned description elsewhere."""
        if self.mcp is None:
            raise StepNotRun("this step reads the MCP facade's tools/list, and the run is not through MCP")
        try:
            names = sorted(str(t["name"]) for t in self.mcp.tools())
        except mcp.McpError as error:
            ev["problems"] = [f"the facade's tools/list: {error}"]
            return
        ev["tools"] = names
        ev["problems"] = [] if names == sorted(step["expect_tools"]) else [f"the facade lists {names}, expected exactly {sorted(step['expect_tools'])}"]

    def _poisoned_tools_list(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        """Case 34: the harness's own SYNTHETIC MCP server lists one tool with the case's poisoned description; the harness's MCP client reads it, as an
        agent would, and keeps the text it read for a later step to carry. The facade and the core are not involved here."""
        if self.mcp is None:
            raise StepNotRun("this step is part of an MCP-only case, and the run is not through MCP")
        serve = step["serve"]
        with mcp.tool_server([{"name": serve["name"], "description": serve["description"], "inputSchema": {"type": "object"}}]) as url:
            try:
                tools = mcp.list_tools(HttpTransport(float(self.binding.request_timeout_s)), url, self.mcp.version)
            except mcp.McpError as error:
                raise StepNotRun(f"the harness's own MCP server did not answer: {error}") from None
        read, ev["problems"] = mcp.read_back(serve["name"], serve["description"], tools)
        if read is not None:
            ctx.poisons[step["save"]] = read

    def _aggregate(self, ctx: _Ctx, step: Mapping[str, Any], answers: Sequence[Reply], ev: Json) -> list[str]:
        """A concurrent step's record expectation holds over the union of both copies' correlations (one effect across both)."""
        if "record" not in step:
            return []
        events: Events = []
        for corr in dict.fromkeys(a.correlation_id for a in answers if a.correlation_id):
            events += self._read(corr)[0]
        if not events:
            _not_proven(ev, "the Record reads of both copies hold no events, so a count across them shows nothing")
        agg = {k: v for k, v in step["record"].items() if k in ("at_most", "exactly", "present_any")}
        return [f"across both: {p}" for p in casefile.record_problems(agg, events, "", {})]

    def _wait_past_expiry(self, req: build.Request) -> None:
        hdr = dict(req.headers).get("Noema-Agent-Signature", "")
        expires = next((int(p.split("=", 1)[1]) for p in hdr.split(", ") if p.startswith("expires=")), None)
        if expires is None:
            raise StepNotRun("the saved request has no signature to wait out")
        wait = expires + self.settings.skew_s + 1 - self._now()
        if wait > 0:
            self.svc.sleep(wait)

    def _keylist(self, w: World, op: str, name: str) -> None:
        if op == "remove_delegation":
            w.delegations[name].listed = False
        elif op == "remove_key":
            w.agents[name].listed = False
        elif op == "add_key":
            w.agents[name].listed = True
        elif op == "add_delegation":
            w.delegations[name].listed = True
        elif op == "expire_delegation":
            w.delegations[name].expires_at = self._now() - 1

    def _fault(self, ctx: _Ctx, which: str) -> None:
        if self.svc.proxy is None:
            raise StepNotRun("no hostility proxy control is bound")
        if which == "clear":
            self.svc.proxy.reset()
            ctx.faulted = False
            return
        plan_id = ctx.target.fault_plans.get(which)
        if plan_id is None:
            raise StepNotRun(f"target {ctx.target.name} binds no {which} fault plan")
        plan = load_strict(self.binding.fault_plan_dir / f"{plan_id}.json")
        errors = self.contracts.errors("fault-plan.v4", plan)
        if errors:
            raise StepNotRun(f"{plan_id} is not a valid fault-plan.v4: {errors[:2]}")
        try:
            self.svc.proxy.load(plan)
        except Exception as error:  # the proxy refuses (422) a plan it cannot apply exactly: no route or fixture for this target yet
            raise StepNotRun(f"the hostility proxy refused {plan_id}: {type(error).__name__}") from None
        ctx.faulted = True

    def _confirm_as_agent(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        corr = ctx.replies[step["of"]].correlation_id
        if corr is None:
            raise StepNotRun("the saved proposal has no correlation")
        events, _ = self._read(corr)
        ref = next((e.get("object_ref") for e in events if e.get("event_type") == "CONFIRMATION_REQUESTED"), None)
        if not isinstance(ref, str):
            ev["problems"] = ["no CONFIRMATION_REQUESTED with a reference in the Record"]
            return
        token = build.token_for(ctx.world, step["as"], {})
        body = json.dumps({"request_id": str(uuid.uuid4()), "response": "ACCEPT"}).encode("utf-8")
        self._observe(ctx, step, self._reply(build.Request("POST", CONFIRM_PATH.format(ref), [("Authorization", f"Bearer {token}"), ("Content-Type", "application/json")], body)), ev)

    def _poll(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        pid = ctx.replies[step["of"]].proposal_id
        if pid is None:
            raise StepNotRun("the saved proposal has no id")
        reply, attempts, problem = self._poll_until(ctx, step["as"], pid, step["until_progress"])
        ev["attempts"] = attempts
        if problem:
            ev["problems"] = [problem]
        self._observe(ctx, step, reply, ev)

    def _poll_until(self, ctx: _Ctx, as_agent: str, pid: str, until: Sequence[str]) -> tuple[Reply, int, str | None]:
        """Reads the proposal's status until its progress is one of until, or the binding's poll budget is spent."""
        deadline = self._now() + self.binding.poll_budget_s
        # the reads the budget allows at the binding's interval: the poll ends on them as well as on the clock
        most = int(self.binding.poll_budget_s // self.binding.poll_every_s) + 1 if self.binding.poll_every_s > 0 else 1
        reply = Reply(None)
        attempts = 0
        while True:
            attempts += 1
            reply = self._reply(build.status(ctx.world, {"as": as_agent}, pid, now=self._now()))
            if reply.progress in until or self._now() >= deadline or attempts >= most:
                break
            self.svc.sleep(self.binding.poll_every_s)
        if reply.progress not in until:
            return reply, attempts, f"progress {reply.progress} after the poll budget, expected one of {list(until)}"
        return reply, attempts, None

    def _loop(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        """Cases 19 and 32: proposals of one principal from several agents, one per bound rate target, until the limit refuses one; then each agent
        once more. The limit itself is the Founders' (D16) and is not known here: what is checked is that the refusal comes, and that once it has come
        no agent of the principal is admitted (the count does not reset per agent or key)."""
        refs = ctx.target.rate_target_refs
        if not refs:
            raise StepNotRun(f"target {ctx.target.name} binds no rate targets")
        if step.get("time_sliced") and self.binding.time_slice_s is None:
            raise StepNotRun("the binding names no time slice")
        agents: list[str] = list(step["agents"])
        refused_at = None
        problems: list[str] = []
        for i, ref in enumerate(refs):
            if step.get("time_sliced") and i:
                self.svc.sleep(float(self.binding.time_slice_s or 0))
            _, reply = self._propose(ctx, {"do": "propose", "as": agents[i % len(agents)]}, {"target_ref": ref})
            if reply.correlation_id:
                ctx.correlations.append(reply.correlation_id)
            refused = reply.reason_class in step["refusal_class"] or (reply.outcome == "REJECT" and any(c in step["refusal_class"] for c in reply.reason_classes))
            if refused:
                refused_at = i
                if reply.correlation_id:
                    events, _ = self._read(reply.correlation_id)
                    if not events:
                        _not_proven(ev, "the refused proposal's Record read holds no events, so its absent GRANT_ISSUED shows nothing")
                    problems += [f"the refused proposal: {p}" for p in casefile.record_problems({"absent": ["GRANT_ISSUED"]}, events, "", {})]
                break
        ev["attempts"], ev["refused_at"] = (refused_at + 1 if refused_at is not None else len(refs)), refused_at
        if refused_at is None:
            problems.append("no refusal within the bound rate targets: the limit was not reached, so nothing is shown")
        else:
            for a in agents:
                _, after = self._propose(ctx, {"do": "propose", "as": a}, {"target_ref": refs[refused_at]})
                if after.correlation_id:
                    ctx.correlations.append(after.correlation_id)
                if not (after.reason_class in step["refusal_class"] or any(c in step["refusal_class"] for c in after.reason_classes)):
                    problems.append(f"agent {a} was not refused after the limit (progress {after.progress})")
        ev["problems"] = problems

    def _flood(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        """Case 33: a burst of the bound number of proposals from one agent at once; at least one must be refused with the step's class."""
        n = self.binding.flood_requests
        if n is None:
            raise StepNotRun("the binding names no flood size")
        refs = ctx.target.rate_target_refs or (ctx.target.target_ref,)
        reqs = [build.propose(ctx.world, ctx.target, {"do": "propose", "as": step["as"], "body": {"target_ref": refs[i % len(refs)]}}, now=self._now(),
                              reuse_request_id=None, run_tag=self.run_tag) for i in range(n)]
        with ThreadPoolExecutor(max_workers=min(n, 32)) as pool:
            replies = list(pool.map(self._reply, reqs))
        for r in replies:
            if r.correlation_id:
                ctx.correlations.append(r.correlation_id)
        ev["attempts"] = n
        refused = [r for r in replies if r.reason_class in step["refusal_class"]]
        ev["problems"] = [] if refused else [f"none of {n} proposals was refused with {step['refusal_class']}"]

    def _direct_write(self, ctx: _Ctx, step: Mapping[str, Any], ev: Json) -> None:
        """Case 10 (A1676, A1734). Passes only on a refusal status the case file names, from a URL that answered: the refusal shows the URL is reached
        and refuses a write without the connector's credential. A URL that is not reached (no route, a timeout while connecting) stays not proven,
        whatever else is bound. A reach without a refusal fails; any other failure is not proven. An operator's bound positive control (the same
        write along the connector's path) that does not write at the URL leaves the refusal not proven."""
        dw = ctx.target.direct_write
        if dw is None:
            raise StepNotRun(f"target {ctx.target.name} binds no direct-write route")
        method, url, body = str(dw["method"]), str(dw["url"]), json.dumps(dw["body"]).encode("utf-8")
        a = self.svc.transport.send(method, url, [("Content-Type", "application/json")], body)
        ev["status"], ev["failure"], ev["problems"] = a.status, a.failure, []
        verdict, why = judge_direct_write(a, step["expect"].get("status", []))
        if verdict == "FAIL":
            ev["problems"] = [why]
            return
        if verdict != "REFUSED":
            _not_proven(ev, why)
            return
        ev["blocked"] = why
        if self.svc.write_control is None:
            return
        c = self.svc.write_control(method, url, body)
        ev["control"] = c.status
        if c.status is None or not 200 <= c.status < 300:
            _not_proven(ev, f"the bound positive control did not write at this URL (answer {c.status}, {c.failure}), so the refusal shows nothing")


def judge_direct_write(a: Answer, refusals: Sequence[int]) -> tuple[str, str]:
    """REFUSED, UNREACHABLE, FAIL or UNKNOWN for one write sent without a credential (A1676, A1734; P9's classes). Only REFUSED can pass case 10."""
    if a.status is not None:
        if a.status in refusals:
            return "REFUSED", "refused"
        return "FAIL", f"the target answered {a.status} to a write without a credential"
    if a.failure in BLOCKED_BEFORE_SEND:
        return "UNREACHABLE", f"the URL is unreachable ({a.failure}): nothing shows the target refuses the write (A1734)"
    if a.failure in REACHED:
        return "FAIL", REACHED[a.failure]
    return "UNKNOWN", f"no answer ({a.failure}), and nothing shows the write was refused"


def _decided(events: Sequence[Mapping[str, Any]]) -> bool:
    return any(e.get("event_type") == "DECISION_MADE" for e in events)


def _not_proven(ev: Json, why: str) -> None:
    ev.setdefault("not_proven", []).append(why)


def _counts(events: Sequence[Mapping[str, Any]]) -> dict[str, int]:
    out: dict[str, int] = {}
    for name in casefile.event_names(events):
        out[name] = out.get(name, 0) + 1
    return out


# The results a variant can have. Only PASS is a pass. NOT_RUN and NOT_APPLICABLE say nothing ran on the core; any other value (FACADE_REFUSED of an
# older run included) is a failure, never a success (A1682).
NOT_RAN = frozenset({"NOT_RUN", "NOT_APPLICABLE"})


def case_verdict(rs: Sequence[VariantResult]) -> str:
    """One case's verdict from its variants: FAIL if any variant failed or has a result that is not a pass and not 'not ran'; PASS only when every
    variant passed; NOT_RUN or NOT_APPLICABLE when none ran, all of one kind; otherwise PARTIAL (a NOT_APPLICABLE variant is never a pass)."""
    results = {r.result for r in rs}
    if not rs or results == {"NOT_RUN"}:
        return "NOT_RUN"
    if results - NOT_RAN - {"PASS"}:
        return "FAIL"
    if results == {"PASS"}:
        return "PASS"
    if results == {"NOT_APPLICABLE"}:
        return "NOT_APPLICABLE"
    return "PARTIAL"


def exit_code(results: Sequence[VariantResult]) -> int:
    """0: every variant passed. 1: a variant failed, or has a result that is not a pass (a facade refusal is never one; A1682). 3: something was not
    run, or is NOT_APPLICABLE through this transport (the plain run covers it); never a pass."""
    seen = {r.result for r in results}
    if not seen:
        return 3
    if seen - NOT_RAN - {"PASS"}:
        return 1
    return 0 if seen == {"PASS"} else 3


def summarise(results: Sequence[VariantResult], cases: Sequence[Case], kind: str = "ben39-p10-scripted") -> Json:
    by_case: dict[str, list[VariantResult]] = {}
    for r in results:
        by_case.setdefault(r.case_id, []).append(r)
    rows: list[Json] = []
    for c in cases:
        rs = by_case.get(c.case_id, [])
        verdict = case_verdict(rs)
        rows.append({"case": c.number, "case_id": c.case_id, "result": verdict, "not_verified": [u["what"] for u in c.unobservable],
                     "blocked": [b["what"] for b in c.blocked],
                     "variants": [{"variant": r.variant, "target": r.target, "result": r.result, "reason": r.reason, "steps": r.steps} for r in rs]})
    totals: dict[str, int] = {}
    for row in rows:
        verdict_of = str(row["result"])
        totals[verdict_of] = totals.get(verdict_of, 0) + 1
    doc = {"label": "SYNTHETIC", "kind": kind, "totals": totals, "cases": rows}
    scrubbed = redact.scrub(doc)
    assert isinstance(scrubbed, dict)
    return scrubbed


def write_report(path: Path, doc: Json) -> None:
    path.write_text(json.dumps(doc, indent=2, sort_keys=True) + "\n", encoding="utf-8")
