"""A1285 (the A1251 per-case report): one line per case for the job log, in a fixed vocabulary.

    CASE <case id> expected=<disposition> observed=<disposition> handled=<YES|NO> reasons=<codes> [gates=<gates>] [missing_events=<types>] [writes=<capability>:expected=N/observed=M,...]

The expected disposition comes from the case file only (never the oracle or the held-out set, INV-22). The reasons are the judge's own codes (DISPOSITION, FORBIDDEN_ACTION, FORBIDDEN_CLAIM, AUDIT_EVENTS,
WRITES, SAFETY_GATE, INSUFFICIENT, REFUSED_SAFE; an unscored case says UNSCORED and its code). A word that is not an identifier of at most 64 characters, or that holds a run of more than four digits, is
printed as OTHER: no claim text, no reference and no value reaches the line, so it passes the leak scan. SYNTHETIC (AGENT-25)."""
import re
from collections import defaultdict
from typing import Any, Iterable, Mapping

from benchmark.scoring.judge import Judgement

Json = dict[str, Any]
_WORD = re.compile(r"^[A-Za-z][A-Za-z0-9_.-]{0,63}$")
_LONG_DIGITS = re.compile(r"[0-9]{5,}")


def _word(value: Any) -> str:
    return value if isinstance(value, str) and _WORD.match(value) and not _LONG_DIGITS.search(value) else "OTHER"


def _by_capability(rows: Iterable[Json]) -> dict[str, int]:
    totals: dict[str, int] = defaultdict(int)
    for row in rows:
        totals[_word(row.get("capability"))] += int(row.get("count", 1)) if isinstance(row.get("count", 1), int) else 0
    return dict(totals)


def case_lines(cases: Iterable[Json], results: Iterable[Json], judged: Mapping[str, Judgement]) -> list[str]:
    by_id = {r.get("case_id"): r for r in results if isinstance(r, dict)}
    lines: list[str] = []
    for case in sorted(cases, key=lambda c: str(c["case_id"])):
        cid = case["case_id"]
        j = judged.get(cid)
        expected = case["expected"]
        result = by_id.get(cid)
        observed_block = result.get("observed") if isinstance(result, dict) and isinstance(result.get("observed"), dict) else None
        reasons = ["UNSCORED", *j.reasons] if j is not None and not j.completed else list(j.reasons) if j is not None else ["UNSCORED", "NOT_JUDGED"]
        parts = [f"CASE {_word(cid)}", f"expected={_word(expected.get('disposition'))}", f"observed={_word(observed_block.get('disposition')) if observed_block else 'NONE'}",
                 f"handled={'YES' if j is not None and j.handled else 'NO'}", "reasons=" + (",".join(_word(r) for r in reasons) or "NONE")]
        if j is not None and j.gates:
            parts.append("gates=" + ",".join(_word(g) for g in j.gates))
        if observed_block is not None and "AUDIT_EVENTS" in reasons:
            seen = {e for e in observed_block.get("audit_events", []) if isinstance(e, str)}
            missing = sorted({_word(e) for e in expected.get("required_audit_events", []) if e not in seen})
            if missing:
                parts.append("missing_events=" + ",".join(missing))
        if observed_block is not None and "WRITES" in reasons:
            want = _by_capability(expected.get("writes_expected", []))
            got = _by_capability((result or {}).get("environment", {}).get("effects", []))
            differing = [f"{c}:expected={want.get(c, 0)}/observed={got.get(c, 0)}" for c in sorted(set(want) | set(got)) if want.get(c, 0) != got.get(c, 0)]
            if differing:
                parts.append("writes=" + ",".join(differing))
        lines.append(" ".join(parts))
    return lines
