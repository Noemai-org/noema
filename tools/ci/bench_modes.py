"""EXE-18 (A2117; REQ-TRU-017, REQ-AUD-001): after `modeinit` gave the bench tenants their capability modes, the Record must say so. SYNTHETIC.

    bench_modes.py --seeds synthetic/modes/bench_modes.synthetic.json --tenants "ten_a ten_b" < ANSWER

ANSWER is what bench_modes.sql printed, one JSON object on each line. For each tenant, and for no other: its class is SYNTHETIC; each capability of the file has exactly one CONFIG_CHANGED event, written by `admin`
for the provisioning operator, that gives it its first setting with the mode of the file; the settings are those and no more. 0 all of it holds, 1 anything else, no answer included: a run then stops before a case."""
import argparse
import json
import sys
from pathlib import Path
from typing import Any

Json = dict[str, Any]
OPERATOR = "op_synthetic_bench"  # the subject of the tokens services/core/cmd/synthetic-operator-idp signs: modeinit takes no name (A2209)
FIRST_VERSION = 1


def problems(seeds: list[Json], tenants: list[str], rows: list[Json]) -> list[str]:
    actor, bad = f"operator:{OPERATOR}", []
    want = sorted((t, s["capability_id"], s["write_mode"], s["read_enabled"], FIRST_VERSION) for t in tenants for s in seeds)
    if not want:
        bad.append("the file and the tenant list name no mode")
    classes = sorted((r["tenant_id"], r["class"]) for r in rows if r["kind"] == "tenant")
    if classes != sorted((t, "SYNTHETIC") for t in tenants):
        bad.append(f"the tenants are {classes}; want {sorted(tenants)}, each SYNTHETIC")
    events = [r for r in rows if r["kind"] == "event"]
    for e in events:
        if (e["actor"], e["written_by"]) != (actor, "admin") or e["payload"].get("before") is not None:
            bad.append(f"{e['tenant_id']} {e['payload']['capability_id']}: not a first setting by {actor} on the admin identity")
    for name, got in (("Record", [(e["tenant_id"], e["payload"]["capability_id"], e["payload"]["after"]) for e in events]), ("settings", [(r["tenant_id"], r["capability_id"], r) for r in rows if r["kind"] == "setting"])):
        have = sorted((t, c, a["write_mode"], a["read_enabled"], a["config_version"]) for t, c, a in got)
        if have != want:
            bad.append(f"the {name} and the file differ: missing {sorted(set(want) - set(have))}, not asked for {sorted(set(have) - set(want))}, {len(have)} in all, want {len(want)}")
    return bad


def main() -> int:
    p = argparse.ArgumentParser(allow_abbrev=False)
    p.add_argument("--seeds", required=True, type=Path)
    p.add_argument("--tenants", required=True, help="the tenants of the stack, separated by spaces")
    a = p.parse_args()
    seeds = json.loads(a.seeds.read_text(encoding="utf-8"))
    try:
        rows = [json.loads(line) for line in sys.stdin if line.strip()]
        bad = problems(seeds, a.tenants.split(), rows)
    except (ValueError, KeyError, TypeError, AttributeError) as error:
        rows, bad = [], [f"the answer cannot be read ({error.__class__.__name__})"]
    for line in bad:
        print(f"bench-modes: {line}", file=sys.stderr)
    if bad:
        return 1
    for r in rows:
        if r["kind"] == "event":
            print(f"bench-modes: on the Record: {r['tenant_id']} {r['payload']['capability_id']} {r['payload']['after']['write_mode']} (SYNTHETIC)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
