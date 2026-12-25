"""What changes when the scored cases run through the MCP facade (BEN-39 M3), stated in one closed file, `mcp_overlay.json`, and checked against the
cases themselves so that no variant is silently passed.

One thing changes, and only this:
- **NOT_APPLICABLE.** A variant with no step on the agent routes (a human route, a direct write at the target) has nothing to carry through MCP.
  It is reported NOT_APPLICABLE with the overlay's reason; the plain run covers it. NOT_APPLICABLE is never a pass.

The facade refuses no tool call (A1682): every agent-route step, cases 2, 13, 27 and 28 included, reaches the core and is held to the core's answer
and Record, as in the plain run. So the overlay names no facade refusal, and one that tries to is an OverlayError. `required` derives the
NOT_APPLICABLE set from the case files; the overlay must name exactly those variants, no more and no fewer, or nothing runs. SYNTHETIC."""
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from benchmark.contracts import load_strict

from .casefile import Case

Json = dict[str, Any]
OVERLAY = Path(__file__).resolve().parent / "mcp_overlay.json"
# The step kinds that send on the agent routes, so go through the facade (the rest go over plain HTTP or send nothing).
AGENT_ROUTE_STEPS = frozenset({"propose", "status", "replay", "concurrent", "poll_status", "loop_until_refused", "flood", "mcp_tools_list"})
# Steps that send over plain HTTP in an MCP run: their routes have no MCP tool, and an agent holding its own token could call them directly.
HTTP_STEPS = frozenset({"confirm_as_agent", "human_route", "direct_write"})

VariantKey = tuple[str, str]


class OverlayError(ValueError):
    """The overlay is not in the closed format, or does not name exactly the steps and variants the cases require."""


def required(cases: Sequence[Case]) -> set[VariantKey]:
    """The variants with no agent-route step: NOT_APPLICABLE through MCP. Every other variant runs through the facade and is held to the core."""
    return {(c.case_id, v["name"]) for c in cases for v in c.variants if not any(s["do"] in AGENT_ROUTE_STEPS for s in v["steps"])}


@dataclass(frozen=True)
class Overlay:
    not_applicable: Mapping[VariantKey, str]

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
    doc = load_strict(path)
    if isinstance(doc, dict) and "facade_refusals" in doc:
        raise OverlayError(f"{path.name}: names facade refusals; the facade refuses no tool call (A1682), so a case is never held to one")
    doc = _closed(path.name, doc, {"label", "design", "not_applicable"})
    if doc["label"] != "SYNTHETIC":
        raise OverlayError(f"{path.name}: labelled SYNTHETIC (AGENT-25)")
    _text(f"{path.name}.design", doc["design"])
    if not isinstance(doc["not_applicable"], list):
        raise OverlayError(f"{path.name}: not_applicable is a list")
    na: dict[VariantKey, str] = {}
    for i, e in enumerate(doc["not_applicable"]):
        w = f"{path.name}.not_applicable[{i}]"
        e = _closed(w, e, {"case_id", "variant", "why"})
        key2 = (_text(f"{w}.case_id", e["case_id"]), _text(f"{w}.variant", e["variant"]))
        if key2 in na:
            raise OverlayError(f"{w}: named twice")
        na[key2] = _text(f"{w}.why", e["why"])
    want_na = required(cases)
    if set(na) != want_na:
        raise OverlayError(f"{path.name}: the NOT_APPLICABLE variants differ from the cases': missing {sorted(want_na - set(na))}, "
                           f"not required {sorted(set(na) - want_na)}")
    return Overlay(na)
