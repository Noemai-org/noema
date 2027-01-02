#!/usr/bin/env python3
"""Writes or checks the console's copy of the one definitions file (UI-08 CONSOLE-5; REQ-UI-003; A1903).

docs/design/console-metrics.v1.json is THE definitions file. The console's process cannot read a path outside its module, so it embeds a plain-words extract of it:
services/core/console/definitions/definitions.v1.json holds, for each metric, its id, name, section, definition, computability and the numerator and denominator of its formula (the CSV export's header
block). Internal table and column names, sources, file references and missing-fact notes are not in it. The extract is generated, never edited:

  console_definitions.py --write    write the extract
  console_definitions.py --check    fail (exit 1) when the committed extract is not exactly what the definitions file gives
"""
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
SOURCE = ROOT / "docs" / "design" / "console-metrics.v1.json"
TARGET = ROOT / "services" / "core" / "console" / "definitions" / "definitions.v1.json"
SECTIONS = {
    "needs_attention": "Needs attention", "today_vs_previous": "Today against the same part of the previous period", "safety_strip": "Safety strip", "capabilities": "Capabilities and connectors", "volume": "Volume",
    "resolution": "Completion", "autonomy": "Autonomy", "speed": "Speed", "why_stopped": "Why Decurrent stopped", "approvals": "Approvals", "reliability": "Reliability", "value": "Value",
    "shadow": "SHADOW", "version_markers": "Version changes", "health": "System health", "shell": "Every screen",
}


def build() -> str:
    metrics = json.loads(SOURCE.read_text(encoding="utf-8"))["metrics"]
    items = []
    for m in metrics:
        f = m["formula"]
        items.append({
            "metric_id": m["id"], "name": m["name"], "section": SECTIONS[m["group"]], "definition": m["plain"], "computability": m["computability"],
            "numerator": f.get("numerator"), "denominator": f.get("denominator"),
        })
    return json.dumps({"schema_version": "1.0", "items": items}, indent=1, ensure_ascii=False) + "\n"


def main(argv):
    want = build()
    if "--write" in argv:
        TARGET.parent.mkdir(parents=True, exist_ok=True)
        TARGET.write_text(want, encoding="utf-8")
        print(f"wrote {TARGET.relative_to(ROOT)}")
        return 0
    have = TARGET.read_text(encoding="utf-8") if TARGET.exists() else ""
    if have != want:
        print(f"{TARGET.relative_to(ROOT)} is not what {SOURCE.relative_to(ROOT)} gives: run tools/contracts/console_definitions.py --write", file=sys.stderr)
        return 1
    print("console definitions OK")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
