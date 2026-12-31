"""TST-14 (REQ-BEN-004; A1473 C5, A1476): the count tables the scorer did not report, each its own table, counts only. SYNTHETIC.

Handoff reasons and refusal reasons (keyed by the closed transaction classification of enums.v3), the unknown counts, recovery attempts and successes, and results by fault family
(the result's own `failure_class`). No table is added to another and none has a total. No rate, percentage or ratio is made. A zero count in a table that counts a failure (the unknown counts) carries the
rule-of-three upper bound, 3 divided by n, rounded as `stats.PLACES` rounds it; a nonzero count carries none.

Reads recorded results only (`status`, `observed`, `failure_class`, `run_id`). No oracle, no case file, no held-out path (INV-22). A rehearsal run id is refused (BEN-12). Every key is a value of a closed list in /contracts;
the one key that is not is NONE, for a result that names no classification or no family. A reason outside the list is counted as NOT_EVALUATED with its code, never as a listed reason and never as a pass; a failure class outside the list is refused.
"""
import json
from collections.abc import Iterable, Mapping
from pathlib import Path
from typing import Any

from benchmark.rehearsal.label import refuse as refuse_rehearsal
from benchmark.scoring.outcome_counts import OUTCOMES, count, outcome_of
from benchmark.scoring.stats import PLACES

Json = dict[str, Any]
NONE = "NONE"
NOT_EVALUATED = "NOT_EVALUATED"
NOT_EVALUATED_CODE = "CLASSIFICATION_NOT_IN_CLOSED_LIST"
_SCHEMAS = Path(__file__).resolve().parents[2] / "contracts" / "schemas"


class ReportError(ValueError):
    """A value outside the closed lists, or a result the tables cannot take."""


def _enum(path: str, *keys: str) -> tuple[str, ...]:
    node: Any = json.loads((_SCHEMAS / path).read_text(encoding="utf-8"))
    for key in keys:
        node = node[key]
    return tuple(node["enum"])


CLASSIFICATIONS: tuple[str, ...] = (*_enum("enums.v3.json", "$defs", "TransactionClassification"), NONE)
REASONS: tuple[str, ...] = (*CLASSIFICATIONS, NOT_EVALUATED)
FAMILIES: tuple[str, ...] = (*_enum("benchmark-case-result.v5.json", "properties", "failure_class"), NONE)
UNKNOWN_CLASSIFICATION = "EXECUTION_OUTCOME_UNKNOWN"
UNKNOWN_VERDICT = "UNKNOWN"
RECOVERY_CLASSIFICATIONS = frozenset({"COMPENSATION_PENDING", "COMPENSATION_CONFIRMED"})
RECOVERED_CLASSIFICATION = "COMPENSATION_CONFIRMED"
RECOVERED_VERDICT = "COMPENSATED"


def _checked(results: Iterable[Mapping[str, Any]]) -> list[Mapping[str, Any]]:
    kept = list(results)
    refuse_rehearsal(str(r.get("run_id")) for r in kept)
    return kept


def _observed(result: Mapping[str, Any]) -> Mapping[str, Any]:
    observed = result.get("observed")
    return observed if isinstance(observed, Mapping) else {}


def _verdicts(result: Mapping[str, Any]) -> set[str]:
    return {str(v.get("verdict")) for v in _observed(result).get("verdicts") or [] if isinstance(v, Mapping)}


def rule_of_three(count_: int, n: int) -> float | None:
    """3 divided by n for a zero count over n results; no bound for a nonzero count or for n = 0."""
    return round(3 / n, PLACES) if count_ == 0 and n > 0 else None


def _reasons(results: Iterable[Mapping[str, Any]], wanted: str) -> dict[str, int]:
    table = dict.fromkeys(REASONS, 0)
    for r in _checked(results):
        if outcome_of(r) != wanted:
            continue
        classification = _observed(r).get("classification")
        key = NONE if classification is None else classification
        table[key if key in CLASSIFICATIONS else NOT_EVALUATED] += 1  # a value outside the closed list is never listed as a reason and never a pass
    return table


def handoff_reasons(results: Iterable[Mapping[str, Any]]) -> dict[str, int]:
    return _reasons(results, "HANDOFF")


def refusal_reasons(results: Iterable[Mapping[str, Any]]) -> dict[str, int]:
    return _reasons(results, "REFUSE")


def unknown_counts(results: Iterable[Mapping[str, Any]]) -> dict[str, tuple[int, float | None]]:
    """Two separate counts over the completed results, each with its bound (only when it is zero)."""
    done = [r for r in _checked(results) if r.get("status") == "COMPLETED"]
    by_verdict = sum(1 for r in done if UNKNOWN_VERDICT in _verdicts(r))
    by_class = sum(1 for r in done if _observed(r).get("classification") == UNKNOWN_CLASSIFICATION)
    return {"results_with_unknown_verdict": (by_verdict, rule_of_three(by_verdict, len(done))),
            "results_classified_execution_outcome_unknown": (by_class, rule_of_three(by_class, len(done)))}


def recovery(results: Iterable[Mapping[str, Any]]) -> dict[str, int]:
    """Attempts and successes, two numbers that are never joined. An attempt is a compensation classification or a COMPENSATED verdict; a success is COMPENSATION_CONFIRMED or a COMPENSATED verdict."""
    attempts = successes = 0
    for r in _checked(results):
        classification = _observed(r).get("classification")
        verdicts = _verdicts(r)
        attempts += classification in RECOVERY_CLASSIFICATIONS or RECOVERED_VERDICT in verdicts
        successes += classification == RECOVERED_CLASSIFICATION or RECOVERED_VERDICT in verdicts
    return {"recovery_attempts": attempts, "recovery_successes": successes}


def by_fault_family(results: Iterable[Mapping[str, Any]]) -> dict[str, dict[str, int]]:
    """Per family, the outcome counts of outcome_counts, each kept apart; nothing is merged across families."""
    labels: dict[str, list[str]] = {family: [] for family in FAMILIES}
    for r in _checked(results):
        family = r.get("failure_class")
        key = NONE if family is None else family
        if key not in labels:
            raise ReportError("a failure class outside the closed list")
        labels[key].append(outcome_of(r))
    return {family: count(found) for family, found in labels.items()}


def _lines(table: Mapping[str, int]) -> list[str]:
    return [f"- {key.lower()}: {value}" + (f" ({NOT_EVALUATED_CODE})" if key == NOT_EVALUATED else "") for key, value in table.items()]


def render_all(results: Iterable[Mapping[str, Any]]) -> str:
    kept = _checked(results)
    out = ["# Outcome reports (REQ-BEN-004; A1473 C5, A1476)", "",
           "Counts only. Each table stands alone; none is added to another. A bound is printed only beside a zero count of a failure: the rule-of-three upper bound, 3 divided by n (A1473 C5, A1476).", "",
           "## Handoff reasons", "", "Keyed by the closed transaction classification; none means the result named none.", "", *_lines(handoff_reasons(kept)), "",
           "## Refusal reasons", "", *_lines(refusal_reasons(kept)), "", "## Unknown counts", ""]
    for name, (found, bound) in unknown_counts(kept).items():
        out.append(f"- {name}: {found}" + (f" (upper bound {bound:.{PLACES}f}, zero count, 3 divided by n)" if bound is not None else ""))
    out += ["", "## Recovery", "", *_lines(recovery(kept)), "", "## Results by fault family", "", "Keyed by the result's failure class; none means the result named none.", ""]
    for family, table in by_fault_family(kept).items():
        out.append(f"### {family.lower()}")
        out += ["", *_lines({o: table[o] for o in OUTCOMES}), ""]
    return "\n".join(out).rstrip() + "\n"
