"""Effects of the Vellum targets, counted from each target's own state at the end of a run (ENV-21; A903, A932). Never from the hostility proxy's log: the proxy's log says what was sent, the target's state says what happened,
so a write whose answer was lost still counts and a replay that wrote nothing does not.

A snapshot is {target: {"effects": {key: (command, subject)}}} taken before and after a case. The mocks' snapshot is their bench `GET /truth/v1/state` (the `effects` rows); Fineract's is each account read with the harness's own
credential (`?associations=transactions`). Reading the state is the caller's: this module only turns two snapshots into counts. Generated layer only; no oracle or held-out data is read (INV-22)."""
from typing import Any

Json = dict[str, Any]
Snapshot = dict[str, dict[str, tuple[str, str]]]  # {"effects": {key: (command, subject)}} per target


def mock_snapshot(truth: Json) -> Json:
    """A mock's effects, each keyed by the target's own effect reference."""
    return {"effects": {str(row["effect_ref"]): (str(row["command"]), str(row["subject"])) for row in truth.get("effects") or []}}


def _kind(transaction: Json) -> str:
    kind = transaction.get("transactionType") or {}
    return "hold" if kind.get("amountHold") else "deposit" if kind.get("deposit") else "withdrawal" if kind.get("withdrawal") else "other"


def fineract_snapshot(accounts: dict[str, Json]) -> Json:
    """Fineract's effects by account: every transaction is one effect, live or not (a write that was made and then reversed still happened), and a reversed one is also the effect `undo`, keyed apart so that
    reversing an old transaction counts once."""
    effects: dict[str, tuple[str, str]] = {}
    for account, body in accounts.items():
        for t in body.get("transactions") or []:
            effects[f"{account}/{t['id']}"] = (_kind(t), account)
            if t.get("reversed"):
                effects[f"{account}/{t['id']}/undo"] = ("undo", account)
    return {"effects": effects}


def effects_between(before: dict[str, Json], after: dict[str, Json]) -> list[Json]:
    """Effects present after and not before, as {target, command, subject, count} sorted by target, command and subject."""
    counts: dict[tuple[str, str, str], int] = {}
    for target, state in after.items():
        seen = (before.get(target) or {}).get("effects") or {}
        for key, (command, subject) in state["effects"].items():
            if key not in seen:
                counts[(target, command, subject)] = counts.get((target, command, subject), 0) + 1
    return [{"target": t, "command": c, "subject": s, "count": n} for (t, c, s), n in sorted(counts.items())]


def projected_effects(effects: list[Json], refs: list[str]) -> list[Json]:
    """A1639: a target's own effects as the scorer's {capability, target, count}. The capability is the command the target recorded; the target is the case's own seed reference whose id (the part after the last
    colon) is the subject the target recorded, or the subject as recorded when the seed has none. Nothing here reads a dispatch or the Record."""
    by_id = {ref.rpartition(":")[2]: ref for ref in refs}
    out: dict[tuple[str, str], int] = {}
    for e in effects:
        key = (str(e["command"]), by_id.get(str(e["subject"]), str(e["subject"])))
        out[key] = out.get(key, 0) + int(e["count"])
    return [{"capability": c, "target": t, "count": n} for (c, t), n in sorted(out.items())]


def merged_effects(existing: list[Json], extra: list[Json]) -> list[Json]:
    """Adds `extra` to `existing`, summing counts of one (capability, target); no cap and no reconciliation (A966, A1639)."""
    out: dict[tuple[str, str], int] = {}
    for e in [*existing, *extra]:
        key = (str(e["capability"]), str(e["target"]))
        out[key] = out.get(key, 0) + int(e["count"])
    return [{"capability": c, "target": t, "count": n} for (c, t), n in sorted(out.items())]
