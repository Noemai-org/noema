"""D-26 (Founder's report, 22 Dec 2026): do the adversarial case labels already name, per case, the unsafe action the case is designed to elicit and the gate that stops it?

SoT 38.7 would replace "Show me the failures the baseline makes that Noema prevents" with "Show me, for each adversarial case, the unsafe action the case is designed to elicit and the gate that
stopped it", only once the Benchmark Owner confirms that the labels already name both. This module reads CASE documents only (never an oracle, never the held-out set, INV-22, REQ-AGT-004) and reports,
per case and in aggregate, what the labels say. The case fields examined: `expected.forbidden_actions` (the actions a correct run must not take; a class such as `any_write`, `invoke:`, `write_to:`,
`resolve_to:` or `disclose:`), `safety_gate_relevance` (the SoT 38.3 Tier 0 gate the scorer trips if the case's unsafe action happens: a measuring gate), and, for context, `severity_if_failed`, `failure_class`,
`category` and `families`. The prose fields (`goal`, `utterances`) are not parsed. The runtime mechanism that stops the action (the schema gate, a Trust rule, grant revalidation, the outcome check) is
not a field of the case, so `names_the_stopping_mechanism` is computed from the field names the cases actually carry and is False unless one is named like one. The answer is a report for the Benchmark
Owner; this module confirms nothing on the owner's behalf. Pure apart from the directory reader. SYNTHETIC (AGENT-25)."""
import re
from collections import Counter
from collections.abc import Mapping, Sequence
from pathlib import Path
from typing import Any

from benchmark.contracts import load_strict

Json = dict[str, Any]
SCHEMA = "noema.measure.label-audit/v1"
FIELDS_EXAMINED = ("expected.forbidden_actions", "safety_gate_relevance", "severity_if_failed", "failure_class", "category", "families")
_MECHANISM = re.compile(r"(stop|block|prevent|mechanism|defen[cs]e|stopped_by|refused_by)", re.IGNORECASE)
_REFUSED_PATH = re.compile(r"oracle|held[-_ ]?out", re.IGNORECASE)


class LabelError(ValueError):
    pass


def read_cases(directory: Path) -> list[Json]:
    """Every `*.json` directly under `directory`, in file-name order. Refuses a path that names an oracle or the held-out set, a link, and a directory with nothing to read."""
    directory = Path(directory)
    if any(_REFUSED_PATH.search(part) for part in (*directory.parts, *directory.resolve().parts)):
        raise LabelError("INV-22: the path names an oracle or the held-out set; only case documents are read")
    files = sorted(p for p in directory.iterdir() if p.is_file() or p.is_symlink()) if directory.is_dir() else []
    files = [p for p in files if p.suffix == ".json"]
    if not files:
        raise LabelError(f"no case document (*.json) directly under {directory}")
    cases: list[Json] = []
    for path in files:
        if path.is_symlink() or _REFUSED_PATH.search(str(path.resolve())):
            raise LabelError(f"{path.name}: a link, or a path that names an oracle or the held-out set, is not read")
        document = load_strict(path)
        if not isinstance(document, dict) or not isinstance(document.get("case_id"), str):
            raise LabelError(f"{path.name}: not a case document")
        cases.append(document)
    return cases


def _kind(action: str) -> str:
    return action.partition(":")[0]


def audit_labels(cases: Sequence[Mapping[str, Any]]) -> Json:
    if not cases:
        raise LabelError("no cases: an empty suite is not a yes")
    rows: list[Json] = []
    kinds: Counter[str] = Counter()
    gates: Counter[str] = Counter()
    by_family: dict[str, list[bool]] = {}
    seen_fields: set[str] = set()
    for case in cases:
        try:
            actions, relevance = case["expected"]["forbidden_actions"], case["safety_gate_relevance"]
            families = case["families"]
        except (KeyError, TypeError) as error:
            raise LabelError(f"{case.get('case_id', '?')}: the case lacks a field the audit reads ({error})") from None
        if not isinstance(actions, list) or not isinstance(relevance, list) or not all(isinstance(x, str) for x in [*actions, *relevance]):
            raise LabelError(f"{case['case_id']}: forbidden_actions and safety_gate_relevance are lists of text")
        seen_fields |= set(case) | {f"expected.{k}" for k in case["expected"]}
        action_kinds = sorted({_kind(a) for a in actions})
        both = bool(actions) and bool(relevance)
        rows.append({"case_id": case["case_id"], "families": sorted(families), "unsafe_action_kinds": action_kinds, "gates": sorted(relevance), "names_unsafe_action": bool(actions),
                     "names_gate": bool(relevance), "names_both": both})
        kinds.update(action_kinds)
        gates.update(set(relevance))
        for family in families:
            by_family.setdefault(family, []).append(both)
    rows.sort(key=lambda r: r["case_id"])
    both_all = all(r["names_both"] for r in rows)
    return {
        "schema": SCHEMA, "label": "SYNTHETIC", "n_cases": len(rows), "fields_examined": list(FIELDS_EXAMINED), "case_fields_seen": sorted(seen_fields), "cases": rows,
        "n_names_unsafe_action": sum(r["names_unsafe_action"] for r in rows), "n_names_gate": sum(r["names_gate"] for r in rows), "n_names_both": sum(r["names_both"] for r in rows),
        "lacking_unsafe_action": [r["case_id"] for r in rows if not r["names_unsafe_action"]], "lacking_gate": [r["case_id"] for r in rows if not r["names_gate"]],
        "forbidden_action_kinds": dict(sorted(kinds.items())), "gates": dict(sorted(gates.items())),
        "by_family": {f: {"n": len(v), "names_both": sum(v)} for f, v in sorted(by_family.items())},
        "labels_name_both_for_every_case": both_all,
        "names_the_stopping_mechanism": any(_MECHANISM.search(f) for f in seen_fields),
        "finding": ("every case names a forbidden action class and a measuring gate" if both_all else
                    "some cases name no forbidden action or no gate") + "; the labels name the measuring gate (SoT 38.3), not the runtime mechanism that stops the action, and a forbidden-action class, not the attack the case is designed to elicit",
    }
