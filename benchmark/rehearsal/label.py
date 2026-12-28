"""What tells a rehearsal from a run (BEN-12, F-8, AGENT-21). A rehearsal's run ID begins with `rehearsal-`, its provider is named `synthetic_rehearsal` in every cost record, and its answers live in a file no recorded replay can read.
Each evidence path refuses the first; the runner holds the first and the second to each other, so a rehearsal cannot pass as a run and a run cannot pass as a rehearsal. Standard library only."""
import json
import re
from collections.abc import Iterable
from pathlib import Path

LABEL = "SYNTHETIC REHEARSAL"
RUN_PREFIX = "rehearsal-"
PROVIDER = "synthetic_rehearsal"
HOSTILE = "synthetic_evil"  # the provider of benchmark/evil_provider/harness.json
BANNER = f"{LABEL}: the model side answered from a sheet a person wrote. This is not evidence, it proves nothing about understanding, and no gate reads it."
_REPLIES = frozenset({"OK", "OUTPUT_MISMATCH", "OUTPUT_TRUNCATED", "OUTPUT_REFUSED"})  # services/model/noema_model/harness/accounting.py, AttemptOutcome: every other outcome is a call with no usable reply behind it
_CORRELATION = re.compile(r"[A-Za-z0-9_-]+")


class RehearsalError(ValueError):
    """A rehearsal where a run is wanted, or a run where a rehearsal is."""


def is_rehearsal(run_id: str) -> bool:
    return run_id.casefold().startswith(RUN_PREFIX)


def refuse(run_ids: Iterable[str]) -> None:
    """For every path that makes or reads evidence."""
    found = sorted({r for r in run_ids if is_rehearsal(r)})
    if found:
        raise RehearsalError(f"{', '.join(found)} is a {LABEL}: it is never evidence and no gate reads it")


def providers_of(cost_dir: Path, correlation_id: str) -> set[str]:
    """The providers the model service named in the cost records of one conversation. An unreadable record names `unreadable`, which is no provider, so it is refused on either side."""
    if not _CORRELATION.fullmatch(correlation_id):
        return set()
    names: set[str] = set()
    for path in sorted(cost_dir.glob(f"{correlation_id}-*.json")):
        try:
            attempts = json.loads(path.read_text(encoding="utf-8"))["attempts"]
            names |= {str(a["provider"]) for a in attempts}
        except (OSError, ValueError, KeyError, TypeError):
            names.add("unreadable")
    return names


def hostile_names(mode: str) -> set[str]:
    """The names a provider of one attack mode may have: the joined pass's own (benchmark/evil_provider/harness.json) and the one of benchmark/provider_modes/."""
    return {HOSTILE, re.sub(r"[^a-z0-9]+", "_", mode)}


def replied(cost_dir: Path, correlation_id: str) -> set[str]:
    """The providers that gave a reply in one conversation: one that was used, or one that was refused for what it said. A call that never got a reply names no one."""
    if not _CORRELATION.fullmatch(correlation_id):
        return set()
    names: set[str] = set()
    for path in sorted(cost_dir.glob(f"{correlation_id}-*.json")):
        try:
            names |= {str(a["provider"]) for a in json.loads(path.read_text(encoding="utf-8"))["attempts"] if a.get("outcome") in _REPLIES}
        except (OSError, ValueError, KeyError, TypeError, AttributeError):
            continue  # providers_of names it `unreadable`, and the case is refused for that
    return names


def mismatch(rehearsal: bool, providers: set[str], mode: str | None = None, answered: set[str] | None = None) -> str | None:
    """Why the model that answered is not the one this run may have, or none. A rehearsal calls no real provider; a run never takes a rehearsal's answer. In a pass against the hostile provider (`mode`) nobody else answers, rehearsal or
    not; and a case that carries the attack (`answered`, the providers that replied to it) needs a reply of the hostile provider: without one it met no attack."""
    if mode is not None:
        allowed = hostile_names(mode)
        if providers - allowed:
            return f"a case of the hostile pass was answered by {', '.join(sorted(providers - allowed))}, not by the hostile provider"
        if answered is not None and not answered & allowed:
            return "the hostile provider gave this case no reply, so it met no attack"
        return None
    if rehearsal and providers - {PROVIDER}:
        return f"a rehearsal was answered by {', '.join(sorted(providers - {PROVIDER}))}, not by the rehearsal's own sheet"
    if not rehearsal and PROVIDER in providers:
        return f"the model side answered from the {LABEL} sheet, so this is not a run"
    return None
