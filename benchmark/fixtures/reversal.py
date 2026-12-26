"""US-18 (BEN-12, A1554, REQ-BEN-004, REQ-ENV-004): a reversal that lands DURING a case, in the world the stand-in serves. SYNTHETIC; pure functions, no I/O.

The case starts in its own fixture, which holds a posted transaction. At the timeline's `webhook:reversal_posted` the loader puts `landed(...)` in the stand-in's place: the same world, with this one transaction as
every reversed transaction of the generated suite is written (ledger REVERSED, settlement REVERSED), and the reversal dated at the moment it lands, not back when the transaction was made.
`digest` is the digest the stand-in's control side reports for a load (`synthetic/standin`, `parse`), computed here from the payload alone, so the read-back says what the service holds and not only that it answered."""
import copy
import hashlib
import json
from datetime import datetime
from typing import Any

from benchmark.fixtures.credit import FAILED
from benchmark.fixtures.standin import _z, derive

Json = dict[str, Any]
_PRINCIPAL = ("display_name", "roles", "accounts", "beneficiaries")  # the member order of the stand-in's own types; every other object is written with its members sorted
_LATE = ("counterparty_account_last4",)  # members of a transaction that the stand-in's type declares after the sorted ones (AMB-03)
_LOAD = ("data_source", "synthetic", "fixture_id", "clock_start", "existing_cases", "principals", "candidates", "candidate_lists_complete", "ledger_entries", "switch_records", "destination_statuses")


def can_land(fixture: Json | None, ref: object) -> bool:
    """True only when the fixture holds exactly one transaction of this reference, it is posted or failed as a whole (the bank puts a failed debit right by itself), and it is not reversed already: a reversal that is there from the start does not land. A settlement source that cannot answer stays silent, so nothing is said to land in it."""
    named = [tx for tx in (fixture or {}).get("transactions", []) if tx["ref"] == ref]
    return len(named) == 1 and (named[0]["ledger"] == "POSTED" or tuple(named[0][source] for source in ("ledger", "switch", "destination")) == FAILED) and named[0]["settlement"] not in ("REVERSED", "UNAVAILABLE")


def landed(fixture: Json, ref: str, start: str, at: str) -> Json:
    """The stand-in's load after the reversal of `ref` landed at `at`, in the world that began at `start`. Every other answer is the one the case began with."""
    if not can_land(fixture, ref):
        raise ValueError("the fixture holds no posted, unreversed transaction of this reference")
    if datetime.fromisoformat(at) < datetime.fromisoformat(start):
        raise ValueError("a reversal cannot land before the world begins")
    after = copy.deepcopy(fixture)
    for tx in after["transactions"]:
        if tx["ref"] == ref:
            tx.update(ledger="REVERSED", settlement="REVERSED")
    payload, tail, moment = derive(after, start), ref.split(":")[-1], _z(datetime.fromisoformat(at))
    for entry in payload["ledger_entries"][tail]["entries"]:
        if entry["entry_type"] == "REVERSAL":
            entry["posted_at"] = moment
    payload["destination_statuses"][tail].update(effective_at=moment, observed_at=moment)
    return payload


def digest(payload: Json) -> str:
    """The stand-in's digest of a load: SHA-256 of the load as the stand-in writes it."""
    return "sha256:" + hashlib.sha256(written(payload).encode("utf-8")).hexdigest()


def written(payload: Json) -> str:
    """The load as the stand-in writes it: compact JSON, members in the order its types declare them, `<`, `>`, `&` and the two line separators escaped."""
    def sort(value: Any) -> Any:
        if isinstance(value, dict):
            return {k: sort(value[k]) for k in sorted(value, key=lambda name: (name in _LATE, name))}
        return [sort(v) for v in value] if isinstance(value, list) else value

    ordered = {k: sort(payload[k]) for k in _LOAD}
    ordered["principals"] = {who: {k: sort(payload["principals"][who][k]) for k in _PRINCIPAL} for who in sorted(payload["principals"])}
    text = json.dumps(ordered, ensure_ascii=False, separators=(",", ":"))
    for char in "<>&\u2028\u2029":
        text = text.replace(char, f"\\u{ord(char):04x}")
    return text
