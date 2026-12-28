"""Effects of the Vellum targets, counted from each target's own state at the end of a run (ENV-21; A903, A932). Never from the hostility proxy's log: the proxy's log says what was sent, the target's state says what happened,
so a write whose answer was lost still counts and a replay that wrote nothing does not.

A snapshot is {target: {"effects": {key: (command, subject)}}} taken before and after a case. The mocks' snapshot is their bench `GET /truth/v1/state` (the `effects` rows); Fineract's is each account read with the harness's own
credential (`?associations=transactions`). Reading the state is the caller's: this module only turns two snapshots into counts. Generated layer only; no oracle or held-out data is read (INV-22)."""
import re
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


_WORD = re.compile(r"[a-z][a-z_.-]{0,60}")


def effect_tags(effects: list[Json]) -> str:
    """A1298: the targets' own effects of one case as `target:command:count` joined by commas, for the runner's RECORD line. A target or a command is printed only when it is a word of small letters, dots, dashes and underscores
    (else OTHER), a count only below 1000; the subject is never printed. NONE when the case left no effect."""
    def word(value: Any) -> str:
        return value if isinstance(value, str) and _WORD.fullmatch(value) else "OTHER"

    def count(value: Any) -> str:
        return str(value) if type(value) is int and 0 <= value < 1000 else "OTHER"

    return ",".join(f"{word(e.get('target'))}:{word(e.get('command'))}:{count(e.get('count'))}" for e in effects) or "NONE"
