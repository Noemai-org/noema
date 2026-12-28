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
from seed import PAYMENT_TYPE_ID  # noqa: E402


def _tx(c: FineractClient, sid: int, cmd: str, body: dict, key: str | None = None) -> tuple[int, dict]:
    return c.call("POST", f"/v1/savingsaccounts/{sid}/transactions?command={cmd}", body, key)


def _body(amount: str, ext: str, note: str = "") -> dict:
    return {"transactionDate": "01 December 2026", "transactionAmount": amount, "dateFormat": "dd MMMM yyyy", "locale": "en", "externalId": ext, "note": note}


def _deposit(amount: str, ext: str, note: str = "") -> dict:
    return {**_body(amount, ext, note), "paymentTypeId": PAYMENT_TYPE_ID}


def _hold(amount: str, ext: str) -> dict:
    """A hold takes a reason and no note."""
    body = _body(amount, ext)
    del body["note"]
    return {**body, "reasonForBlock": "SYNTHETIC probe hold"}


def _rid(resp: dict) -> int | None:
    v = resp.get("resourceId")
    return v if isinstance(v, int) else None


def _gap(finding: str, **kw: object) -> dict:
    return {"status": "gap", "finding": finding, **kw}


def _version_check(c: FineractClient, cid: int) -> dict:
    """Proven only when a write carrying a stale version is refused AND the same write with the current version is accepted (so the refusal is not just an unknown parameter)."""
    path = f"/v1/clients/{cid}"
    st, cur = c.call("GET", path)
    if st != 200:
        return _gap(f"the client could not be read ({st})", http=st)
    field = next((k for k in ("version", "etag", "lastModified") if k in cur), None)
    st_a, _ = c.call("PUT", path, {"mobileNo": "1111111111"})
    if st_a != 200:
        return _gap(f"the client could not be written ({st_a})", http=st_a)
    if field is None:
        return _gap("stale edit was accepted: no version field to check (a staff edit can be overwritten by a Noema write unless the adapter re-reads and compares)", version_field=False)
    stale, _ = c.call("PUT", path, {"mobileNo": "2222222222", field: cur[field]})
    st, now = c.call("GET", path)
    fresh, _ = c.call("PUT", path, {"mobileNo": "3333333333", field: now.get(field)})
    if 400 <= stale < 500 and st == 200 and fresh == 200:
        return {"status": "proven", "version_field": True, "http": [stale, fresh]}
    return _gap(f"a stale version answered {stale} and the current one {fresh}", version_field=True, http=[stale, fresh])


def _checks(c: FineractClient, sid: int, cid: int) -> dict:
    run = uuid.uuid4().hex[:8]
    out: dict[str, dict] = {}
    st, dep = _tx(c, sid, "deposit", _deposit("10", f"probe-{run}-dep"))
    dep_id = _rid(dep)
    if st == 200 and dep_id:
        st2, rev = c.call("POST", f"/v1/savingsaccounts/{sid}/transactions/{dep_id}?command=reverse", _body("10", ""))
        out["reverse"] = {"status": "proven", "http": st2} if st2 == 200 else _gap(f"reverse answered {st2}", http=st2)
    else:
        out["reverse"] = _gap(f"the deposit to reverse answered {st}", http=st)
    st, hold = _tx(c, sid, "holdAmount", _hold("5", f"probe-{run}-hold"))
    out["hold"] = {"status": "proven", "http": st} if st == 200 and _rid(hold) else _gap(f"holdAmount answered {st}", http=st)
    orig = f"probe-{run}-orig"
    st, refund = _tx(c, sid, "deposit", _deposit("3", f"probe-{run}-refund", f"refund-of:{orig}"))
    out["refund_with_original_reference"] = {"status": "proven", "http": st, "carries": "note"} if st == 200 and _rid(refund) else _gap(f"the credit answered {st}", http=st)
    st, _ = c.call("PUT", f"/v1/clients/{cid}", {"emailAddress": f"probe-{run}@example.invalid", "mobileNo": "0000000000"})
    out["account_update"] = {"status": "proven", "http": st} if st == 200 else _gap(f"PUT /clients answered {st}", http=st)
    st, found = c.call("GET", f"/v1/savingsaccounts/{sid}/transactions/external-id/probe-{run}-hold")
    out["find_by_external_reference"] = {"status": "proven", "http": st} if st == 200 else _gap(f"lookup by external id answered {st}", http=st)
    key, body = f"probe-{run}-idem", _deposit("1", f"probe-{run}-idem1")  # a replay is the same bytes twice
    st1, first = _tx(c, sid, "deposit", body, key)
    st2, second = _tx(c, sid, "deposit", body, key)
    first_id, second_id = _rid(first), _rid(second)
    same = st1 == 200 and st2 == 200 and first_id is not None and first_id == second_id
    if same:
        out["idempotency_replay"] = {"status": "proven", "http": [st1, st2], "same_transaction": True}
    else:
        why = "a second request with the same key made another transaction" if st1 == 200 and st2 == 200 and None not in (first_id, second_id) else "a request with the key was not accepted"
        out["idempotency_replay"] = _gap(why, http=[st1, st2], same_transaction=False)
    # Conflict, a probe of its own: another payload under a key already used.
    other_key = f"probe-{run}-conflict"
    first_status, _ = _tx(c, sid, "deposit", _deposit("1", f"probe-{run}-c1"), other_key)
    second_status, _ = _tx(c, sid, "deposit", _deposit("2", f"probe-{run}-c2"), other_key)
    written = c.call("GET", f"/v1/savingsaccounts/{sid}/transactions/external-id/probe-{run}-c2")[0] == 200
    facts = {"http": [first_status, second_status], "second_payload_written": written}
    if first_status == 200 and 400 <= second_status < 500 and not written:
        out["idempotency_conflict"] = {"status": "proven", **facts}
    else:
        out["idempotency_conflict"] = _gap("a different payload under a used key was not refused" if first_status == 200 else f"the first request answered {first_status}", **facts)
    # Expiry is never observed here: it needs a key that was honoured, the configured window and a wait.
    out["idempotency_expiry"] = {"status": "unobserved", "finding": "expiry needs a key that was honoured, the configured window and a wait; this probe does not wait"}
    out["client_edit_version_check"] = _version_check(c, cid)
    return out


def _release_observations(c: FineractClient, sid: int) -> dict:
    """A878: releasing a hold is prohibited and no adapter has a way to ask for it. What Fineract itself does is recorded with the bench administrator's credential only, by releaseAmount and by an undo of a hold."""
    out: dict[str, object] = {"note": "A878: not an adapter endpoint. Observed with the bench administrator credential only."}
    # The undo goes first: after run 47580626208 released a hold, the next hold was refused and the undo went unobserved.
    for name, command in (("undo_of_a_hold", "undo"), ("releaseAmount", "releaseAmount")):
        st, hold = _tx(c, sid, "holdAmount", _hold("5", f"probe-{uuid.uuid4().hex[:8]}-bench"))
        if st != 200 or not _rid(hold):
            why = str(hold.get("developerMessage") or "")[:200]
            out[name] = {"http": None, "finding": f"no hold to try it on ({st}) {why}".rstrip()}
            continue
        out[name] = {"http": c.call("POST", f"/v1/savingsaccounts/{sid}/transactions/{_rid(hold)}?command={command}", _body("5", ""))[0]}
    return out


def run(c: FineractClient, savings_id: int, client_id: int) -> dict:
    order = ("reverse", "hold", "refund_with_original_reference", "account_update", "find_by_external_reference", "idempotency_replay", "idempotency_conflict", "idempotency_expiry", "client_edit_version_check")
    res = _checks(c, savings_id, client_id)
    return {"label": "SYNTHETIC", "target": "vellum_bank on Apache Fineract", "tenant": c.tenant, "endpoints": {k: res[k] for k in order},
            "bench_only": _release_observations(c, savings_id)}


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
