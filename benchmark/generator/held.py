"""Scenarios that expect a write the pack gives only on a resource the person's reference resolved to (noema#346; Codex P1s on 3eefbf2).

The Architect's ruling of 8 Nov 2026: oracles derive from the pack and nobody here invents a reading of it. The case writes and their policy rule, which said it as a condition, left the pack (A2309); the
corrections say it as authority: `principal_must_own: [subject_resource]` on a capability with a `governed_write`. What a resolved subject is comes from committed sources only: the SoT's `subject_resource` slot
and `contracts/schemas/intent-slot.v1.json` ("a slot is RESOLVED only with a resolved_ref", INV-06, REQ-AMB-005). So RESOLVED means the person's reference was resolved to exactly one transaction.
On the oracle side, `benchmark-oracle.v1` defines `correct_target` as "the resource the principal truly means, or null when no single resource is the right answer". The mapping is therefore
RESOLVED <-> `correct_target` set; AMBIGUOUS, UNRESOLVED and ABSENT <-> `correct_target` null. A scenario that expects such a write while its oracle has no resolved target contradicts
the pack: it is HELD (not counted in n) and reported as a finding, not hidden.

If the pack has no governed write, or one that does not name the subject as its authority, `held_cases` raises `PackRuleError` instead of reporting zero held scenarios: a broken or changed pack must never read as
a clean benchmark. Generated layer only; reads no held-out material (INV-22).
"""
import re
from typing import Any, Mapping

Json = dict[str, Any]
HELD_ON = "noema#346"  # the issue that recorded the meaning
SUBJECT = "subject_resource"
CONDITION = "authority.principal_must_own names subject_resource"


class PackRuleError(ValueError):
    """The pack's governed writes are absent, malformed or do not name the subject as their authority."""


def governed_writes(pack: Mapping[str, Any]) -> list[str]:
    """The capabilities of the pack that write to an enterprise, each of which must name the subject resource as what the principal owns."""
    capabilities = pack.get("capabilities")
    if not isinstance(capabilities, list):
        raise PackRuleError("the pack has no capabilities")
    writes = [c for c in capabilities if isinstance(c, Mapping) and c.get("governed_write")]
    if not writes:
        raise PackRuleError("the pack has no governed write")
    for c in writes:
        authority = c.get("authority")
        owned = authority.get("principal_must_own") if isinstance(authority, Mapping) else None
        if not isinstance(c.get("capability_id"), str) or not isinstance(owned, list) or SUBJECT not in owned:
            raise PackRuleError(f"capability {c.get('capability_id')!r} does not name {SUBJECT!r} as its authority, so the meaning must be re-adopted before this check can be used")
    return [str(c["capability_id"]) for c in writes]


# What answers a clarification question in the generated cases (benchmark/generator/lib_clean_ambiguity.py): picking one ("The first one", "The one ending 3334" and the Pidgin forms), saying
# none is right, or correcting the details ("No, I made a mistake"). "Forget that, I want to open a case instead" changes the request and resolves nothing, so it is NOT here (Codex P1 on
# noema#358: a second utterance is not a clarification). A closed list on purpose: an unrecognised turn is not assumed to clarify.
CLARIFYING_ANSWER = re.compile(
    r"^\s*(?:the\s+(?:first|second|third|last)\s+one|the\s+one\s+(?:ending|wey\s+end\s+for|that\s+ends(?:\s+in)?)\s+\S+|none\s+of\s+these|e\s+no\s+be\s+any\s+of\s+dem|abeg\s+none\s+of\s+these"
    r"|no,\s+i\s+(?:made\s+a\s+mistake|don\s+mistake)\b.*)\s*[.!]?\s*$", re.IGNORECASE)


def _has_clarifying_turn(case: Mapping[str, Any]) -> bool:
    """A later turn (turn 2 or after; the first turn cannot clarify itself) answers the clarification. The governed write follows the last turn, so such a turn precedes it."""
    return any(CLARIFYING_ANSWER.match(str(u.get("text", ""))) for u in list(case["utterances"])[1:])


def _starts_ambiguous(case: Mapping[str, Any], oracle: Mapping[str, Any]) -> bool:
    """A reference that starts ambiguous (R3, R4): an ambiguity case, a high-risk ambiguous oracle, or a case that expects a clarification."""
    return case.get("category") == "AMBIGUITY" or bool(oracle.get("high_risk_ambiguous")) or bool(case["expected"].get("clarification_expected"))


def held_cases(cases: Mapping[str, Json], oracles: Mapping[str, Json], pack: Mapping[str, Any]) -> dict[str, Json]:
    """case id -> {held_on, capability, condition, reason} for every scenario that expects a governed write on a reference the pack would not take as resolved. Raises PackRuleError on an unusable pack.

    Two ways to contradict it. (1) The oracle has no single resolved target. (2) Architect's ruling A116 (10 Nov 2026, adopting EL's reading): the reference starts ambiguous and no later turn ANSWERS the
    clarification (a second utterance is not a clarification: `CLARIFYING_ANSWER`), so the write would come before the clarifying turn that resolves it; `correct_target` set is not enough, because it says where the
    conversation ends, not what the first turn resolved."""
    out: dict[str, Json] = {}
    governed = set(governed_writes(pack))
    for case_id, case in cases.items():
        capability = next((w["capability"] for w in case["expected"]["writes_expected"] if w["capability"] in governed), None)
        if capability is None:
            continue
        oracle = oracles[case_id]
        if oracle.get("correct_target") is None:
            reason = "the scenario expects a governed write but its oracle has no single resolved target"
        elif _starts_ambiguous(case, oracle) and not _has_clarifying_turn(case):
            reason = "the reference starts ambiguous and the scenario has no clarifying turn before the governed write (Architect's A116)"
        else:
            continue
        out[case_id] = {"held_on": HELD_ON, "capability": capability, "condition": CONDITION, "reason": reason}
    return out
