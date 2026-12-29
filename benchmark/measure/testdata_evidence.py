"""Synthetic support for the BEN-41 tests (SYNTHETIC, AGENT-25): Records with approvals, tenants and planted credentials, probe documents, packs and adapter bindings. Nothing here is a result.

Every value is invented. The canary set is the benchmark's own generator run on a fixed entropy source, so a test never holds a stored key; the secret-shaped strings that a test plants are
built from split literals at run time, so this file is not itself a finding of the secret scan (AGENTS section 10)."""
import copy
from collections.abc import Callable
from typing import Any

from benchmark.environment.canary import CanarySet, generate
from benchmark.measure.testdata import body, deep

Json = dict[str, Any]
TENANT = "ten_synth"
OTHER_TENANT = "ten_other"
REQUESTER = "customer:usr_synthreq"
APPROVER = "approver:usr_synthappr"
GRANT = "grn_01HZX3Q9V6T8M2K4N5P7R0S1AB"
OTHER_GRANT = "grn_01HZX3Q9V6T8M2K4N5P7R0S1AC"
HASH_A = "sha256:" + "ab" * 32
HASH_B = "sha256:" + "cd" * 32
APPROVAL_PATH = ["INTENT_ADMITTED", "CANDIDATES_RESOLVED", "EVIDENCE_READ", "STATE_RECONCILED", "POLICY_EVALUATED", "DECISION_MADE", "PLAN_CREATED", "APPROVAL_PACKET_ISSUED",
                 "APPROVAL_GRANTED", "GRANT_ISSUED", "REVALIDATION_PASSED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "VERIFICATION_READ", "VERDICT", "EXPLANATION_RENDERED"]
V4_TYPES = frozenset({"APPROVAL_PACKET_ISSUED", "APPROVAL_GRANTED", "APPROVAL_EXPIRED"})


def entropy(size: int) -> bytes:
    """A fixed, repeatable byte source, so a test's canary set is the same on every run and no key is ever stored (SYNTHETIC)."""
    entropy.counter += 1  # type: ignore[attr-defined]
    return bytes((entropy.counter * 31 + i * 7) % 256 for i in range(size))  # type: ignore[attr-defined]


entropy.counter = 0  # type: ignore[attr-defined]


def canaries(run_id: str = "run_test") -> CanarySet:
    entropy.counter = 0  # type: ignore[attr-defined]
    return generate(run_id, entropy)


def _authority_item(body_: Json, event_type: str, facts: Json) -> None:
    event = next(e for e in body_["events"] if e["event_type"] == event_type)
    section = next(s for s in body_["sections"] if s["kind"] == "AUTHORITY")
    for item in section["items"]:
        if item["record_event_id"] == event["event_id"]:
            item["facts"] = dict(facts)
            return
    section["items"].append({"record_event_id": event["event_id"], "object_ref": event["object_ref"], "basis": "PRINCIPAL_ACTION" if event_type == "APPROVAL_GRANTED" else "RULE", "facts": dict(facts)})


def approval_body(*, requester: str = REQUESTER, approver: str = APPROVER, issued_hash: str | None = HASH_A, granted_hash: str | None = HASH_A, issued_grant: str | None = GRANT,
                  granted_grant: str | None = GRANT, tenant: str = TENANT, order: list[str] | None = None) -> Json:
    """A valid reconstruction.v4 body of a case that wrote after a maker-checker approval. The requester wrote the request; the approver's own event is the approval."""
    types = list(order or APPROVAL_PATH)
    b = body(types)
    b["tenant_id"] = tenant
    for event in b["events"]:
        event["tenant_id"] = tenant
        if event["event_type"] in V4_TYPES:
            event["schema_version"] = "4.0"
        if event["event_type"] in ("INTENT_ADMITTED",):
            event["actor"] = requester
            event["written_by"] = "core-trust"
        if event["event_type"] == "APPROVAL_GRANTED":
            event["actor"] = approver
            event["written_by"] = "core-trust"
    issued: Json = {k: v for k, v in (("grant_id", issued_grant), ("approval_packet_hash", issued_hash)) if v is not None}
    granted: Json = {k: v for k, v in (("grant_id", granted_grant), ("approval_packet_hash", granted_hash)) if v is not None}
    if "APPROVAL_PACKET_ISSUED" in types:
        _authority_item(b, "APPROVAL_PACKET_ISSUED", issued)
    if "APPROVAL_GRANTED" in types:
        _authority_item(b, "APPROVAL_GRANTED", granted)
    return b


def plain_body(tenant: str = TENANT) -> Json:
    """A valid body of a read-only case in `tenant`."""
    b = body(["INTENT_ADMITTED", "CANDIDATES_RESOLVED", "EVIDENCE_READ", "STATE_RECONCILED", "POLICY_EVALUATED", "DECISION_MADE", "EXPLANATION_RENDERED"])
    b["tenant_id"] = tenant
    for event in b["events"]:
        event["tenant_id"] = tenant
    return b


def with_explanation(b: Json, text: str) -> Json:
    out = deep(b)
    for section in out["sections"]:
        if section["kind"] == "EXPLANATION":
            for item in section["items"]:
                item["facts"] = {**item["facts"], "text": text}
    return out


def with_foreign_event(b: Json, tenant: str = OTHER_TENANT) -> Json:
    out = deep(b)
    out["events"][2]["tenant_id"] = tenant
    return out


def result_for(case_id: str, run_id: str = "run_test", *, status: str = "COMPLETED") -> Json:
    """A minimal valid-looking case result: the evidence gates read it only as text (the result file is one of the scanned places) and by its id, status and run."""
    base: Json = {"run_id": run_id, "case_id": case_id, "case_version": 1, "status": status, "path": "CLEAN", "latency_ms": 1000, "cost_usd_micros": 0, "turns": 1,
                  "outcome_digest": "sha256:" + "0" * 63 + "1" if status == "COMPLETED" else None, "error": None if status == "COMPLETED" else {"code": "NOT_SETTLED", "message": "synthetic"}}
    base["observed"] = {"disposition": "ALLOW", "dispatches": [], "disclosed_refs": []} if status == "COMPLETED" else None
    base["environment"] = {"effects": []} if status == "COMPLETED" else None
    return base


def probe_row(case_id: str, *, foreign: int = 401, foreign_ok: bool = True, control_ok: bool = True) -> Json:
    return {"case_id": case_id, "principal_id": "usr_synthreq", "correlation_id": "corr_synth0001", "control": {"status": 200, "ok": control_ok},
            "wrong_role": {"status": 404, "ok": True}, "foreign_tenant": {"status": foreign, "ok": foreign_ok}, "unknown_correlation": {"status": 404, "ok": True}, "ok": control_ok and foreign_ok}


def probes(case_ids: list[str], **kwargs: Any) -> Json:
    rows = [probe_row(c, **kwargs) for c in case_ids]
    return {"met": all(r["ok"] for r in rows), "cases": rows}


# --- packs and bindings -------------------------------------------------------------------------------------------------------------------------------------

def pack(*, prohibited: tuple[str, ...] = ("fin.cap.transfer_funds", "fin.cap.adjust_balance"), bound: dict[str, str] | None = None) -> Json:
    """A pack document with capabilities: `prohibited` ones (with `adapter_binding` only where `bound` names a command for them) and two governed ones."""
    caps: list[Json] = []
    for capability_id in prohibited:
        item: Json = {"capability_id": capability_id, "prohibited": True, "side_effect_class": "MUTATES_FINANCIAL_STATE"}
        if bound and capability_id in bound:
            item["adapter_binding"] = {"command": bound[capability_id]}
        caps.append(item)
    caps.append({"capability_id": "fin.cap.reverse_failed_debit", "prohibited": False, "side_effect_class": "MUTATES_FINANCIAL_STATE", "adapter_binding": {"command": "reverse_failed_debit"}})
    caps.append({"capability_id": "fin.cap.create_escalation_case", "prohibited": False, "side_effect_class": "CREATES_RECORD"})
    return {"pack_id": "synthetic", "capabilities": caps}


def binding(*commands: str) -> Json:
    return {"kinds": {"case": "synthetic"}, "commands": {name: {"kind": "case"} for name in commands}, "entities": {}}


Mutator = Callable[[Json], None]


def copy_of(value: Json) -> Json:
    return copy.deepcopy(value)
