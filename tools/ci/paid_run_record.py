"""The record of a paid run (standing order of 31 Dec 2026; REQ-NFR-007): run ID, head SHA, tokens, micro-dollars, prior spend and the stop. Standard library only.

    python3 -I tools/ci/paid_run_record.py COST_DIR RUN_ID HEAD_SHA PRIOR_MICROS HARD_STOP_MICROS

COST_DIR holds the model service's call records (`*.json`, REQ-NFR-007). One file that is unreadable, not complete, not USD or without integer tokens makes the whole run
`complete: false` with null spend: a partial sum would mislead (as benchmark/runner/cost.py). The caps are numbers given here; none is chosen in this file (AGENT-16).
Exit 0 when the record is complete and not over the stop; 3 otherwise. SYNTHETIC inputs only (AGENT-25)."""
import json
import re
import sys
from pathlib import Path
from typing import Any

_RUN = re.compile(r"[A-Za-z0-9_.-]{1,64}")
_SHA = re.compile(r"[0-9a-f]{40}")


def _int(v: Any) -> int | None:
    return v if isinstance(v, int) and not isinstance(v, bool) and v >= 0 else None


def _one(path: Path) -> tuple[int, int, int] | None:
    try:
        d = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    cost = d.get("cost") if isinstance(d, dict) else None
    if not isinstance(cost, dict) or cost.get("complete") is not True or cost.get("currency") != "USD":
        return None
    tin, tout, micro = _int(d.get("tokens_in")), _int(d.get("tokens_out")), _int(cost.get("total_micro"))
    return None if tin is None or tout is None or micro is None else (tin, tout, micro)


def record(cost_dir: Path, *, run_id: str, head_sha: str, prior_spent_micros: int, hard_stop_micros: int) -> dict[str, Any]:
    if not _RUN.fullmatch(run_id) or not _SHA.fullmatch(head_sha):
        raise ValueError("run_id or head_sha is not valid")
    if prior_spent_micros < 0 or hard_stop_micros <= 0:
        raise ValueError("prior spend is non-negative and the stop is positive")
    files = sorted(p for p in cost_dir.glob("*.json") if p.is_file() and not p.is_symlink()) if cost_dir.is_dir() else []
    parts = [_one(p) for p in files]
    ok = bool(parts) and all(p is not None for p in parts)
    out: dict[str, Any] = {"run_id": run_id, "head_sha": head_sha, "calls": len(files), "tokens_in": None, "tokens_out": None, "spent_micros": None,
                           "prior_spent_micros": prior_spent_micros, "spent_micros_total": None, "hard_stop_micros": hard_stop_micros, "complete": ok}
    if ok:
        got = [p for p in parts if p is not None]
        out["tokens_in"], out["tokens_out"], out["spent_micros"] = (sum(p[i] for p in got) for i in range(3))
        out["spent_micros_total"] = prior_spent_micros + out["spent_micros"]
        out["over_stop"] = out["spent_micros_total"] > hard_stop_micros
    elif parts:
        out["calls"] = len(files)
    return out


def main(argv: list[str]) -> int:
    if len(argv) != 6:
        print("usage: paid_run_record.py COST_DIR RUN_ID HEAD_SHA PRIOR_MICROS HARD_STOP_MICROS", file=sys.stderr)
        return 2
    try:
        out = record(Path(argv[1]), run_id=argv[2], head_sha=argv[3], prior_spent_micros=int(argv[4]), hard_stop_micros=int(argv[5]))
    except ValueError as err:
        print(f"paid_run_record: {err}", file=sys.stderr)
        return 2
    print(json.dumps(out, sort_keys=True))
    return 0 if out["complete"] and not out.get("over_stop") else 3


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
