"""US-15 (BEN-12, A1961, REQ-CTX-003, REQ-BEN-004): a payment that is credited DURING a case, in the world the stand-in serves. SYNTHETIC; pure functions, no I/O.

The case starts in its own fixture, where the receiving institution has not credited the payment yet: that is the value the source really held, so the evidence the core reads first is genuinely older. `credited(...)` is the same
world after the credit: this one payment credited, settled and answered by the switch, dated at the moment it lands. Nothing announces the change, so only the age of the evidence in hand can make the core read again."""
import copy
from datetime import datetime
from typing import Any

from benchmark.fixtures.standin import _z, derive

Json = dict[str, Any]
OPEN = ("POSTED", "PENDING", "PENDING")
FAILED = ("NOT_POSTED", "DECLINED", "NOT_CREDITED")  # ledger, switch, destination: the bank may still post it while a request about it waits (US-15 on a governed write, A2253)


def can_credit(fixture: Json | None, ref: object) -> bool:
    """True only when the fixture holds exactly one transaction of this reference and it is an outgoing payment whose credit is still to come: a posted one with its credit and settlement both open, or one that failed: a source that cannot answer, or that already gives the later value, holds nothing older."""
    named = [tx for tx in (fixture or {}).get("transactions", []) if tx["ref"] == ref]
    return len(named) == 1 and named[0]["direction"] == "OUTGOING" and (tuple(named[0][source] for source in ("ledger", "destination", "settlement")) == OPEN or tuple(named[0][source] for source in ("ledger", "switch", "destination")) == FAILED)


def credited(fixture: Json, ref: str, start: str, at: str) -> Json:
    """The stand-in's load after the payment `ref` was credited at `at`, in the world that began at `start`. Every other answer is the one the case began with."""
    if not can_credit(fixture, ref):
        raise ValueError("the fixture holds no payment of this reference that is still to be credited")
    if datetime.fromisoformat(at) < datetime.fromisoformat(start):
        raise ValueError("a credit cannot land before the world begins")
    after = copy.deepcopy(fixture)
    for tx in after["transactions"]:
        if tx["ref"] == ref:
            tx.update(ledger="POSTED", switch="APPROVED", destination="CREDITED", settlement="SETTLED")
    payload, tail, moment = derive(after, start), ref.split(":")[-1], _z(datetime.fromisoformat(at))
    payload["switch_records"][tail]["received_at"] = moment
    payload["destination_statuses"][tail].update(effective_at=moment, observed_at=moment)
    return payload
