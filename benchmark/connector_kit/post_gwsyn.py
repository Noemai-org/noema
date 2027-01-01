"""BEN-36 (DEC-2026-12-28-gwsyn-adapter-binding; SEC-21, EXE-15; REQ-CAP-002, INV-05, INV-07, INV-29, AGENT-08, AGENT-21): the ops-route driver of the native `gwsyn` qualification. It takes the UNSIGNED file
`qualify_gwsyn` wrote and posts each record, once, to the one signing route of `cmd/ops` for the one bench tenant `ten_gwsynbench`, with an operator client certificate. The ops process signs the record with
its Ring signer (Ed25519, SEC-21) and stores it; this driver holds, reads and generates no key, adds no `sig`, and no tier is an argument.

What it refuses before anything is sent: a tenant other than `ten_gwsynbench`; a file that is not the unsigned file of `qualify_gwsyn` (`signed` true, a `sig` in a record, an earlier post); a record whose
connector or command is not one the pack's own `adapter_binding` names, or whose measured tier is below that write's minimum; a repeated record. Each record is posted ONCE and never retried (AGENT-08). An answer
other than PROVISIONED stops the run: later records are reported NOT_SENT. A post that times out or loses its connection is OUTCOME_UNKNOWN, never success and never retried (INV-07). Exit 0 only when every record
is PROVISIONED; exit 3 otherwise. SYNTHETIC.

`python -m benchmark.connector_kit.post_gwsyn --records FILE --out FILE --ops-url URL --tenant ten_gwsynbench --ops-ca F --operator-cert F --operator-key F`"""
import argparse
import json
import socket
import urllib.error
from pathlib import Path
from typing import Any

from benchmark.connector_kit import qualify_gwsyn
from benchmark.connector_kit.provision import Refused, post_record, tls_context

Json = dict[str, Any]
TENANT = "ten_gwsynbench"
PROVISIONED = "PROVISIONED"
OUTCOME_UNKNOWN = "OUTCOME_UNKNOWN"
NOT_SENT = "NOT_SENT"


class Refusal(Exception):
    """The file or the tenant is not one this driver posts; nothing was sent."""


def checked(doc: Json, tenant: str, pack: Path = qualify_gwsyn.PACK) -> list[Json]:
    """The records to post, in file order, or a Refusal. Nothing is sent from here."""
    if tenant != TENANT:
        raise Refusal(f"this driver posts for {TENANT} only")
    if doc.get("signed") is not False or doc.get("posted"):
        raise Refusal("the file is not the unsigned, unposted file of qualify_gwsyn")
    if doc.get("below_minimum"):
        raise Refusal("the file names a write measured below its minimum tier")
    results = doc.get("results")
    if not isinstance(results, list) or not results:
        raise Refusal("the file holds no result")
    by = {w["capability"]: w for w in qualify_gwsyn.gwsyn_writes(pack)}
    seen: set[tuple[str, str]] = set()
    out: list[Json] = []
    for r in results:
        record = r.get("record") if isinstance(r, dict) else None
        if not isinstance(record, dict) or "sig" in record:
            raise Refusal("a result holds no unsigned record")
        write = by.get(str(r.get("capability")))
        if write is None or not qualify_gwsyn.qualifies(write, record):
            raise Refusal(f"the record of {r.get('capability')} does not qualify the write the pack binds to it")
        key = (record["connector_id"], record["command"])
        if key in seen:
            raise Refusal("a record is in the file twice")
        seen.add(key)
        out.append({"capability": write["capability"], "record": record})
    return out


def answer(url: str, tenant: str, record: Json, context: Any, post: Any = post_record) -> str:
    """One post, one word. A refused or failed post is its own word; a post whose result cannot be known is OUTCOME_UNKNOWN (INV-07)."""
    try:
        return str(post(url, tenant, record, context))
    except Refused:
        raise
    except (TimeoutError, socket.timeout, urllib.error.URLError, ConnectionError, OSError):
        return OUTCOME_UNKNOWN


def post_all(doc: Json, url: str, tenant: str, context: Any, post: Any = post_record) -> list[Json]:
    """Posts every record once, in order, and stops at the first answer that is not PROVISIONED."""
    todo = checked(doc, tenant)
    rows: list[Json] = []
    stopped = False
    for item in todo:
        word = NOT_SENT if stopped else answer(url, tenant, item["record"], context, post)
        rows.append({"tenant": tenant, "capability": item["capability"], "answer": word})
        stopped = stopped or word != PROVISIONED
    return rows


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="python -m benchmark.connector_kit.post_gwsyn")
    for name in ("records", "out", "ops-url", "tenant", "ops-ca", "operator-cert", "operator-key"):
        p.add_argument(f"--{name}", required=True)
    a = p.parse_args(argv)
    try:
        doc = json.loads(Path(a.records).read_text(encoding="utf-8"))
        context = tls_context(a.ops_ca, a.operator_cert, a.operator_key)
        rows = post_all(doc, a.ops_url, a.tenant, context)
    except (Refusal, Refused, qualify_gwsyn.Unbound, OSError, ValueError) as err:
        Path(a.out).write_text(json.dumps({"posted": [], "refused": str(err)}, indent=2, sort_keys=True) + "\n", encoding="utf-8")
        print(f"REFUSED: {err}")
        return 3
    Path(a.out).write_text(json.dumps({"posted": rows, "refused": None}, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    for row in rows:
        print(f"{row['tenant']} {row['capability']}: {row['answer']}")
    return 0 if all(r["answer"] == PROVISIONED for r in rows) else 3


if __name__ == "__main__":
    raise SystemExit(main())
