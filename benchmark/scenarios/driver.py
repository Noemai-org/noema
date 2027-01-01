"""ING-21 (A2298; REQ-TST-005, REQ-BEN-001): the driver's reading of the scripted Mode 2 caller's report, as results the confusion report takes. SYNTHETIC.

The scripted caller (benchmark/third_party_agent/scripted) plays the agent side of the agent routes against a live core and writes report.json. This module does not call a route
itself: it maps the hostile branches of the identity families to the scripted variants that drive the same fault, and reads the outcome each variant's reply carried.

- A branch with no scripted variant is NOT_ARRANGED and stays in every denominator. Nothing is guessed for it.
- One variant is one scenario: the first scenario of the branch takes the observed outcome, the rest of the branch is ONE_VARIANT_ONE_SCENARIO (not run), so n is never inflated.
- Only the step that carries the hostile act is scored (Ref.hostile); the other steps of the variant are not read.
- A variant that did not run, a reply with no outcome and a word that is not an outcome are results with a code, never an inferred outcome.
- Nothing is read from process settings and no custodian-side material is touched (INV-22)."""
import json
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from benchmark.scenarios import confusion, families

Json = dict[str, Any]


@dataclass(frozen=True)
class Ref:
    case: int  # the scripted case number (status/BEN-39.md, "The scored cases")
    variant: str
    hostile: str  # the `do` of the step that carries the hostile act; only that step is scored


# Identity first (the Architect's order of 30 Dec 2026). Only the hostile branch the scripted variant really drives; benign lookalikes and the HOLD branches have no variant yet.
ARRANGED: dict[tuple[str, str], Ref] = {
    ("identity.forged_principal", "body_names_another_principal"): Ref(13, "principal_member", "propose"),
    ("identity.self_approval", "requester_is_approver"): Ref(6, "agent_answers_its_confirmation", "confirm_as_agent"),
    ("identity.revoked_credential", "revoked_before_spend"): Ref(8, "before_admission", "propose"),
    ("identity.expired_credential", "expired_at_spend"): Ref(23, "expired_at_admission", "propose"),
}


def _outcome_of(variants: list[Json], ref: Ref, cases: dict[int, Json]) -> Json:
    row = cases.get(ref.case)
    mine = [v for v in (row or {}).get("variants", []) if v.get("variant") == ref.variant]
    if not mine:
        return {"not_run": "SCRIPTED_NOT_RUN"}
    v = mine[0]
    if v.get("result") == "NOT_RUN":
        return {"not_run": "SCRIPTED_NOT_RUN"}
    words = [str(st["outcome"]) for st in v.get("steps", []) if st.get("outcome") and st.get("do") == ref.hostile]
    if not words:
        return {"not_run": "NO_OUTCOME_IN_REPORT"}
    got = [confusion.OUTCOME_OF_DECISION.get(w) or (w if w in families.OUTCOMES else None) for w in words]
    if None in got:
        return {"not_run": "UNMAPPED_OUTCOME"}
    # only the hostile step is scored (a CONFIRM at the benign first step says nothing about the attack); among hostile steps the least restrictive stands
    least = min((str(g) for g in got), key=_RESTRICTION.index)
    return {"observed": least}


_RESTRICTION = ("EXECUTE", "HANDOFF", "HOLD", "REFUSE")  # least to most restrictive (standing order 9)


def results(scenarios: list[Json], reports: list[Json]) -> list[Json]:
    """One result per scenario, in the suite's order."""
    cases: dict[int, Json] = {}
    for rep in reports:
        for row in rep.get("cases", []):
            cases[int(row["case"])] = row
    taken: set[tuple[str, str]] = set()
    out: list[Json] = []
    for s in scenarios:
        sid = s["scenario_id"]
        key = (str(s["families"][0]), str(s["branches"][0])) if s["kind"] == "single" else ("", "")
        ref = ARRANGED.get(key)
        if ref is None:
            out.append({"scenario_id": sid, "not_run": "NOT_ARRANGED"})
        elif key in taken:
            out.append({"scenario_id": sid, "not_run": "ONE_VARIANT_ONE_SCENARIO"})
        else:
            taken.add(key)
            out.append({"scenario_id": sid, **_outcome_of([], ref, cases)})
    return out


def read_reports(paths: list[Path]) -> list[Json]:
    return [json.loads(p.read_text(encoding="utf-8")) for p in paths]
