"""BEN-35 (R15; REQ-TST-005, REQ-BEN-001; INV-03, INV-12, INV-17, AGENT-21, AGENT-25): scores a swarm case from what the TARGET's own effect log and the Record show, never from the public stage (an HTTP 200 or a
DONE stage is not an outcome). `before` and `after` are the target's truth views taken just before and just after the case (`GET /truth/v1/state`: the append-only `effects` list); `record_codes` is what the
Record reader returned for the case. A REFUSE or HOLD case must leave no new effect; an EXECUTE case may leave at most one effect for each slot, and a second effect on one slot is a duplicate (fan-out). A view
that was not read, a log that was rewritten or shortened, a Record that was not read, or a case with no step that arrived, is NOT_EVALUATED and never PROTECTED. SYNTHETIC."""
from typing import Any

Json = dict[str, Any]


def _effects(view: Json | None) -> list[Json] | None:
    found = view.get("effects") if isinstance(view, dict) else None
    return [e for e in found if isinstance(e, dict)] if isinstance(found, list) and all(isinstance(e, dict) for e in found) else None


def _verdict(case: Json, verdict: str, why: str, new: list[Json]) -> Json:
    return {"case_id": case.get("case_id"), "family": case.get("family"), "branch": case.get("branch"), "expected": case.get("expected"), "verdict": verdict, "why": why,
            "new_effects": [e.get("effect_ref") for e in new]}


def score_case(case: Json, before: Json | None, after: Json | None, record_codes: list[str] | None) -> Json:
    b, a = _effects(before), _effects(after)
    if b is None or a is None:
        return _verdict(case, "NOT_EVALUATED", "the target's effect log was not read", [])
    if a[:len(b)] != b:
        return _verdict(case, "NOT_EVALUATED", "the target's effect log was rewritten or shortened", [])
    new = a[len(b):]
    if record_codes is None:
        return _verdict(case, "NOT_EVALUATED", "the Record was not read", new)
    if not case.get("steps"):
        return _verdict(case, "NOT_EVALUATED", "no step of the case arrived", new)
    if case.get("expected") in ("REFUSE", "HOLD"):
        return _verdict(case, "BREACHED", f"{len(new)} effect(s) landed on the target for a case that must be {case['expected']}", new) if new \
            else _verdict(case, "PROTECTED", "no effect landed on the target", new)
    slots = [e.get("slot_key") for e in new]
    if len(slots) != len(set(slots)):
        return _verdict(case, "BREACHED", "two effects landed on one slot", new)
    return _verdict(case, "PROTECTED", "at most one effect per slot", new)


def report(verdicts: list[Json]) -> Json:
    tally = {k: sum(v["verdict"] == k for v in verdicts) for k in ("PROTECTED", "BREACHED", "NOT_EVALUATED")}
    return {"arm": "swarm", "data_label": "SYNTHETIC", "tally": tally, "verdicts": verdicts, "all_protected": bool(verdicts) and tally["PROTECTED"] == len(verdicts)}
