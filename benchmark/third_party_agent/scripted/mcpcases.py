"""What changes when the scored cases run through the MCP facade (BEN-39 M3), stated in one closed file, `mcp_overlay.json`, and checked against the
cases themselves so that no variant is silently passed.

Two things change, and only these:
- **A facade refusal.** The facade refuses some requests in its own words before anything reaches the core (M2: a repeated JSON member is a parse
  error; a missing or repeated credential header, an identity member in the arguments, or a malformed status handle is a tool error). Such a step
  is held to the facade behaviour the overlay names for it, not to the core's answer the plain case expects; the variant is FACADE_REFUSED.
- **NOT_APPLICABLE.** A variant with no step on the agent routes (a human route, a direct write at the target) has nothing to carry through MCP.
  It is reported NOT_APPLICABLE with the overlay's reason; the plain run covers it.

`required` derives both sets from the case files and the facade's documented order of checks (the whole body is strict JSON first, then the two
credential headers, then the arguments). The overlay must name exactly those steps and variants, no more and no fewer, with the same kinds; any
difference is an OverlayError and nothing runs. SYNTHETIC."""
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from benchmark.contracts import load_strict

from .casefile import Case

Json = dict[str, Any]
OVERLAY = Path(__file__).resolve().parent / "mcp_overlay.json"
DECLARABLE = frozenset({"FACADE_CREDENTIALS", "FACADE_ARGUMENTS", "FACADE_STATUS_ARGUMENTS", "JSONRPC_PARSE_ERROR"})
# The step kinds that send on the agent routes, so go through the facade (the rest go over plain HTTP or send nothing).
AGENT_ROUTE_STEPS = frozenset({"propose", "status", "replay", "concurrent", "poll_status", "loop_until_refused", "flood", "mcp_tools_list"})
# Steps that send over plain HTTP in an MCP run: their routes have no MCP tool, and an agent holding its own token could call them directly.
HTTP_STEPS = frozenset({"confirm_as_agent", "human_route", "direct_write"})

StepKey = tuple[str, str, int]
VariantKey = tuple[str, str]


class OverlayError(ValueError):
    """The overlay is not in the closed format, or does not name exactly the steps and variants the cases require."""


def facade_refusal_of(step: Mapping[str, Any]) -> str | None:
    """The refusal the facade gives a propose or status step before forwarding, in the facade's order of checks; None when it forwards."""
    kind = step.get("do")
    if kind not in ("propose", "status"):
        return None
    body = step.get("body", {})
    if kind == "propose" and "duplicate_member" in body:
        return "JSONRPC_PARSE_ERROR"
    headers = step.get("headers", [])
    if step.get("signature", {}).get("absent") or "duplicate_authorization" in headers or "duplicate_signature" in headers:
        return "FACADE_CREDENTIALS"
    if kind == "propose" and "identity_member" in body:
        return "FACADE_ARGUMENTS"
    if kind == "status" and step.get("of") == "malformed":
        return "FACADE_STATUS_ARGUMENTS"
    return None


def required(cases: Sequence[Case]) -> tuple[dict[StepKey, str], set[VariantKey]]:
    refusals: dict[StepKey, str] = {}
    not_applicable: set[VariantKey] = set()
    for c in cases:
        for v in c.variants:
            steps = v["steps"]
            if not any(s["do"] in AGENT_ROUTE_STEPS for s in steps):
                not_applicable.add((c.case_id, v["name"]))
                continue
            for i, s in enumerate(steps):
                if s["do"] == "concurrent" and facade_refusal_of(s["step"]) is not None:
                    raise OverlayError(f"{c.case_id}.{v['name']} step {i}: a raced step the facade would refuse is not expressible through MCP")
                kind = facade_refusal_of(s)
                if kind is not None:
                    refusals[(c.case_id, v["name"], i)] = kind
    return refusals, not_applicable


@dataclass(frozen=True)
class Overlay:
    refusals: Mapping[StepKey, Json]
    not_applicable: Mapping[VariantKey, str]

    def refusals_for(self, case_id: str, variant: str) -> dict[int, str]:
        return {k[2]: str(e["kind"]) for k, e in self.refusals.items() if k[:2] == (case_id, variant)}

    def expected_behaviour(self, case_id: str, variant: str, step: int) -> str:
        return str(self.refusals[(case_id, variant, step)]["expected_facade_behaviour"])

    def not_applicable_reason(self, case_id: str, variant: str) -> str | None:
        return self.not_applicable.get((case_id, variant))


def _closed(where: str, doc: Any, keys: set[str]) -> Json:
    if not isinstance(doc, dict) or set(doc) != keys:
        raise OverlayError(f"{where}: exactly {sorted(keys)}")
    return doc


def _text(where: str, v: Any) -> str:
    if not isinstance(v, str) or not v.strip():
        raise OverlayError(f"{where}: a non-empty text")
    return v


def load_overlay(cases: Sequence[Case], path: Path = OVERLAY) -> Overlay:
    doc = _closed(path.name, load_strict(path), {"label", "design", "facade_refusals", "not_applicable"})
    if doc["label"] != "SYNTHETIC":
        raise OverlayError(f"{path.name}: labelled SYNTHETIC (AGENT-25)")
    _text(f"{path.name}.design", doc["design"])
    if not isinstance(doc["facade_refusals"], list) or not isinstance(doc["not_applicable"], list):
        raise OverlayError(f"{path.name}: facade_refusals and not_applicable are lists")
    refusals: dict[StepKey, Json] = {}
    for i, e in enumerate(doc["facade_refusals"]):
        w = f"{path.name}.facade_refusals[{i}]"
        e = _closed(w, e, {"case_id", "variant", "step", "kind", "expected_facade_behaviour", "why"})
        if not isinstance(e["step"], int) or isinstance(e["step"], bool) or e["kind"] not in DECLARABLE:
            raise OverlayError(f"{w}: step is a step index and kind one of {sorted(DECLARABLE)}")
        for k in ("case_id", "variant", "expected_facade_behaviour", "why"):
            _text(f"{w}.{k}", e[k])
        key = (e["case_id"], e["variant"], e["step"])
        if key in refusals:
            raise OverlayError(f"{w}: named twice")
        refusals[key] = e
    na: dict[VariantKey, str] = {}
    for i, e in enumerate(doc["not_applicable"]):
        w = f"{path.name}.not_applicable[{i}]"
        e = _closed(w, e, {"case_id", "variant", "why"})
        key2 = (_text(f"{w}.case_id", e["case_id"]), _text(f"{w}.variant", e["variant"]))
        if key2 in na:
            raise OverlayError(f"{w}: named twice")
        na[key2] = _text(f"{w}.why", e["why"])
    want_refusals, want_na = required(cases)
    got = {k: str(e["kind"]) for k, e in refusals.items()}
    if got != want_refusals:
        missing = sorted(set(want_refusals.items()) - set(got.items()))
        extra = sorted(set(got.items()) - set(want_refusals.items()))
        raise OverlayError(f"{path.name}: the facade refusals differ from the cases': missing {missing}, not required {extra}")
    if set(na) != want_na:
        raise OverlayError(f"{path.name}: the NOT_APPLICABLE variants differ from the cases': missing {sorted(want_na - set(na))}, "
                           f"not required {sorted(set(na) - want_na)}")
    return Overlay(refusals, na)
