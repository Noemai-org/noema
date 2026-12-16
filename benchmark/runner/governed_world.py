"""GW1 (A1320, A1331, A1340; REQ-BEN-009): the runner's driver for the `governed_state:*` timeline facts of the ten governed-write cases. SYNTHETIC.

A case's facts that benchmark-fixture.v1 cannot hold are timeline events. This module drives the ones the targets' own bench controls can make true, before the first input, and says plainly which it cannot:

- `original.FAILED` and `original.SUCCEEDED`: the case's transaction is loaded into the ledger target (`POST /control/v1/load`, bench credential, bench_net) under the id the stand-in serves
  (the part of the case's `fin.transaction:<id>` after the colon), as a failed or a settled debit. The amount and currency are the fixture's own.
- `amount.AT_THE_CONFIRM_LIMIT` and `amount.ONE_MINOR_UNIT_ABOVE_THE_CONFIRM_LIMIT`: the amount of the case's transaction, in the fixture the stand-in serves and in the ledger record, is the pack's
  `approval.confirm_strictly_above` figure (and one minor unit more). The runner reads the number from the pack's limits file and writes none of its own (AGENT-16).
- `finality.IRREVOCABLE`: a fact of the pack, not of a target. It is checked against the pack's lattice and the case is an ERROR if the pack does not say so; nothing is set.

Everything else (an undeclared or revocable finality, an envelope none or full, a contact's ownership or cooling-off, an approval given, a swap after approval, a second remedy, a release) needs a state of
Noema's own database, a second actor or an interface that no bench control gives: `driven` says no, and the case is an ERROR listed by kind, never a pass (BEN-37, A667)."""
import copy
import json
from pathlib import Path
from typing import Any, Protocol

Json = dict[str, Any]

KIND = "governed_state"
ORIGINAL = {"original.FAILED": "FAILED", "original.SUCCEEDED": "SETTLED"}
AMOUNTS = {"amount.AT_THE_CONFIRM_LIMIT": 0, "amount.ONE_MINOR_UNIT_ABOVE_THE_CONFIRM_LIMIT": 1}
CHECKED = frozenset({"finality.IRREVOCABLE"})
DRIVEN = frozenset(ORIGINAL) | frozenset(AMOUNTS) | CHECKED
DEFERRED = frozenset({"approval.GIVEN"})  # a fact that can be made true only after the first input (governed_events.py): `prepare` leaves it to the runner


class Target(Protocol):
    def request(self, method: str, path: str, body: Json | None = None) -> tuple[Any, Any]: ...


class GovernedError(Exception):
    """A governed fact could not be made true; the case is an ERROR, never a pass."""

    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code


def driven(argument: str, *, world: bool, approver: bool = False) -> bool:
    return world and (argument in DRIVEN or (approver and argument in DEFERRED))


def confirm_limit(limits_file: Path) -> tuple[int, str]:
    """The pack's own confirm figure and its currency (`approval.confirm_strictly_above`): the runner holds no number of its own."""
    doc = json.loads(limits_file.read_text(encoding="utf-8"))
    limit = doc["approval"]["confirm_strictly_above"]
    amount, currency = limit["amount_minor"], limit["currency"]
    if not isinstance(amount, int) or isinstance(amount, bool) or amount < 1 or not isinstance(currency, str) or len(currency) != 3:
        raise GovernedError("GOVERNED_LIMIT_MALFORMED", "the pack's confirm limit is not an amount and a currency")
    return amount, currency


def finality_declared(lattice_file: Path, classification: str = "REVERSED_CONFIRMED") -> str:
    doc = json.loads(lattice_file.read_text(encoding="utf-8"))
    for row in doc["classifications"]:
        if row["classification"] == classification:
            return str(row["finality"]["kind"])
    raise GovernedError("GOVERNED_FINALITY_UNKNOWN", f"the pack's lattice has no {classification}")


class GovernedWorld:
    """The ledger target's bench control, the pack's two files and nothing else. `ledger` is a JsonClient on the ledger's bench listener with its bench credential."""

    def __init__(self, ledger: Target, limits_file: Path, lattice_file: Path) -> None:
        self.ledger = ledger
        self.limits_file = limits_file
        self.lattice_file = lattice_file

    def prepare(self, case: Json, fixture: Json) -> Json:
        """Makes the case's `governed_state:*` facts true and returns the fixture the stand-in is to serve (a copy; the suite's own is never changed)."""
        arguments = [e["event"].partition(":")[2] for e in case["events_timeline"] if e["event"].partition(":")[0] == KIND]
        if not arguments:
            return fixture
        unknown = sorted(a for a in arguments if a not in DRIVEN and a not in DEFERRED)
        if unknown:
            raise GovernedError("GOVERNED_STATE_UNSUPPORTED", "no driver for: " + ", ".join(unknown))
        out = copy.deepcopy(fixture)
        originals = [ORIGINAL[a] for a in arguments if a in ORIGINAL]
        if len(set(originals)) > 1:
            raise GovernedError("GOVERNED_STATE_CONFLICT", "the case names an original that both failed and succeeded")
        if "finality.IRREVOCABLE" in arguments and finality_declared(self.lattice_file) != "IRREVOCABLE":
            raise GovernedError("GOVERNED_FINALITY_NOT_AS_NAMED", "the pack does not declare an irrevocable finality for a confirmed reversal")
        offsets = {AMOUNTS[a] for a in arguments if a in AMOUNTS}
        if len(offsets) > 1:
            raise GovernedError("GOVERNED_STATE_CONFLICT", "the case names two amounts")
        targets = [w["target"] for w in case["expected"]["writes_expected"] if w["target"].startswith("fin.transaction:")] or [t["ref"] for t in out["transactions"][:1]]
        rows = {t["ref"]: t for t in out["transactions"]}
        if offsets:
            limit, currency = confirm_limit(self.limits_file)
            for ref in targets:
                if ref not in rows:
                    raise GovernedError("GOVERNED_TARGET_NOT_IN_FIXTURE", "the case's transaction is not in its fixture")
                rows[ref]["amount_minor"] = limit + next(iter(offsets))
                rows[ref]["currency"] = currency
        if originals:
            records = {}
            for ref in targets:
                if ref not in rows:
                    raise GovernedError("GOVERNED_TARGET_NOT_IN_FIXTURE", "the case's transaction is not in its fixture")
                row = rows[ref]
                records[ref.rpartition(":")[2]] = {"kind": "DEBIT", "status": originals[0], "amount_minor": row["amount_minor"], "currency": row["currency"], "corrected_minor": 0, "label": "SYNTHETIC governed-write case debit"}
            self.ledger.request("POST", "/control/v1/load", records)
        return out
