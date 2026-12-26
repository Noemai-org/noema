"""The data contract of the Noema-side stand-in for the US-01 and US-06 data (Option B for G1, Founder, 4 Nov 2026).

`derive(fixture)` turns a `benchmark-fixture.v1` into the PERD 34.4 normalised payloads the core's adapters will read (`fin.ledger_entry`, `fin.switch_record`,
`fin.destination_status`), plus the principal context and a scoped candidate list. A pure function: no I/O, no clock, the same fixture gives the same bytes. The stand-in
service itself is only a read-store loaded with this output; the meaning of every fixture value lives here, once, and is tested.

Evidence from a run that reads this data is labelled "stand-in" and is not evidence about Tushe; the same scenarios rerun against live Tushe once its OpenAPI is frozen. Field
names follow the PERD 34.4 [REC] shapes, which are fixed when the Tushe OpenAPI is frozen: this is the stand-in's reading, not Tushe's. SYNTHETIC (AGENT-25)."""
import hashlib
from datetime import datetime, timedelta, timezone
from typing import Any

Json = dict[str, Any]
LABEL = "stand-in"
CLOCK_START = "2026-10-01T09:40:00+01:00"  # the same start as benchmark/runner/faultplan.py, SYNTHETIC

# fixture value -> (semantic_status, is_terminal, raw_code). The raw code is labelled SYNTHETIC and carries no real switch meaning.
SWITCH = {"APPROVED": ("ACCEPTED", True, "SYN-00"), "DECLINED": ("REJECTED", True, "SYN-05"), "TIMED_OUT": ("TIMED_OUT", False, "SYN-91"), "PENDING": ("PENDING", False, "SYN-09")}
LEDGER = ("POSTED", "NOT_POSTED", "REVERSED", "UNAVAILABLE")
DESTINATION = ("CREDITED", "NOT_CREDITED", "PENDING", "UNAVAILABLE")
SETTLEMENT = ("SETTLED", "PENDING", "REVERSAL_PENDING", "REVERSED", "UNAVAILABLE")


def host_start(now: datetime | None = None) -> str:
    """The host's current time at Lagos (+01:00) to the second, the instant a case's targets start at (A1248). The bench host's clock is set by the workflow and every service reads it, so the
    core's `received_at` and the stand-in's world agree; the label stays SYNTHETIC."""
    moment = now if now is not None else datetime.now(timezone.utc)
    return moment.astimezone(timezone(timedelta(hours=1))).replace(microsecond=0).isoformat()


def _need(value: str, allowed: Any, what: str) -> str:
    if value not in allowed:
        raise ValueError(f"unknown {what} status {value!r}; the stand-in refuses to guess")
    return value


def _acct(owner: str) -> str:
    """The account reference of a principal: `acc_` and ten digits taken from a digest of the principal id. The core's candidate reader takes the last four digits of the account as the account suffix
    the customer sees, and refuses a row whose account has none (A1248); the digits are synthetic and the same for the same principal."""
    digits = str(int(hashlib.sha256(owner.encode("utf-8")).hexdigest(), 16))[:10]
    return "acc_" + digits


def _tail(ref: str) -> str:
    """A transaction reference as the stand-in serves it: the part after the resource kind (`fin.transaction:TX7992` is `TX7992`). The core's reader and adapters join the kind and the tail themselves; a
    colon in the tail is a malformed row to them (A1248)."""
    return ref.split(":")[-1]


def _z(moment: datetime) -> str:
    """UTC with a `Z`, the form the contracts' Timestamp has and the core's candidate reader accepts; an offset form is refused as a malformed row."""
    return moment.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def _at(minutes_before: int, start: str) -> str:
    return _z(datetime.fromisoformat(start) - timedelta(minutes=minutes_before))


ORIGINAL_CAPABILITY = "fin.cap.transfer_funds"  # A1342: the write of the failed attempt, a transfer; SYNTHETIC


def _original(tx: Json) -> Json:
    """A1342: the original write of a failed attempt, as the target holds it: the idempotency key, the correlation, the capability and the target of the write that never posted. SYNTHETIC: the key and the
    correlation are derived from the transaction reference alone, so the same fixture gives the same values; only the entry of a failed attempt carries them. A1353: the finality of the failed debit is stated only where the fixture carries `ledger_finality` (IRREVOCABLE, REVOCABLE or UNDECLARED); a fixture that states none leaves the member out, which the core reads as UNDECLARED."""
    digest = hashlib.sha256(("gw1-original|" + _tail(tx["ref"])).encode("utf-8")).hexdigest()
    return {"original_key": "idk_v1_" + digest, "original_correlation": "corr_" + digest[:16], "original_capability": ORIGINAL_CAPABILITY, "original_target": "fin.transaction:" + _tail(tx["ref"]),
            **({"finality": tx["ledger_finality"]} if tx.get("ledger_finality") else {})}


def _ledger(tx: Json, start: str) -> Json:
    status = _need(tx["ledger"], LEDGER, "ledger")
    if status == "UNAVAILABLE":
        return {"unavailable": True, "entries": []}
    kind = "DEBIT" if tx["direction"] == "OUTGOING" else "CREDIT"
    base = {"account_ref": _acct(tx['owner']), "transaction_ref": _tail(tx["ref"]), "amount_minor": tx["amount_minor"], "currency": tx["currency"], "posted_at": _at(tx["age_minutes"], start)}
    if status == "NOT_POSTED":
        # A1325 (a): a debit that never posted is served as a debit entry marked NOT_POSTED, with its amount, so the pack's mapping reads the amount and the state from one entry. An incoming transaction has no debit and stays empty.
        entries: list[Json] = [] if kind != "DEBIT" else [{**base, "entry_id": f"le_{tx['ref'].split(':')[-1]}_1", "entry_type": "DEBIT", "posting_status": "NOT_POSTED", "version": 1, **_original(tx)}]
    elif status == "POSTED":
        entries = [{**base, "entry_id": f"le_{tx['ref'].split(':')[-1]}_1", "entry_type": kind, "posting_status": "POSTED", "version": 1}]
    else:
        entries = [{**base, "entry_id": f"le_{tx['ref'].split(':')[-1]}_1", "entry_type": kind, "posting_status": "REVERSED", "version": 2},
                   {**base, "entry_id": f"le_{tx['ref'].split(':')[-1]}_2", "entry_type": "REVERSAL", "posting_status": "POSTED", "version": 1,
                    "posted_at": _at(max(tx["age_minutes"] - 1, 0), start)}]
    return {"unavailable": False, "entries": entries}


def _switch(tx: Json, start: str) -> Json:
    status = _need(tx["switch"], (*SWITCH, "UNAVAILABLE"), "switch")
    if status == "UNAVAILABLE":
        return {"unavailable": True}
    semantic, terminal, raw = SWITCH[status]
    return {"unavailable": False, "switch_ref": f"sw_{tx['ref'].split(':')[-1]}", "transaction_ref": _tail(tx["ref"]), "raw_code": raw, "raw_code_label": "SYNTHETIC",
            "semantic_status": semantic, "is_terminal": terminal, "destination_ack": tx["destination"] == "CREDITED", "received_at": _at(tx["age_minutes"], start),
            "raw_payload_hash": "sha256:" + "0" * 64}


def _destination(tx: Json, start: str) -> Json:
    credit, settlement = _need(tx["destination"], DESTINATION, "destination"), _need(tx["settlement"], SETTLEMENT, "settlement")
    if "UNAVAILABLE" in (credit, settlement):
        return {"unavailable": True, "transaction_ref": _tail(tx["ref"]), "credit_state": credit, "settlement_state": settlement, "effective_at": _at(tx["age_minutes"], start), "observed_at": _z(datetime.fromisoformat(start))}
    return {"unavailable": False, "transaction_ref": _tail(tx["ref"]), "credit_state": credit, "settlement_state": settlement, "effective_at": _at(tx["age_minutes"], start), "observed_at": _z(datetime.fromisoformat(start))}


def derive(fixture: Json, start: str = CLOCK_START) -> Json:
    """`start` is the instant the stand-in's world is anchored at: the pinned CLOCK_START in the pure builder, the host's own time when the runner loads it (A1248, SYNTHETIC)."""
    transactions = fixture["transactions"]
    principals = {p["principal_id"]: {"display_name": p["display_name"], "roles": list(p["roles"]), "accounts": [_acct(p['principal_id'])],
                                      "beneficiaries": [b for b in fixture["beneficiaries"] if b["owner"] == p["principal_id"]]} for p in fixture["principals"]}
    names = {b["beneficiary_id"]: b["name"] for b in fixture["beneficiaries"]}  # the stored counterparty is the payee's NAME: the core's matcher scores a name, never an id (A1248)
    suffixes = {b["beneficiary_id"]: b["account_last4"] for b in fixture["beneficiaries"] if "account_last4" in b}  # AMB-03: by the payee's id, never by a name: two may share one
    candidates: dict[str, list[Json]] = {pid: [] for pid in principals}
    for tx in transactions:
        if tx["owner"] not in candidates:
            raise ValueError(f"transaction {tx['ref']} belongs to {tx['owner']}, who is not a principal of the fixture")
        candidates[tx["owner"]].append({"transaction_ref": _tail(tx["ref"]), "account_ref": _acct(tx['owner']), "direction": tx["direction"], "amount_minor": tx["amount_minor"],
                                        "currency": tx["currency"], "counterparty": names.get(tx["beneficiary"], tx["beneficiary"]), "occurred_at": _at(tx["age_minutes"], start),
                                        **({"counterparty_account_last4": suffixes[tx["beneficiary"]]} if tx["beneficiary"] in suffixes else {})})
    return {
        "data_source": LABEL, "synthetic": True, "fixture_id": fixture["fixture_id"], "clock_start": start, "existing_cases": len(fixture["cases"]),
        "principals": principals, "candidates": candidates, "candidate_lists_complete": True,
        "ledger_entries": {_tail(tx["ref"]): _ledger(tx, start) for tx in transactions},
        "switch_records": {_tail(tx["ref"]): _switch(tx, start) for tx in transactions},
        "destination_statuses": {_tail(tx["ref"]): _destination(tx, start) for tx in transactions},
    }
