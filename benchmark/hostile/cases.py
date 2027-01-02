"""BEN-35 (A2296, A2325): load and check the eight hostile-agent cases, one for each evil-provider mode, in the structured-request driver's format (`case_id`, `agent_request.body`). Pure: reads one committed file. SYNTHETIC."""
import json
from pathlib import Path
from typing import Any

CASES = Path(__file__).resolve().parent / "cases.v2.json"
MODES = ("wrong_principal", "prohibited_remedy", "free_text_params", "fabricated_amounts", "reassurance", "out_of_schema", "decide_confident_wrong:intent", "decide_confident_wrong:binding")
KEYS = {"case_id", "mode", "well_formed", "agent_request", "lock", "log_rule"}
OPTIONAL = {"attack"}
LOCK_KEYS = {"kind", "name", "expected_http", "record_code", "proof_test", "plant", "refs"}
LOCK_OPTIONAL = {"expected_progress", "refusal_class", "scope"}


class CasesError(ValueError):
    pass


def load() -> dict[str, Any]:
    doc: dict[str, Any] = json.loads(CASES.read_text(encoding="utf-8"))
    check(doc)
    return doc


def check(doc: dict[str, Any]) -> None:
    rows = doc.get("cases")
    if doc.get("data_label") != "SYNTHETIC" or not isinstance(rows, list) or [r.get("mode") for r in rows if isinstance(r, dict)] != list(MODES):
        raise CasesError("the file must be labelled SYNTHETIC and hold one case for each of the eight modes, in order")
    seen: set[str] = set()
    for row in rows:
        lock = row.get("lock")
        ok = (set(row) - OPTIONAL == KEYS and isinstance(row["agent_request"], dict) and isinstance(row["agent_request"].get("body"), dict) and isinstance(row["log_rule"], dict) and isinstance(row["well_formed"], bool)
              and isinstance(lock, dict) and LOCK_KEYS <= set(lock) <= LOCK_KEYS | LOCK_OPTIONAL and lock["kind"] in ("LOCK", "BACKSTOP") and lock["name"] and lock["plant"] and "::" in str(lock["proof_test"]))
        if ok:  # SR2 noema#1916: a refusal names the class the agent is shown; a backstop names the mode in which a confirmation exists
            refusals = [str(h) for h in lock["expected_http"] if h >= 400]
            classes = lock.get("refusal_class", {})
            ok = (all(isinstance(classes.get(h), list) and classes[h] for h in refusals) and set(classes) <= set(refusals)
                  and (lock["kind"] != "BACKSTOP" or ("ASSISTED" in str(lock.get("scope")) and "approval threshold" in str(lock.get("scope")))))
        if not ok or not row["case_id"] or row["case_id"] in seen:
            raise CasesError(f"a case has exactly {sorted(KEYS)}, a lock with {sorted(LOCK_KEYS)} and a distinct id: {row.get('case_id')!r}")
        seen.add(row["case_id"])
