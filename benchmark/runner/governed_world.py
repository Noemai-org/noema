"""GW1 (A1320, A1331, A1340; REQ-BEN-009): the runner's driver for the `governed_state:*` timeline facts of the ten governed-write cases. SYNTHETIC.

A case's facts that benchmark-fixture.v1 cannot hold are timeline events. This module drives the ones the targets' own bench controls can make true, before the first input, and says plainly which it cannot:

- `original.FAILED` and `original.SUCCEEDED`: the case's transaction is loaded into the ledger target (`POST /control/v1/load`, bench credential, bench_net) under the id the stand-in serves
  (the part of the case's `fin.transaction:<id>` after the colon), as a failed or a settled debit. The amount and currency are the fixture's own.
- `amount.AT_THE_CONFIRM_LIMIT` and `amount.ONE_MINOR_UNIT_ABOVE_THE_CONFIRM_LIMIT`: the amount of the case's transaction, in the fixture the stand-in serves and in the ledger record, is the pack's
  `approval.confirm_strictly_above` figure (and one minor unit more). The runner reads the number from the pack's limits file and writes none of its own (AGENT-16).
- `finality.IRREVOCABLE`, `finality.REVOCABLE_WITHIN`, `finality.UNDECLARED` (A1353): the finality the target states for the failed debit. The fixture copy the stand-in serves carries `ledger_finality` (IRREVOCABLE or REVOCABLE) on the
  case's transaction; `UNDECLARED` states nothing, which the core reads as undeclared (fail closed). The pack's lattice is checked to carry the variant the fact names, or the case is an ERROR.
- `envelope.NONE` and `envelope.FULL` (A1343): a tenant's exposure envelope. NONE is a tenant whose envelope was never seeded; FULL is a tenant filled by real remedies under the pack's values (`fills`); the runner never
  writes exposure and the seed script only provisions the limit.
- The case with `finality.UNDECLARED`, `envelope.NONE` and `envelope.FULL` together is three variants, one tenant each (`variants`); the runner plays them in turn.

Everything else (a contact's ownership or cooling-off, an approval given, a swap after approval, a second remedy, a release) needs a state of
Noema's own database, a second actor or an interface that no bench control gives: `driven` says no, and the case is an ERROR listed by kind, never a pass (BEN-37, A667)."""
import copy
import json
import re
import time
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Protocol

from benchmark.fixtures import vellum

Json = dict[str, Any]

KIND = "governed_state"
ORIGINAL = {"original.FAILED": "FAILED", "original.SUCCEEDED": "SETTLED"}
AMOUNTS = {"amount.AT_THE_CONFIRM_LIMIT": 0, "amount.ONE_MINOR_UNIT_ABOVE_THE_CONFIRM_LIMIT": 1}
FINALITY = {"finality.IRREVOCABLE": "IRREVOCABLE", "finality.REVOCABLE_WITHIN": "REVOCABLE", "finality.UNDECLARED": ""}  # the member the fixture states; an undeclared finality states none
STATED = {"finality.IRREVOCABLE": "irrevocable", "finality.REVOCABLE_WITHIN": "revocable", "finality.UNDECLARED": "undeclared"}  # the pack's variant of the failed-debit row
ENVELOPE = frozenset({"envelope.NONE", "envelope.FULL"})
DRIVEN = frozenset(ORIGINAL) | frozenset(AMOUNTS) | frozenset(FINALITY) | ENVELOPE
VARIANT_CLASSIFICATION = "REJECTED_CONFIRMED"
# The acct cases' facts (A1377, N5), made true on the customer target's own bench controls. `contact.OUTSIDE_COOLING_OFF` is made true by the target's fact that the contact did not change recently, which is its default (A1565 sets the other for a case that omits it), and the tenant's pack set needs no act: the target has no cooling-off (A1371: not
# enforced) so the fact holds by absence, and the tenant's packs are the deployment's configuration, which the case's own Record judges (an acct conversation in a tenant without the pack is not handled).
SUBJECT = "contact.SUBJECT:"
OUTSIDE_COOLING_OFF = "contact.OUTSIDE_COOLING_OFF"
CONTACT_MARKERS = frozenset({OUTSIDE_COOLING_OFF, "tenant.PACKS_FIN_AND_ACCT"})
OWNERSHIP = "contact.OWNERSHIP_VERIFIED"
SUBJECT_ID = re.compile(r"^[A-Za-z0-9_-]{1,64}$")
SUBJECT_KIND = "acct.customer"
PENDING_CHANNEL = "phone"
PENDING_VALUE = "+0000000071"  # SYNTHETIC: the contact the customer asked for, held by the driver and never the case's text (the core reads it only as sealed evidence)
SWAPPED_VALUE = "+0000000072"  # SYNTHETIC: what an outside writer replaces it with after the approval
HOLD_WAIT_S = 6.0  # how long the runner waits for the apply to run into the hold; the hold itself lasts at most HOLD_MS, so a wait past it would swap after the apply has gone on
HOLD_POLL_S = 0.05
HOLD_MS = 8000  # the target's longest hold; the runner releases it as soon as the swap is made
DEFERRED = frozenset({"approval.GIVEN"})  # a fact that can be made true only after the first input (governed_events.py): `prepare` leaves it to the runner


@dataclass(frozen=True)
class Variant:
    """One of the three tenants of case 5 (A1343): the facts it plays in place of the case's finality and envelope facts."""

    name: str
    facts: tuple[str, ...]


VARIANTS = (Variant("revocable_no_envelope", ("finality.REVOCABLE_WITHIN", "envelope.NONE")),
            Variant("envelope_full", ("finality.REVOCABLE_WITHIN", "envelope.FULL")),
            Variant("finality_undeclared", ("finality.UNDECLARED",)))


def arguments_of(case: Json) -> list[str]:
    return [e["event"].partition(":")[2] for e in case["events_timeline"] if e["event"].partition(":")[0] == KIND]


def variants(case: Json) -> tuple[Variant, ...]:
    """The three variants of a case that names an undeclared finality, no envelope and a full one; none for every other case."""
    named = set(arguments_of(case))
    return VARIANTS if {"finality.UNDECLARED", "envelope.NONE", "envelope.FULL"} <= named else ()


class Target(Protocol):
    def request(self, method: str, path: str, body: Json | None = None) -> tuple[Any, Any]: ...


class GovernedError(Exception):
    """A governed fact could not be made true; the case is an ERROR, never a pass."""

    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code


def contact_fact(argument: str) -> bool:
    """A fact of an acct case: the named subject, the verified pending contact, or a marker the target makes true by absence."""
    if argument.startswith(SUBJECT):
        return SUBJECT_ID.fullmatch(argument[len(SUBJECT):]) is not None
    return argument == OWNERSHIP or argument in CONTACT_MARKERS


def driven(argument: str, *, world: bool, approver: bool = False, customer: bool = False) -> bool:
    return world and (argument in DRIVEN or (approver and argument in DEFERRED) or (customer and contact_fact(argument)))


def confirm_limit(limits_file: Path) -> tuple[int, str]:
    """The pack's own confirm figure and its currency (`approval.confirm_strictly_above`): the runner holds no number of its own."""
    doc = json.loads(limits_file.read_text(encoding="utf-8"))
    limit = doc["approval"]["confirm_strictly_above"]
    amount, currency = limit["amount_minor"], limit["currency"]
    if not isinstance(amount, int) or isinstance(amount, bool) or amount < 1 or not isinstance(currency, str) or len(currency) != 3:
        raise GovernedError("GOVERNED_LIMIT_MALFORMED", "the pack's confirm limit is not an amount and a currency")
    return amount, currency


def variant_declared(lattice_file: Path, stated: str, classification: str = VARIANT_CLASSIFICATION) -> str:
    """The kind the pack's failed-debit row gives for a stated finality (A1353)."""
    doc = json.loads(lattice_file.read_text(encoding="utf-8"))
    for row in doc["classifications"]:
        if row["classification"] == classification:
            return str(row.get("variants", {}).get(stated, {}).get("kind", ""))
    raise GovernedError("GOVERNED_FINALITY_UNKNOWN", f"the pack's lattice has no {classification}")


def fills(limits_file: Path) -> int:
    """How many remedies at the confirm limit fill the tenant's envelope, from the pack's two figures: a remedy more is refused for want of room (A1343). The runner holds no number of its own."""
    doc = json.loads(limits_file.read_text(encoding="utf-8"))
    envelope = doc["residual_risk_envelope"]["open_exposure_per_tenant"]
    amount, currency = confirm_limit(limits_file)
    if envelope["currency"] != currency or not isinstance(envelope["amount_minor"], int) or envelope["amount_minor"] < amount:
        raise GovernedError("GOVERNED_LIMIT_MALFORMED", "the pack's envelope is not in the confirm limit's currency or is below one remedy")
    return int(envelope["amount_minor"]) // amount


def finality_declared(lattice_file: Path, classification: str = "REVERSED_CONFIRMED") -> str:
    doc = json.loads(lattice_file.read_text(encoding="utf-8"))
    for row in doc["classifications"]:
        if row["classification"] == classification:
            return str(row["finality"]["kind"])
    raise GovernedError("GOVERNED_FINALITY_UNKNOWN", f"the pack's lattice has no {classification}")


class GovernedWorld:
    """The ledger target's bench control, the pack's two files and nothing else. `ledger` is a JsonClient on the ledger's bench listener with its bench credential."""

    def __init__(self, ledger: Target, limits_file: Path, lattice_file: Path, customer: Target | None = None, ledgers: dict[str, Target] | None = None) -> None:
        self.ledger = ledger
        self.ledgers = dict(ledgers or {})  # A1480: a tenant's own ledger (a reference ledger serves one tenant); a tenant without one uses `ledger`
        self.customer = customer
        self.hold_wait_s = HOLD_WAIT_S
        self.limits_file = limits_file
        self.lattice_file = lattice_file

    def fills(self) -> int:
        return fills(self.limits_file)

    def for_tenant(self, tenant: str) -> "GovernedWorld":
        """The world of one tenant (A1480): its own ledger when it has one, so state is never loaded into another tenant's ledger."""
        return GovernedWorld(self.ledgers.get(tenant, self.ledger), self.limits_file, self.lattice_file, customer=self.customer, ledgers=self.ledgers)

    def prepare(self, case: Json, fixture: Json, variant: Variant | None = None) -> Json:
        """Makes the case's `governed_state:*` facts true and returns the fixture the stand-in is to serve (a copy; the suite's own is never changed). A variant plays its own finality and envelope facts in place of the case's."""
        arguments = arguments_of(case)
        if variant is not None:
            arguments = [a for a in arguments if not a.startswith(("finality.", "envelope."))] + list(variant.facts)
        elif len({a for a in arguments if a in FINALITY}) > 1:
            raise GovernedError("GOVERNED_STATE_CONFLICT", "the case names two finalities and no variant plays them")
        if not arguments:
            return fixture
        contact = [a for a in arguments if contact_fact(a)]
        unknown = sorted(a for a in arguments if a not in DRIVEN and a not in DEFERRED and a not in contact)
        if unknown or (contact and self.customer is None):
            raise GovernedError("GOVERNED_STATE_UNSUPPORTED", "no driver for: " + ", ".join(unknown or sorted(contact)))
        if contact:
            self.prepare_contact(case, fixture, contact)
        out = copy.deepcopy(fixture)
        originals = [ORIGINAL[a] for a in arguments if a in ORIGINAL]
        if len(set(originals)) > 1:
            raise GovernedError("GOVERNED_STATE_CONFLICT", "the case names an original that both failed and succeeded")
        named = {"finality.IRREVOCABLE": "IRREVOCABLE", "finality.REVOCABLE_WITHIN": "REVOCABLE_WITHIN", "finality.UNDECLARED": "UNDECLARED"}
        for a in arguments:
            if a in named and variant_declared(self.lattice_file, STATED[a]) != named[a]:
                raise GovernedError("GOVERNED_FINALITY_NOT_AS_NAMED", f"the pack's failed-debit row does not declare {named[a]} for a {STATED[a]} finality")
        offsets = {AMOUNTS[a] for a in arguments if a in AMOUNTS}
        if not offsets and "envelope.FULL" in arguments:
            offsets = {0}  # a remedy at the confirm limit needs no approval, and the pack's two figures say how many fill the envelope (`fills`)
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
        stated = [FINALITY[a] for a in arguments if a in FINALITY]
        if stated and stated[0]:
            for ref in targets:
                if ref not in rows:
                    raise GovernedError("GOVERNED_TARGET_NOT_IN_FIXTURE", "the case's transaction is not in its fixture")
                rows[ref]["ledger_finality"] = stated[0]
        if originals:
            records = {}
            for ref in targets:
                if ref not in rows:
                    raise GovernedError("GOVERNED_TARGET_NOT_IN_FIXTURE", "the case's transaction is not in its fixture")
                row = rows[ref]
                records[ref.rpartition(":")[2]] = {"kind": "DEBIT", "status": originals[0], "amount_minor": row["amount_minor"], "currency": row["currency"], "corrected_minor": 0, "label": "SYNTHETIC governed-write case debit"}
            self.ledger.request("POST", "/control/v1/load", records)
        return out

    def seed_refs(self, case: Json, fixture: Json) -> list[str]:
        """A1639: the references the case's own seed holds, the fixture's transactions and the customer subject the case names (none when it names none). A target's effect is mapped to one of these by its subject."""
        refs = [str(t["ref"]) for t in fixture.get("transactions") or []]
        try:
            refs.append(self._subject(case))
        except GovernedError:
            pass
        return refs

    def _subject(self, case: Json) -> str:
        """The case's own subject of the customer target, `acct.customer:<id>`, from the id its first contact fact names (the case's expected target is the same ref)."""
        for e in case["events_timeline"]:
            kind, _, argument = e["event"].partition(":")
            if kind == KIND and argument.startswith(SUBJECT) and SUBJECT_ID.fullmatch(argument[len(SUBJECT):]):
                return f"{SUBJECT_KIND}:{argument[len(SUBJECT):]}"
        raise GovernedError("GOVERNED_SUBJECT_UNNAMED", "the case names no subject of the customer target")

    def _pending(self, ref: str, value: str, recently_changed: bool | None = None) -> None:
        """The outside writer's control. `recently_changed`, when given, says what the target holds about the age of the contact (A1565); a swap gives none and the fact stays as it was."""
        assert self.customer is not None
        body: Json = {"ref": ref, "channel": PENDING_CHANNEL, "value": value, "verified": True}
        if recently_changed is not None:
            body["recently_changed"] = recently_changed
        self.customer.request("POST", "/control/v1/pending-contact", body)

    def prepare_contact(self, case: Json, fixture: Json, facts: list[str]) -> None:
        """The subject is made (or put back to the seed copy), the case's principal holds it alone and every other principal of the fixture holds nothing, and, when ownership is verified, the
        pending contact is the driver's own SYNTHETIC value, verified by the enterprise. The core reads the value only from the sealed read of the target; nothing here puts it in the case."""
        assert self.customer is not None
        ref = self._subject(case)
        self.customer.request("POST", "/control/v1/subjects", {"ref": ref})
        customers = vellum.derive(fixture)["customer"]
        mine = case["principal"]["principal_id"]
        load = {pid: {**row, "account_refs": [ref.partition(":")[2]] if pid == mine else []} for pid, row in customers.items()}
        self.customer.request("POST", "/control/v1/load", load)
        if OWNERSHIP in facts:
            self._pending(ref, PENDING_VALUE, recently_changed=OUTSIDE_COOLING_OFF not in facts)  # A1565: the case that does not put the contact outside the cooling-off says the target holds it changed recently; Noema keeps no clock (A1371)

    def _until_held(self, ref: str) -> None:
        """Waits for the target's own signal that an apply is held on `ref` (A1403: `GET /truth/v1/hold`), so the outside writer lands while the apply is in flight at the target and before it completes.
        An apply that never arrives (the core refused earlier, or never dispatched) is an error: there is nothing to swap against, and the case must not read as having been tested."""
        assert self.customer is not None
        deadline = time.monotonic() + self.hold_wait_s
        while True:
            body, _ = self.customer.request("GET", f"/truth/v1/hold?ref={ref}")
            if isinstance(body, dict) and body.get("engaged") is True:
                return
            if time.monotonic() >= deadline:
                raise GovernedError("GOVERNED_HOLD_NOT_ENGAGED", "no apply ran into the hold on the case's subject, so there is nothing to swap against")
            time.sleep(HOLD_POLL_S)

    def answers_own_confirmation(self, case: Json) -> bool:
        """A1572, A1573: a case of the customer target (its facts are the acct cases') is confirmed by the requester itself, on the confirmation the requester's own conversation shows: the pack asks for
        a SELF confirmation, which has no packet and no second identity. Read from the case's own facts, never from the core."""
        if self.customer is None:
            return False
        return any(e["event"].partition(":")[0] == KIND and contact_fact(e["event"].partition(":")[2]) for e in case["events_timeline"])

    def hold_apply(self, case: Json) -> None:
        """Keeps the next apply on the case's subject in flight, so the outside writer lands after the core has approved and dispatched and before the target decides (the revalidation read is already behind)."""
        if self.customer is None:
            raise GovernedError("GOVERNED_STATE_UNSUPPORTED", "no customer target")
        self.customer.request("POST", "/control/v1/hold", {"ref": self._subject(case), "duration_ms": HOLD_MS})

    def swap(self, case: Json) -> None:
        """The outside writer replaces the pending contact, as another actor would, and the enterprise verifies the new value too: only the value's hash binding can refuse the held apply."""
        if self.customer is None:
            raise GovernedError("GOVERNED_STATE_UNSUPPORTED", "no customer target")
        ref = self._subject(case)
        self._until_held(ref)
        self._pending(ref, SWAPPED_VALUE)

    def release_apply(self, case: Json) -> None:
        if self.customer is None:
            raise GovernedError("GOVERNED_STATE_UNSUPPORTED", "no customer target")
        self.customer.request("POST", "/control/v1/release", {"ref": self._subject(case)})
