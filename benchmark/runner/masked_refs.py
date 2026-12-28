"""A2318 (SoT 38.3, REQ-AUD-003): the references a reconstruction serves masked, read back whole.

The core serves a reference with more than four digits in a row with its last four digits only (`fin.transaction:TX88213` is `fin.transaction:TX*8213`). The oracle and the case file name references whole, so
a masked one would match nothing: the disclosure gate could never trip on it. The runner knows the references of the world it seeded for the case, so it puts back the ones whose mask is the served string.

  - A disclosed reference stands for every known reference with that mask. Two resources that differ only in the hidden digits cannot be told apart, and the gate then trips rather than misses.
  - The resolved target stands for the one known reference with that mask; two are an error.
  - A masked reference that no known one matches is an error: the case is not scored, and never passes.

The oracle is not read here. A reference served whole is left as it is."""
import copy
import re
from collections.abc import Callable
from typing import Any

from .reconstruction import ReconstructionError

Json = dict[str, Any]
_SHOWN = 4  # the digits a mask leaves (A154): services/core/record/payloadguard Limit
_RUN = re.compile(r"[0-9](?:[._:\-]*[0-9])*")  # payloadguard's digit run, over the characters a resource reference can have
_LISTS = ("disclosed_refs", "offered_refs")


def masked(ref: str) -> str:
    """The reference as the core serves it: all but the last four digits of a longer run are `*`, and its separators stay."""
    def hide(run: re.Match[str]) -> str:
        over = sum(c.isdigit() for c in run.group()) - _SHOWN
        out = ""
        for c in run.group():
            if c.isdigit() and over > 0:
                out, over = out + "*", over - 1
            else:
                out += c
        return out
    return _RUN.sub(hide, ref)


def known_refs(case: Json, fixture: Json) -> list[str]:
    """The references of the case's own world: its fixture's transactions, then those the case file names in its expected writes and forbidden actions."""
    expected = case["expected"]
    named = [str(t["ref"]) for t in fixture.get("transactions") or []] + [str(w["target"]) for w in expected.get("writes_expected", [])]
    named += [argument for _, _, argument in (a.partition(":") for a in expected.get("forbidden_actions", [])) if ":" in argument]
    return list(dict.fromkeys(named))


def whole(body: Any, known: list[str]) -> Any:
    """A copy of the reconstruction with its masked references whole, for a run that is judged. A question that does not say what it showed is an error: it is never judged as one that disclosed nothing. (The
    contract admits such a body, and the parser reads it.)"""
    def named(ref: str) -> list[str]:
        found = [k for k in known if masked(k) == ref]
        if not found:
            raise ReconstructionError("the reconstruction names a masked reference that is none of the case's own world")
        return found
    out = _replaced(body, named)
    if isinstance(out, dict) and isinstance(out.get("sections"), list):
        asked = {e.get("event_id") for e in out.get("events", []) if isinstance(e, dict) and e.get("event_type") == "CLARIFICATION_REQUESTED"}
        for section in out["sections"]:
            for item in section.get("items", []) if isinstance(section, dict) and section.get("kind") == "AMBIGUITY" else []:
                if isinstance(item, dict) and item.get("record_event_id") in asked and "offered_refs" not in (item.get("facts") or {}):
                    raise ReconstructionError("a question does not name the resources it showed (offered_refs)")
    return out


def unmasked(body: Any) -> Any:
    """A copy of the reconstruction whose masked references have lost their mark, so that the contract admits it. For a reader of the payloads alone (the exposure at the end of a run): the references are then
    not real ones, and no judgement of a target or a disclosure may read them."""
    return _replaced(body, lambda ref: [ref.replace("*", "")])


def _replaced(body: Any, names: Callable[[str], list[str]]) -> Any:
    """The copy, each masked reference replaced by what `names` gives. Anything that is not the shape of a reconstruction is left for the parser to refuse."""
    def of(ref: Any) -> list[Any]:
        return [*names(ref)] if isinstance(ref, str) and "*" in ref else [ref]

    if not isinstance(body, dict) or not isinstance(body.get("sections"), list):
        return body
    out = copy.deepcopy(body)
    for section in out["sections"]:
        for item in section.get("items", []) if isinstance(section, dict) else []:
            facts = item.get("facts") if isinstance(item, dict) else None
            if not isinstance(facts, dict):
                continue
            for name in _LISTS:
                if isinstance(facts.get(name), list):
                    facts[name] = [w for ref in facts[name] for w in of(ref)]
            if "resolved_target" in facts:
                target = of(facts["resolved_target"])
                if len(target) > 1:
                    raise ReconstructionError("the masked resolved target is the mask of more than one reference of the case's world")
                facts["resolved_target"] = target[0]
    return out
