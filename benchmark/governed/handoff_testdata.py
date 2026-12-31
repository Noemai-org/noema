"""Synthetic Records of a handled ESCALATE for the tests of BEN-42: what the core writes when Trust hands a matter off, an operator opens it and Outcome reads the opening back. SYNTHETIC (AGENT-25).

The events, their writers and their payload are those of record-event 4.13 and handoff-verdict-payload.v1; the verdict's payload is withheld in the served reconstruction, as the core withholds it."""
import json
import shutil
import tempfile
from pathlib import Path
from typing import Any

from benchmark.contracts import SCHEMAS, Contracts
from benchmark.runner.testdata import reconstruction

Json = dict[str, Any]
REF = "hof_SYNTH0001"
LATER = "hof_SYNTH0002"  # of DECIDE_AGAIN


def body(*steps: str, before: list[str] | None = None, mode: str | None = "ASSISTED", reasons: Any = None, stands: str = REF, writes: list[tuple[str, str]] | None = None) -> Json:
    """The Record of one case: the events `before`, then one event a step. Steps: DECIDE, DECIDE_AGAIN, REJECT, OPEN, VERIFY; a test changes what it needs on the events themselves.
    `mode` is the mode Trust writes on the decision, None for a Record that serves none (the core does not serve it yet).
    `reasons` are the reason codes of the decisions, in their order; `stands` is the reference the opening and its verdict name."""
    kinds = {"DECIDE": "DECISION_MADE", "DECIDE_AGAIN": "DECISION_MADE", "REJECT": "DECISION_MADE", "OPEN": "HANDOFF_OPENED", "VERIFY": "VERDICT"}
    first = ["INPUT_RECEIVED", *(before or [])]
    doc = reconstruction("ESCALATE", events=[*first, *(kinds[s] for s in steps)], writes=writes, explicit_targets=bool(writes))
    decisions: list[Json] = []
    for step, event in zip(steps, doc["events"][len(first):], strict=True):
        if kinds[step] == "DECISION_MADE":
            event["object_ref"] = "dec_" + ("SYNTH0002" if step == "DECIDE_AGAIN" else "SYNTH0001")
            facts = {"decision_outcome": "REJECT" if step == "REJECT" else "ESCALATE", **({"mode": mode} if mode is not None else {})}
            if reasons is not None:
                facts["reason_codes"] = reasons[len(decisions)]
            decisions.append({"record_event_id": event["event_id"], "object_ref": event["object_ref"], "basis": "RULE", "facts": facts})
        elif step == "OPEN":
            event.update(schema_version="4.13", object_ref=stands, written_by="admin", actor="operator:synthetic-ops")
            doc.setdefault("payloads", []).append({"record_event_id": event["event_id"], "event_type": "HANDOFF_OPENED", "payload": {"handoff_ref": stands}})
        else:
            event.update(object_ref=stands, written_by="core-outcome", actor="core-outcome")
    next(s for s in doc["sections"] if s["kind"] == "DECISION")["items"] = decisions
    return doc


def handled(**kwargs: Any) -> Json:
    return body("DECIDE", "OPEN", "VERIFY", **kwargs)


def of_type(doc: Json, event_type: str) -> Json:
    """The first event of a type, to be changed in place."""
    return next(e for e in doc["events"] if e["event_type"] == event_type)


def contracts() -> Contracts:
    """The repository's contracts, with the event type HANDOFF_OPENED (record-event 4.13, EXE-18) where a schema lists event types and does not have it yet. Once that contract is merged this changes nothing."""
    with tempfile.TemporaryDirectory() as folder:
        root = Path(folder) / "schemas"
        shutil.copytree(SCHEMAS, root)
        for name in ("record-event.v4.json", "record-event.v5.json"):
            document = json.loads((root / name).read_text(encoding="utf-8"))
            listed = document["$defs"]["RecordEventType"]["enum"]
            listed += [t for t in ["HANDOFF_OPENED"] if t not in listed]
            (root / name).write_text(json.dumps(document), encoding="utf-8")
        document = json.loads((root / "reconstruction.v4.json").read_text(encoding="utf-8"))
        listed = document["$defs"]["PayloadEntry"]["properties"]["event_type"]["enum"]
        listed += [t for t in ["HANDOFF_OPENED"] if t not in listed]
        (root / "reconstruction.v4.json").write_text(json.dumps(document), encoding="utf-8")
        return Contracts(root)
