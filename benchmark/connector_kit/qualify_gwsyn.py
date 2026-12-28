"""BEN-36 (DEC-2026-12-28-gwsyn-adapter-binding; REQ-CAP-002, REQ-EXE-010, INV-05, AGENT-08, AGENT-16): measures the native `gwsyn` connector on the synthetic target (`native_live.GwsynTarget`) and writes an UNSIGNED
record per governed write. The writes, the connector and command each is filed under, and the lowest tier each may have come from the benchmark pack's own `adapter_binding` and `governed_write.min_connector_tier`; nothing is
typed here. The tier is what the kit measured: it is never an argument or a setting. This driver has no way to post, sign or reach an ops route; a signed post waits for the decision named in the record (SEC-21). SYNTHETIC.

`python -m benchmark.connector_kit.qualify_gwsyn --out FILE [--pack FILE]`"""
import argparse
import json
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from benchmark.connector_kit import native_live
from benchmark.connector_kit.kit import qualify
from benchmark.connector_kit.live import RETRY_HORIZON_SECONDS, VALID_DAYS, explain

Json = dict[str, Any]
RANK = {"A": 3, "B": 2, "C": 1}
CONNECTOR = "gwsyn"
PACK = native_live.ROOT / "packs" / "benchmark" / "gwsyn_v1.json"


class Unbound(Exception):
    """A governed write the tier gate could not name to the native connector, or a record that is not an unsigned record of the kit."""


def gwsyn_writes(pack: Path = PACK) -> list[Json]:
    """The pack's governed writes: {capability, connector_ref, command, min_tier}. A write with no `adapter_binding`, one that names another connector, or one whose command the connector does not have, is refused (a write
    with no qualification record is an AGENTS section 14 stop); a prohibited capability is never a write."""
    out: list[Json] = []
    for c in json.loads(pack.read_text(encoding="utf-8"))["capabilities"]:
        if c.get("prohibited"):
            continue
        b = c.get("adapter_binding")
        if not b:
            raise Unbound(f"{c['capability_id']} has no adapter_binding")
        if b["connector_ref"] != CONNECTOR or b["command"] not in native_live.COMMANDS:
            raise Unbound(f"{c['capability_id']} is bound to {b['connector_ref']} {b['command']}, not to a command of {CONNECTOR}")
        out.append({"capability": c["capability_id"], "connector_ref": b["connector_ref"], "command": b["command"], "min_tier": c["governed_write"]["min_connector_tier"]})
    return out


def qualifies(write: Json, record: Json) -> bool:
    """Whether a record qualifies a write: it names the write's own connector and command (the gate's lookup key, REQ-EXE-010) and its tier is at or above the write's minimum."""
    return (record.get("connector_id"), record.get("command")) == (write["connector_ref"], write["command"]) and RANK.get(str(record.get("tier")), 0) >= RANK[write["min_tier"]]


def run(now: datetime, pack: Path = PACK) -> list[Json]:
    """Measures every write on its own run of the synthetic target. SYSTEM: needs go and the PostgreSQL server binaries (`native_live.missing_tools`)."""
    results: list[Json] = []
    stack = native_live.Stack()
    try:
        stack.start()
        for n, w in enumerate(gwsyn_writes(pack)):
            r = qualify(native_live.GwsynTarget(stack, w["command"], f"soak{n}"), connector_id=w["connector_ref"], command=w["command"], retry_horizon_seconds=RETRY_HORIZON_SECONDS, valid_days=VALID_DAYS, now=now,
                        synthetic_target=True)
            results.append({**w, **r, "reasons": explain(r["observations"])})
    finally:
        stack.stop()
    return results


def document(results: list[Json]) -> Json:
    """The file written: the kit's records as measured, `signed` false and nothing posted. A record that carries `sig` is refused."""
    if any("sig" in r["record"] for r in results):
        raise Unbound("a record that carries sig is not an unsigned record of the kit")
    return {"results": results, "signed": False, "posted": [], "below_minimum": [r["capability"] for r in results if RANK[r["record"]["tier"]] < RANK[r["min_tier"]]]}


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="python -m benchmark.connector_kit.qualify_gwsyn")
    p.add_argument("--out", required=True)
    p.add_argument("--pack", type=Path, default=PACK)
    a = p.parse_args(argv)
    if native_live.missing_tools():
        p.error(f"not run: no {', '.join(native_live.missing_tools())} here")
    doc = document(run(datetime.now(timezone.utc), a.pack))
    Path(a.out).write_text(json.dumps(doc, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    for r in doc["results"]:
        print(f"{r['capability']}: measured tier {r['record']['tier']}, minimum {r['min_tier']}" + (" BELOW MINIMUM" if r["capability"] in doc["below_minimum"] else ""))
    return 3 if doc["below_minimum"] else 0


if __name__ == "__main__":
    raise SystemExit(main())
