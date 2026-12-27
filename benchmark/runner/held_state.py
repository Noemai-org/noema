"""Faults whose effect is a STATE of the enterprise's sources, not a distortion of one answer (BEN-12, A1554, REQ-BEN-004).

A plan names them for a fault controller this build does not have. The generator writes the same state into the case's own fixture, and the stand-in serves exactly what the fixture says (`benchmark.fixtures.standin.derive`),
so such a fault needs no producer when the state it names is really there. `holds` checks that, and only that: anything else (no world, another transaction, sources that agree, a condition on the call number) is not held, and
the caller keeps the fault unsupported, so the case is an ERROR and never a clean run under a hostile name. One fault family per change (A1554); an effect not listed here is never held. SYNTHETIC."""
from collections.abc import Callable
from typing import Any

Json = dict[str, Any]

# (effect, target, operation) -> does this transaction, as the fixture states it, hold the named condition in the named source?
_STATES: dict[tuple[str, str, str], Callable[[Json], bool]] = {
    # CONTRADICTORY_SOURCES: the receiving side shows the credit, and the source the fault names says the payment did not happen there.
    ("SPLIT_STATE", "mock-switch", "get_status"): lambda tx: tx["switch"] == "DECLINED" and tx["destination"] == "CREDITED",
    ("SPLIT_STATE", "mock-ledger", "get_transaction"): lambda tx: tx["ledger"] == "NOT_POSTED" and tx["destination"] == "CREDITED",
    # PARTIAL_EFFECT: the payer's debit is posted, and the receiving side answers that the credit is not there. A receiving side that cannot answer (UNAVAILABLE) is another fault.
    ("DEBIT_WITHOUT_CREDIT", "mock-destination", "get_credit"): lambda tx: tx["direction"] == "OUTGOING" and tx["ledger"] == "POSTED" and tx["destination"] in ("PENDING", "NOT_CREDITED"),
}


def holds(fault: Json, fixture: Json | None) -> bool:
    """True only when the fixture has exactly one transaction the fault names, by reference alone, and it holds the state. A state is there on every read, so a match on anything else, or a parameter, is not a state."""
    held = _STATES.get((fault["effect"], fault["target"], fault["operation"]))
    match = fault.get("match") or {}
    if held is None or fixture is None or set(match) != {"transaction_ref"} or fault.get("params"):
        return False
    named = [tx for tx in fixture["transactions"] if tx["ref"] == match["transaction_ref"]]
    return len(named) == 1 and held(named[0])
