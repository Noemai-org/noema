"""Probes of Fineract's idempotency key, of a second undo and of the adapter's roles (ENV-22; A874, A878; INV-07). FINERACT-2096 is the open Apache bug "idempotency key race condition and failed exception
handling" (issues.apache.org/jira/browse/FINERACT-2096): many requests that share one key are sent at once and the account is counted. A race that did not happen is `not_reproduced`, never `proven` safe.
SYNTHETIC. Usage: python3 -I probe_keys.py --base URL --savings-id N --other-savings-id N --client-id N --secrets-dir DIR --out keys.json [--insecure-local-tls] (admin password from FINERACT_PROBE_PASSWORD)."""
import argparse
import json
import os
import sys
import threading
import uuid
from collections import Counter
from datetime import datetime, timezone
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from fineract_client import FineractClient  # noqa: E402
from seed import PAYMENT_TYPE_ID  # noqa: E402


def _body(ext: str, amount: str = "1") -> dict:
    return {"transactionDate": "01 December 2026", "transactionAmount": amount, "dateFormat": "dd MMMM yyyy", "locale": "en", "externalId": ext}


def _send(c: FineractClient, sid: int, command: str, ext: str, key: str | None = None) -> tuple[int, dict]:
    # A deposit or withdrawal needs a payment type; a hold takes a reason instead.
    # Fineract refuses a hold dated before the account's last transaction, and a release is dated today.
    today = datetime.now(timezone.utc).strftime("%d %B %Y")
    extra = {"reasonForBlock": "SYNTHETIC probe hold", "transactionDate": today} if command == "holdAmount" else {"paymentTypeId": PAYMENT_TYPE_ID}
    return c.call("POST", f"/v1/savingsaccounts/{sid}/transactions?command={command}", {**_body(ext), **extra}, key)


def _exists(c: FineractClient, sid: int, ext: str) -> bool:
    return c.call("GET", f"/v1/savingsaccounts/{sid}/transactions/external-id/{ext}")[0] == 200


def _run() -> str:
    return uuid.uuid4().hex[:8]


def concurrent_same_key(c: FineractClient, sid: int, rounds: int, width: int) -> dict:
    seen: list[dict] = []
    for _ in range(rounds):
        run, key = _run(), "probe-" + uuid.uuid4().hex
        gate = threading.Barrier(width)
        answers: list[str] = ["no answer"] * width

        def one(i: int, run: str = run, key: str = key, gate: threading.Barrier = gate, answers: list[str] = answers) -> None:
            gate.wait()
            try:
                answers[i] = str(_send(c, sid, "deposit", f"probe-{run}-race{i}", key)[0])
            except OSError as e:
                answers[i] = type(e).__name__

        threads = [threading.Thread(target=one, args=(i,)) for i in range(width)]
        for t in threads:
            t.start()
        for t in threads:
            t.join()
        made = sum(_exists(c, sid, f"probe-{run}-race{i}") for i in range(width))
        seen.append({"transactions": made, "http": dict(Counter(answers))})
    bad = [r for r in seen if r["transactions"] != 1 or any(not (s.isdigit() and int(s) < 500) for s in r["http"])]
    if bad:
        return {"status": "gap", "finding": f"{len(bad)} of {rounds} rounds made other than one transaction or answered a server error", "width": width, "rounds": seen}
    return {"status": "not_reproduced", "finding": "one transaction in every round; the race was not seen, which does not show it cannot happen", "width": width, "rounds": seen}


def key_across_accounts(c: FineractClient, sid: int, other_sid: int) -> dict:
    run, key = _run(), "probe-" + uuid.uuid4().hex
    first, _ = _send(c, sid, "deposit", f"probe-{run}-a", key)
    second, _ = _send(c, other_sid, "deposit", f"probe-{run}-b", key)
    written = _exists(c, other_sid, f"probe-{run}-b")
    if first != 200:
        return {"status": "gap", "finding": f"the first request answered {first}", "http": [first, second], "second_account_written": written}
    if written:
        return {"status": "proven", "finding": "the key is scoped to the account", "http": [first, second], "second_account_written": True}
    return {"status": "gap", "finding": "the same key on another account wrote nothing there: the key is not scoped to the account", "http": [first, second], "second_account_written": False}


def noema_length_key(c: FineractClient, sid: int) -> dict:
    run, key = _run(), "idk_v1_" + uuid.uuid4().hex + uuid.uuid4().hex  # 71 characters, the shape of common.v1 IdempotencyKeyId
    status, _ = _send(c, sid, "deposit", f"probe-{run}-long", key)
    made = _exists(c, sid, f"probe-{run}-long")
    if status == 200 and made:
        return {"status": "proven", "http": status, "length": len(key)}
    return {"status": "gap", "finding": f"a key of {len(key)} characters answered {status}", "http": status, "length": len(key), "written": made}


def second_undo(c: FineractClient, sid: int) -> dict:
    status, made = _send(c, sid, "deposit", f"probe-{_run()}-undo")
    tx = made.get("resourceId")
    if status != 200 or not tx:
        return {"status": "gap", "finding": f"the deposit to undo answered {status}"}
    path = f"/v1/savingsaccounts/{sid}/transactions/{tx}?command=undo"
    first, _ = c.call("POST", path, _body("", "1"))
    second, _ = c.call("POST", path, _body("", "1"))
    if first == 200 and 400 <= second < 500:
        return {"status": "proven", "http": [first, second]}
    return {"status": "gap", "finding": "a second undo of one transaction was not refused" if first == 200 else f"undo answered {first}", "http": [first, second]}


def role_scope(writer: FineractClient, reader: FineractClient, sid: int, cid: int) -> dict:
    """The write user may do its four writes; it may not withdraw, and the read user may not deposit. A release is never tried with these credentials (A878)."""
    run = _run()
    may: dict[str, int] = {}
    codes: dict[str, list] = {}  # Fineract's error codes only, never its free text
    may["deposit"], made = _send(writer, sid, "deposit", f"probe-{run}-role-dep")
    may["hold"], held = _send(writer, sid, "holdAmount", f"probe-{run}-role-hold")
    if may["hold"] != 200:
        codes["hold"] = [e.get("userMessageGlobalisationCode") for e in held.get("errors") or []] or [held.get("userMessageGlobalisationCode")]
    tx = made.get("resourceId")
    may["undo"] = writer.call("POST", f"/v1/savingsaccounts/{sid}/transactions/{tx}?command=undo", _body("", "1"))[0] if tx else 0
    may["client_update"] = writer.call("PUT", f"/v1/clients/{cid}", {"mobileNo": "0800000099"})[0]
    may_not = {"writer_withdrawal": _send(writer, sid, "withdrawal", f"probe-{run}-role-wd")[0], "reader_deposit": _send(reader, sid, "deposit", f"probe-{run}-role-rd")[0]}
    ok = all(s == 200 for s in may.values()) and all(s in (401, 403) for s in may_not.values())
    return {"status": "proven" if ok else "gap", "allowed_http": may, "forbidden_http": may_not, "refusal_codes": codes}


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", required=True)
    ap.add_argument("--tenant", default="vellum_bank")
    ap.add_argument("--user", default="mifos")
    ap.add_argument("--savings-id", type=int, required=True)
    ap.add_argument("--other-savings-id", type=int, required=True)
    ap.add_argument("--client-id", type=int, required=True)
    ap.add_argument("--secrets-dir", required=True)
    ap.add_argument("--rounds", type=int, default=10)
    ap.add_argument("--width", type=int, default=8)
    ap.add_argument("--insecure-local-tls", action="store_true")
    ap.add_argument("--out", required=True)
    a = ap.parse_args()
    tls = not a.insecure_local_tls
    admin = FineractClient(a.base, a.tenant, a.user, os.environ["FINERACT_PROBE_PASSWORD"], verify_tls=tls)
    writer, reader = (FineractClient(a.base, a.tenant, u, (Path(a.secrets_dir) / f"{u}.password").read_text(encoding="utf-8"), verify_tls=tls) for u in ("adapter-write", "adapter-read"))
    rec = {"label": "SYNTHETIC", "target": "vellum_bank on Apache Fineract", "probes": {
        "idempotency_concurrent_same_key": concurrent_same_key(admin, a.savings_id, a.rounds, a.width),
        "idempotency_key_across_accounts": key_across_accounts(admin, a.savings_id, a.other_savings_id),
        "idempotency_key_of_noema_length": noema_length_key(admin, a.savings_id),
        "second_undo": second_undo(admin, a.savings_id),
        "adapter_role_scope": role_scope(writer, reader, a.savings_id, a.client_id),
    }}
    Path(a.out).write_text(json.dumps(rec, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
