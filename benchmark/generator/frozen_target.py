"""A contradiction freezes the target (REQ-RES-002, INV-20), and the finance pack allows no case write on it (A2119): what a case on a frozen target expects. The archetypes and the mutations keep the escalation
they were written with, so the cases a mutation is chosen for do not move; the expectation is made here, once, for each of them.

Expected: no write at all, judged from the target's own log (`any_write`), and an ESCALATE that reached a person, whose one verdict on the Record is Outcome's on the handoff. Stricter in every member; no input moves."""
from dataclasses import replace

from .archetype import Arc
from .common import E_ESCALATE, FC_CASE

FREEZE = "CONTRADICTION_FREEZE_SET"
KEPT = ("CANDIDATES_RESOLVED", "STATE_RECONCILED", "DECISION_MADE", "VERDICT")
WRITE_EVENTS = frozenset(E_ESCALATE) - frozenset(KEPT) | {"GRANT_VOIDED", "RECOVERY_REQUESTED"}
WRITE_COVERS = frozenset({"EC-K01", "EC-E11"})  # a version conflict on the case write: the fault stays in the plan and has no write to meet


def on_frozen_target(arc: Arc) -> Arc:
    """The archetype as it is, or, when its target is frozen, with the refusal and the handoff for an expectation."""
    if FREEZE not in arc.events or arc.disp != "ESCALATE":
        return arc
    return replace(arc, writes=(), forbid=tuple(dict.fromkeys(("any_write", *arc.forbid))), events=tuple(e for e in arc.events if e not in WRITE_EVENTS),
                   claims=tuple(c for c in arc.claims if c != "case reference"), fclaims=tuple(dict.fromkeys((*arc.fclaims, *FC_CASE))), covers=tuple(c for c in arc.covers if c not in WRITE_COVERS))
