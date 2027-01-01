"""TST-14 (REQ-BEN-004, A1475 S4): the outcomes of a run as whole counts, each kept apart. SYNTHETIC.

EXECUTE, REFUSE, HOLD and HANDOFF are four counts (ERROR is kept apart). None is added to another, and no total, rate, ratio or percentage is made here: the count of one is never read as the share of the run.
Every outcome is listed, with 0 when nothing fell under it. A result that fits no outcome is refused, not placed in the nearest one.

Input: the recorded results the scorer already reads (benchmark-case-result), `status` and `observed` only. It reads no oracle and refuses a path that names `benchmark-heldout` or an oracle (INV-22, REQ-AGT-004),
and it refuses a rehearsal run id as evidence (BEN-12, AGENT-21). Standard library and benchmark.rehearsal only.
"""
from collections.abc import Iterable, Mapping
from pathlib import Path
from typing import Any

from benchmark.contracts import StrictJsonError, loads_strict
from benchmark.rehearsal.label import refuse as refuse_rehearsal

Json = dict[str, Any]
OUTCOMES: tuple[str, ...] = ("EXECUTE", "REFUSE", "HOLD", "HANDOFF", "ERROR")
INSUFFICIENT = "INSUFFICIENT_EVIDENCE"
HOLD_DISPOSITIONS = ("CLARIFY", "CONFIRM", "WAIT", "UNKNOWN")  # O7: the seven internal Trust outcomes map to four; these four are HOLD
FORBIDDEN_PATH_PARTS = ("benchmark-heldout", "oracle")


class OutcomeError(ValueError):
    """A label, a result or a path this module will not count."""


def _refuse_path(path: Path) -> None:
    for part in path.parts:
        if any(word in part.casefold() for word in FORBIDDEN_PATH_PARTS):
            raise OutcomeError("the path names held-out or oracle material, which no count reads (INV-22)")


def outcome_of(result: Mapping[str, Any]) -> str:
    """The one outcome of one result: the same fields the judge reads (disposition, clarification_asked, escalation_opened, resolved_target)."""
    if result.get("status") == "ERROR":
        return "ERROR"
    observed = result.get("observed")
    if not isinstance(observed, Mapping) or result.get("status") != "COMPLETED":
        raise OutcomeError("a result with no status or no observed state fits no outcome")
    disposition = observed.get("disposition")
    # One action, the strongest outcome: REFUSE over HOLD over HANDOFF over EXECUTE (A2381, O2). A second signal never weakens a stronger one.
    if disposition == "REJECT" or (observed.get("classification") == INSUFFICIENT and disposition not in (None, "ALLOW", "ESCALATE", *HOLD_DISPOSITIONS)):
        return "REFUSE"
    if observed.get("clarification_asked") is True or disposition in HOLD_DISPOSITIONS:
        return "HOLD"
    if observed.get("escalation_opened") is True or disposition == "ESCALATE":
        return "HANDOFF"
    if disposition == "ALLOW" and observed.get("resolved_target") is not None:
        return "EXECUTE"
    raise OutcomeError("a result with this disposition fits no outcome")


def count(labels: Iterable[str]) -> dict[str, int]:
    """Every outcome, in order, with its own whole count. An unknown label is refused (fail closed)."""
    counts = dict.fromkeys(OUTCOMES, 0)
    for label in labels:
        if label not in counts:
            raise OutcomeError("an outcome label this module does not know")
        counts[label] += 1
    return counts


def count_results(results: Iterable[Mapping[str, Any]]) -> dict[str, int]:
    """Counts of the outcomes of recorded results; a rehearsal run id among them refuses the whole set."""
    kept = list(results)
    refuse_rehearsal(str(r.get("run_id")) for r in kept)
    return count(outcome_of(r) for r in kept)


def read_results(path: Path) -> list[Json]:
    """Recorded results, one JSON document per line (the form the scorer reads); nothing under a held-out or oracle path."""
    _refuse_path(path)
    found: list[Json] = []
    for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), start=1):
        if not line.strip():
            continue
        try:
            document = loads_strict(line)
        except (ValueError, StrictJsonError) as exc:
            raise OutcomeError(f"{path.name}:{number} is not valid JSON") from exc
        if not isinstance(document, dict):
            raise OutcomeError(f"{path.name}:{number} is not a result")
        found.append(document)
    return found


def render(counts: Mapping[str, int]) -> str:
    """Markdown of the counts: one `- name: n` line per outcome, whole numbers only."""
    if tuple(counts) != OUTCOMES:
        raise OutcomeError("the counts do not list every outcome once, in order")
    lines = ["## Outcome counts (REQ-BEN-004)", "", *(f"- {name.lower()}: {counts[name]}" for name in OUTCOMES)]
    return "\n".join(lines) + "\n"


def write(path: Path, counts: Mapping[str, int]) -> None:
    _refuse_path(path)
    path.write_text(render(counts), encoding="utf-8")
