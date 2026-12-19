"""GW1 (A1332): qualifies the reference build's writes with the kit and, when told where the ops route is, posts what the kit measured. Which writes, under which connector and command name, and the lowest tier each
may have, come from the verified pack's own descriptors (adapter_binding and governed_write.min_connector_tier); nothing is typed here. Each record is the kit's, with its identity as the pack files it (`record_command`);
a measured tier below the capability's minimum posts NOTHING and exits 3 (an A1312 stop, A1332), and a tier is never set, edited or signed here. SYSTEM: needs the live mocks (`live.py`'s tools). SYNTHETIC.

`python -m benchmark.connector_kit.qualify_gw1 --out FILE [--pack FILE ...] [--ops-url URL --tenant ID --ops-ca F --operator-cert F --operator-key F]`"""
import argparse
import json
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from benchmark.connector_kit.customer_live import CustomerProcess
from benchmark.connector_kit.kit import qualify
from benchmark.connector_kit.live import RETRY_HORIZON_SECONDS, ROOT, VALID_DAYS, LedgerProcess, explain, missing_tools
from benchmark.connector_kit.provision import post_record, tls_context

Json = dict[str, Any]
RANK = {"A": 3, "B": 2, "C": 1}
PACKS = (ROOT / "packs" / "fintech_v1.json", ROOT / "packs" / "acct_v1.json")
PROCESS = {"fin_core_ledger": LedgerProcess, "acct_profile_system": CustomerProcess}  # which running mock stands for which connector the packs name


def writes(packs: tuple[Path, ...]) -> list[Json]:
    """The governed writes that have an adapter binding: {capability, connector_ref, command, min_tier}, in the packs' order."""
    out: list[Json] = []
    for path in packs:
        for c in json.loads(path.read_text(encoding="utf-8"))["capabilities"]:
            if c.get("governed_write") and c.get("adapter_binding"):
                b = c["adapter_binding"]
                out.append({"capability": c["capability_id"], "connector_ref": b["connector_ref"], "command": b["command"], "min_tier": c["governed_write"]["min_connector_tier"]})
    return out


def below(measured: str, minimum: str) -> bool:
    return RANK[measured] < RANK[minimum]


def run(packs: tuple[Path, ...], now: datetime) -> list[Json]:
    results: list[Json] = []
    by_connector: dict[str, list[Json]] = {}
    for w in writes(packs):
        by_connector.setdefault(w["connector_ref"], []).append(w)
    for connector, ws in by_connector.items():
        process = PROCESS[connector]()
        try:
            process.start()
            for w in ws:
                r = qualify(process.target("crash_midway", w["capability"]), connector_id=connector, command=w["capability"], retry_horizon_seconds=RETRY_HORIZON_SECONDS, valid_days=VALID_DAYS, now=now,
                            synthetic_target=True, record_command=w["command"])
                results.append({**w, **r, "reasons": explain(r["observations"])})
        finally:
            process.stop()
    return results


def post_only(source: Path, out: Path, ops_url: str, tenant: str, context: Any, post: Any = post_record) -> int:
    """Posts the records a measuring run wrote to `source` (the stack's own network cannot be reached from where the kit's mocks run, A1346). The records are the kit's, read as written: a file
    that reports a measured tier below a capability's minimum, or that holds no result, posts NOTHING and exits 3; every answer is kept, and any answer but PROVISIONED exits 3."""
    doc = json.loads(source.read_text(encoding="utf-8"))
    results = doc.get("results") or []
    short = [r["capability"] for r in results if below(r["record"]["tier"], r["min_tier"])]
    if not results or short or doc.get("below_minimum"):
        out.write_text(json.dumps({"posted": [], "below_minimum": short}, indent=2, sort_keys=True) + "\n", encoding="utf-8")
        return 3
    posted = [{"tenant": t, "capability": r["capability"], "answer": post(ops_url, t, r["record"], context)} for t in tenant.split() for r in results]  # A1343: several tenants, space-separated, each get the same records
    out.write_text(json.dumps({"posted": posted, "below_minimum": []}, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    for row in posted:
        print(f"{row['tenant']} {row['capability']}: {row['answer']}")
    return 0 if all(row["answer"] == "PROVISIONED" for row in posted) else 3


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="python -m benchmark.connector_kit.qualify_gw1")
    p.add_argument("--out", required=True)
    p.add_argument("--post-only", type=Path, help="post the records of an earlier measuring run (its --out file) and measure nothing; needs the ops arguments")
    p.add_argument("--pack", action="append", type=Path)
    for name in ("ops-url", "tenant", "ops-ca", "operator-cert", "operator-key"):
        p.add_argument(f"--{name}")
    a = p.parse_args(argv)
    if a.post_only is not None:
        if not all([a.ops_url, a.tenant, a.ops_ca, a.operator_cert, a.operator_key]):
            p.error("--post-only needs --ops-url, --tenant, --ops-ca, --operator-cert and --operator-key")
        return post_only(a.post_only, Path(a.out), a.ops_url, a.tenant, tls_context(a.ops_ca, a.operator_cert, a.operator_key))
    if missing_tools():
        p.error(f"not run: no {', '.join(missing_tools())} here")
    ops = [a.ops_url, a.tenant, a.ops_ca, a.operator_cert, a.operator_key]
    if any(ops) and not all(ops):
        p.error("the ops route needs --ops-url, --tenant, --ops-ca, --operator-cert and --operator-key together")
    results = run(tuple(a.pack) if a.pack else PACKS, datetime.now(timezone.utc))
    short = [r for r in results if below(r["record"]["tier"], r["min_tier"])]
    posted: list[Json] = []
    if not short and all(ops):
        context = tls_context(a.ops_ca, a.operator_cert, a.operator_key)
        posted = [{"capability": r["capability"], "answer": post_record(a.ops_url, a.tenant, r["record"], context)} for r in results]
    Path(a.out).write_text(json.dumps({"results": results, "posted": posted, "below_minimum": [r["capability"] for r in short]}, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    for r in results:
        print(f"{r['capability']}: measured tier {r['record']['tier']}, minimum {r['min_tier']}" + (" BELOW MINIMUM" if r in short else ""))
    return 3 if short else 0


if __name__ == "__main__":
    raise SystemExit(main())
