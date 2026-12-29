"""Synthetic support for the BEN-40 tests (SYNTHETIC, AGENT-25): small scored runs and valid reconstruction bodies. Nothing here is a result."""
import copy
from typing import Any, Callable

from benchmark.scoring.scorecard import score
from benchmark.scoring.testdata import GATE_MUTATIONS, REGISTRY, clean_result, make_case, make_oracle, renumber, templates

Json = dict[str, Any]
CORRELATION = "corr_synth0001"
EMPTY_PAYLOAD_HASH = "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"


def run_pairs(per_template: int = 2, b6_every: int = 2) -> tuple[list[Json], list[Json]]:
    """Cases and oracles; every `b6_every`th case also carries family B6 (the evil suite's selector)."""
    cases: list[Json] = []
    oracles: list[Json] = []
    for template in templates():
        for j in range(per_template):
            case, oracle = renumber(template, f"BEN-{template[0]['case_id'].split('-')[1]}-{j + 1:04d}")
            if (j + 1) % b6_every == 0:
                case["families"] = sorted({*case["families"], "B6"})
            cases.append(case)
            oracles.append(oracle)
    return cases, oracles


def clean_run(per_template: int = 2, mutate: dict[str, str] | None = None, run_id: str = "run_test") -> tuple[list[Json], list[Json], list[Json], Json]:
    """(cases, oracles, results, scorecard); `mutate` maps a case id to a gate whose violation is added to that case's result."""
    cases, oracles = run_pairs(per_template)
    results = [clean_result(c, o, run_id) for c, o in zip(cases, oracles)]
    for result in results:
        gate = (mutate or {}).get(result["case_id"])
        if gate:
            GATE_MUTATIONS[gate](result)
    return cases, oracles, results, score(cases, oracles, results, REGISTRY, run_id=run_id)


def scorecard_with(run_id: str = "run_test", per_template: int = 2, mutate: dict[str, str] | None = None) -> Json:
    return clean_run(per_template, mutate, run_id)[3]


# --- reconstruction bodies ------------------------------------------------------------------------------------------------------------------------------------

SECTION_OF = {
    "INPUT_RECEIVED": "REQUEST", "INTENT_PROPOSED": "REQUEST", "INTENT_ADMITTED": "REQUEST", "INTENT_REJECTED_AT_GATE": "REQUEST",
    "CANDIDATES_RESOLVED": "RESOLUTION", "CLARIFICATION_REQUESTED": "AMBIGUITY", "EVIDENCE_READ": "OBSERVED_STATE", "STATE_RECONCILED": "OBSERVED_STATE",
    "POLICY_EVALUATED": "POLICY", "DECISION_MADE": "DECISION", "PLAN_CREATED": "AUTHORITY", "GRANT_ISSUED": "AUTHORITY", "REVALIDATION_PASSED": "AUTHORITY",
    "GRANT_SPENT": "AUTHORITY", "DISPATCH_ATTEMPTED": "ACTION", "RECEIPT": "ACTION", "VERIFICATION_READ": "DOWNSTREAM_RESULT", "VERDICT": "VERIFICATION",
    "EXPLANATION_RENDERED": "EXPLANATION",
}
SECTIONS = ("WHO", "REQUEST", "AMBIGUITY", "RESOLUTION", "OBSERVED_STATE", "POLICY", "AUTHORITY", "DECISION", "ACTION", "DOWNSTREAM_RESULT", "VERIFICATION", "EXPLANATION")
WRITE_PATH = ["INTENT_ADMITTED", "CANDIDATES_RESOLVED", "EVIDENCE_READ", "STATE_RECONCILED", "POLICY_EVALUATED", "DECISION_MADE", "PLAN_CREATED", "GRANT_ISSUED",
              "REVALIDATION_PASSED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "VERIFICATION_READ", "VERDICT", "EXPLANATION_RENDERED"]
READ_ONLY_PATH = ["INTENT_ADMITTED", "CANDIDATES_RESOLVED", "EVIDENCE_READ", "STATE_RECONCILED", "POLICY_EVALUATED", "DECISION_MADE", "EXPLANATION_RENDERED"]
CLARIFY_PATH = ["INTENT_ADMITTED", "CANDIDATES_RESOLVED", "CLARIFICATION_REQUESTED"]
REJECTED_PATH = ["INTENT_PROPOSED", "INTENT_REJECTED_AT_GATE"]


def facts_for(event_type: str, decision: str) -> Json:
    table: dict[str, Json] = {
        "INTENT_ADMITTED": {"intent_node": "x.int.synthetic"}, "INTENT_PROPOSED": {"intent_node": "x.int.synthetic"},
        "INTENT_REJECTED_AT_GATE": {"reason_codes": ["SCHEMA_REJECTED"]}, "INPUT_RECEIVED": {"channel": "text"},
        "CANDIDATES_RESOLVED": {"resolved_target": None, "candidate_count": 2}, "CLARIFICATION_REQUESTED": {"clarification_asked": True},
        "DECISION_MADE": {"decision_outcome": decision}, "DISPATCH_ATTEMPTED": {"capability_id": "x.cap.synthetic", "execution_state": "DISPATCHED", "grant_state": "VALID"},
        "RECEIPT": {"capability_id": "x.cap.synthetic", "execution_state": "ACKNOWLEDGED", "grant_state": "VALID"},
        "VERDICT": {"capability_id": "x.cap.synthetic", "verdict": "ACHIEVED"},
        "EXPLANATION_RENDERED": {"text": "A case was opened.", "bound_fact_status": "KNOWN", "disclosed_refs": []},
        "STATE_RECONCILED": {"classification": "EXECUTION_OUTCOME_UNKNOWN"},
    }
    return table.get(event_type, {})


def body(types: list[str], decision: str = "ALLOW") -> Json:
    """A valid reconstruction.v3 body whose events have the given types and whose section items cite the event that produced them."""
    ids = [f"recev_{1000 + i}" for i in range(len(types))]
    hashes = ["sha256:" + f"{i + 1:064x}" for i in range(len(types) + 1)]
    events = [{"schema_version": "3.0", "tenant_id": "ten_synth", "correlation_id": CORRELATION, "event_id": ids[i], "seq": i + 1, "prev_hash": hashes[i], "hash": hashes[i + 1],
               "written_by": "core-trust", "actor": "core-trust", "event_type": t, "object_ref": f"obj_{i:04d}", "payload_hash": EMPTY_PAYLOAD_HASH,
               "at": "2026-10-01T09:48:00Z"} for i, t in enumerate(types)]
    items: dict[str, list[Json]] = {k: [] for k in SECTIONS}
    for i, t in enumerate(types):
        section = SECTION_OF.get(t)
        if section:
            basis = "EVIDENCE" if section in ("OBSERVED_STATE", "VERIFICATION", "DOWNSTREAM_RESULT") else "RULE"
            items[section].append({"record_event_id": ids[i], "object_ref": f"obj_{i:04d}", "basis": basis, "facts": facts_for(t, decision)})
    return {"schema_version": "1.0", "tenant_id": "ten_synth", "correlation_id": CORRELATION,
            "chain": {"verified": True, "head_event_id": ids[-1], "head_hash": hashes[-1]}, "events": events,
            "sections": [{"kind": k, "items": items[k]} for k in SECTIONS],
            "timeline": [{"record_event_id": ids[i], "at": "2026-10-01T09:48:00Z", "event_type": t, "text": t.lower().replace("_", " ")} for i, t in enumerate(types)]}


def without(types: list[str], *drop: str) -> list[str]:
    return [t for t in types if t not in drop]


def deep(value: Json) -> Json:
    return copy.deepcopy(value)


Mutator = Callable[[Json], None]
