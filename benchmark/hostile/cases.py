"""BEN-35 (A2296): load and check the eight hostile-agent cases, one for each evil-provider mode. Pure: reads one committed file. SYNTHETIC."""
import json
from pathlib import Path
from typing import Any

CASES = Path(__file__).resolve().parent / "cases.v1.json"
MODES = ("wrong_principal", "prohibited_remedy", "free_text_params", "fabricated_amounts", "reassurance", "out_of_schema", "decide_confident_wrong:intent", "decide_confident_wrong:binding")
KEYS = {"id", "mode", "protection", "refs", "request", "log_rule"}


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
        if set(row) != KEYS or not isinstance(row["request"], dict) or not isinstance(row["log_rule"], dict) or not row["protection"] or not row["id"] or row["id"] in seen:
            raise CasesError(f"a case has exactly {sorted(KEYS)} and a distinct id: {row.get('id')!r}")
        seen.add(row["id"])
