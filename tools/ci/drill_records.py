"""G3 drill records (OPS-03, REQ-OPS-002, REQ-TST-007): turn the DRILL_RESULT lines of `go test -v` for the drill tests into one record with timings.
Exit 0: every expected drill has a line and no test failed. Exit 1: a test failed. Exit 2: bad input. Exit 3: not run or a drill is missing (never read as done).
Measured times are a SYNTHETIC sandbox's, not an RTO (D-19). Usage: python3 -I tools/ci/drill_records.py --log <go test -v output> --out <record.json>"""
import argparse
import json
import re
import sys
from pathlib import Path
from typing import Any

EXPECTED = (
    "kill_switch_under_load",
    "release_rollback_policy",
    "release_rollback_program",
    "restore",
    "pitr",
    "restart_after_deployment",
    "database_down_before_spend",
    "database_down_after_dispatch",
    "record_outage",
    "soak_short",
)
_LINE = re.compile(r"DRILL_RESULT\s+drill=(\w+)(.*)$")
_PAIR = re.compile(r"\b(\w+)=(\S+)")
_NOTE = re.compile(r"\([^)]*\)")


class DrillError(ValueError):
    pass


def _value(raw: str) -> Any:
    return int(raw) if re.fullmatch(r"-?\d+", raw) else raw


def build(text: str) -> dict[str, Any]:
    drills: list[dict[str, Any]] = []
    for raw in text.splitlines():
        m = _LINE.search(raw)
        if not m:
            continue
        fields = {k: _value(v) for k, v in _PAIR.findall(_NOTE.sub("", m.group(2)))}
        if "SYNTHETIC" not in str(fields.get("dataset", "")) or fields.get("clock") != "wall":
            raise DrillError(f"drill {m.group(1)}: dataset must be labelled SYNTHETIC and the clock must be wall")
        drills.append({"drill": m.group(1), "fields": fields})
    seen = {d["drill"] for d in drills}
    return {"data_label": "SYNTHETIC", "note": "sandbox timings, not an RTO (D-19)", "drills": drills, "missing": [n for n in EXPECTED if n not in seen]}


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--log", required=True)
    ap.add_argument("--out", required=True)
    args = ap.parse_args(argv)
    try:
        text = Path(args.log).read_text(encoding="utf-8")
        rec = build(text)
    except (OSError, DrillError) as exc:
        print(f"drill records: bad input: {exc}", file=sys.stderr)
        return 2
    Path(args.out).write_text(json.dumps(rec, indent=1, sort_keys=True) + "\n", encoding="utf-8")
    if re.search(r"^--- FAIL:", text, re.M):
        print("drill records: a drill test failed", file=sys.stderr)
        return 1
    if rec["missing"]:
        print(f"drill records: NOT RUN or missing: {', '.join(rec['missing'])}", file=sys.stderr)
        return 3
    print(f"drill records: {len(rec['drills'])} drill lines, all {len(EXPECTED)} expected drills present")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
