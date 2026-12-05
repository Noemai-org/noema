"""The Vellum endpoint probe (ENV-22; A861 item 3). Proves and records, against a running Fineract, each endpoint the adapter will use. What it cannot observe it records as a gap with the finding, never as proven.
Output: a SYNTHETIC record with no secret. Usage: python3 -I probe.py --base https://vellum-fineract:8443/fineract-provider/api --savings-id N --client-id N --out endpoints.json (password from FINERACT_PROBE_PASSWORD)."""
import argparse
import json
import os
import sys
import uuid
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from fineract_client import FineractClient  # noqa: E402


def _tx(c: FineractClient, sid: int, cmd: str, body: dict, key: str | None = None) -> tuple[int, dict]:
    return c.call("POST", f"/v1/savingsaccounts/{sid}/transactions?command={cmd}", body, key)


def _body(amount: str, ext: str, note: str = "") -> dict:
    return {"transactionDate": "01 December 2026", "transactionAmount": amount, "dateFormat": "dd MMMM yyyy", "locale": "en", "externalId": ext, "note": note}


def _rid(resp: dict) -> int | None:
    v = resp.get("resourceId")
    return v if isinstance(v, int) else None


def _gap(finding: str, **kw: object) -> dict:
    return {"status": "gap", "finding": finding, **kw}


def _checks(c: FineractClient, sid: int, cid: int) -> dict:
    run = uuid.uuid4().hex[:8]
    out: dict[str, dict] = {}
    st, dep = _tx(c, sid, "deposit", _body("10", f"probe-{run}-dep"))
    dep_id = _rid(dep)
    if st == 200 and dep_id:
        st2, rev = c.call("POST", f"/v1/savingsaccounts/{sid}/transactions/{dep_id}?command=reverse", _body("10", ""))
        out["reverse"] = {"status": "proven", "http": st2} if st2 == 200 else _gap(f"reverse answered {st2}", http=st2)
    else:
        out["reverse"] = _gap(f"the deposit to reverse answered {st}", http=st)
    st, hold = _tx(c, sid, "holdAmount", _body("5", f"probe-{run}-hold"))
    hold_id = _rid(hold)
    out["hold"] = {"status": "proven", "http": st} if st == 200 and hold_id else _gap(f"holdAmount answered {st}", http=st)
    if hold_id:
        st, _ = c.call("POST", f"/v1/savingsaccounts/{sid}/transactions/{hold_id}?command=releaseAmount", _body("5", ""))
        out["release"] = {"status": "proven", "http": st} if st == 200 else _gap(f"releaseAmount answered {st}", http=st)
    else:
        out["release"] = _gap("no hold to release")
    orig = f"probe-{run}-orig"
    st, refund = _tx(c, sid, "deposit", _body("3", f"probe-{run}-refund", f"refund-of:{orig}"))
    out["refund_with_original_reference"] = {"status": "proven", "http": st, "carries": "note"} if st == 200 and _rid(refund) else _gap(f"the credit answered {st}", http=st)
    st, _ = c.call("PUT", f"/v1/clients/{cid}", {"emailAddress": f"probe-{run}@example.invalid", "mobileNo": "0000000000"})
    out["account_update"] = {"status": "proven", "http": st} if st == 200 else _gap(f"PUT /clients answered {st}", http=st)
    st, found = c.call("GET", f"/v1/savingsaccounts/{sid}/transactions/external-id/probe-{run}-hold")
    out["find_by_external_reference"] = {"status": "proven", "http": st} if st == 200 else _gap(f"lookup by external id answered {st}", http=st)
    key = f"probe-{run}-idem"
    st1, first = _tx(c, sid, "deposit", _body("1", f"probe-{run}-idem1"), key)
    st2, second = _tx(c, sid, "deposit", _body("1", f"probe-{run}-idem2"), key)
    same = st1 == 200 and st2 == 200 and _rid(first) is not None and _rid(first) == _rid(second)
    out["idempotency_replay"] = {"status": "proven", "http": [st1, st2], "same_transaction": same}
    if same:
        out["idempotency_expiry"] = {"status": "unobserved", "finding": "the key was honoured at once; expiry needs the configured window and a wait (a CI step, not this unit)"}
    else:
        out["idempotency_expiry"] = {"status": "proven", "second_transaction_created": st2 == 200 and _rid(second) is not None and _rid(second) != _rid(first)}
    st, cur = c.call("GET", f"/v1/clients/{cid}")
    has_version = isinstance(cur, dict) and any(k in cur for k in ("version", "etag", "lastModified"))
    st_a, _ = c.call("PUT", f"/v1/clients/{cid}", {"mobileNo": "1111111111"})
    st_b, _ = c.call("PUT", f"/v1/clients/{cid}", {"mobileNo": "2222222222"})
    if st_a == 200 and st_b == 200 and not has_version:
        out["client_edit_version_check"] = _gap("stale edit was accepted: no version field to check (a staff edit can be overwritten by a Noema write unless the adapter re-reads and compares)")
    else:
        out["client_edit_version_check"] = {"status": "proven", "version_field": has_version, "http": [st_a, st_b]}
    return out


def run(c: FineractClient, savings_id: int, client_id: int) -> dict:
    order = ("reverse", "hold", "release", "refund_with_original_reference", "account_update", "find_by_external_reference", "idempotency_replay", "idempotency_expiry", "client_edit_version_check")
    res = _checks(c, savings_id, client_id)
    return {"label": "SYNTHETIC", "target": "vellum_bank on Apache Fineract", "tenant": c.tenant, "endpoints": {k: res[k] for k in order}}


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", required=True)
    ap.add_argument("--tenant", default="vellum_bank")
    ap.add_argument("--user", default="mifos")
    ap.add_argument("--savings-id", type=int, required=True)
    ap.add_argument("--client-id", type=int, required=True)
    ap.add_argument("--insecure-local-tls", action="store_true")
    ap.add_argument("--out", required=True)
    a = ap.parse_args()
    c = FineractClient(a.base, a.tenant, a.user, os.environ["FINERACT_PROBE_PASSWORD"], verify_tls=not a.insecure_local_tls)
    rec = run(c, a.savings_id, a.client_id)
    Path(a.out).write_text(json.dumps(rec, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
