"""BEN-35 (A2323): the faults the coverage check must catch, applied to `benchmark.matrix.executed` IN MEMORY by the test run, never written to the module (no production source is edited).
A plant is named by the environment variable NOEMA_MATRIX_PLANT (the suite's own proof that every rule can fail) or by a file `.plant/<name>` in the branch (a CI run that shows the fault red; the file is removed for the green run). SYNTHETIC."""
import os
from collections.abc import Callable
from pathlib import Path
from types import ModuleType
from typing import Any

Plant = Callable[[ModuleType], None]


def _claimed_covered(module: ModuleType) -> None:
    """Coverage read from the matrix's own case lists: a row that names cases counts as covered, whatever ran."""
    original = getattr(module, "coverage")

    def coverage(doc: dict[str, Any], read: Any) -> Any:
        report = original(doc, read)
        for row in doc["rows"]:
            if row["cases"] and report.states[row["id"]] == "NOT_RUN":
                report.states[row["id"]] = "EXECUTED"
        report.totals = {k: sum(1 for v in report.states.values() if v == k) for k in ("EXECUTED", "NOT_RUN", "UNCOVERED")}
        return report
    setattr(module, "coverage", coverage)


def _error_counts(module: ModuleType) -> None:
    """A result that ended as an ERROR counts as an executed case."""
    original = getattr(module, "read_results")

    def read_results(results: Path, run_id: str) -> Any:
        read = original(results, run_id)
        return type(read)(executed=read.executed | frozenset(read.errored), errored={}, unreadable=read.unreadable)
    setattr(module, "read_results", read_results)


def _other_run_counts(module: ModuleType) -> None:
    """The run ID is not checked: an older run's results count as this run's."""
    original = getattr(module, "read_results")

    def read_results(results: Path, run_id: str) -> Any:
        return original(results, "")
    setattr(module, "read_results", read_results)


def _any_case_covers(module: ModuleType) -> None:
    """One executed case of the several a row names covers the whole row."""
    original = getattr(module, "coverage")

    def coverage(doc: dict[str, Any], read: Any) -> Any:
        report = original(doc, read)
        for row in doc["rows"]:
            if row["cases"] and any(c in read.executed for c in row["cases"]):
                report.states[row["id"]] = "EXECUTED"
        report.totals = {k: sum(1 for v in report.states.values() if v == k) for k in ("EXECUTED", "NOT_RUN", "UNCOVERED")}
        return report
    setattr(module, "coverage", coverage)


def _open_row_passes(module: ModuleType) -> None:
    """The guard exits 0 whatever the rows say."""
    original = getattr(module, "main")

    def main(argv: list[str] | None = None) -> int:
        code = original(argv)
        return 0 if code == 1 else code
    setattr(module, "main", main)


def _skip_unseen(module: ModuleType) -> None:
    """The skipped-test finder reports nothing."""
    setattr(module, "skipped_tests", lambda paths: [])


PLANTS: dict[str, Plant] = {
    "claimed-covered": _claimed_covered,
    "error-counts": _error_counts,
    "other-run-counts": _other_run_counts,
    "any-case-covers": _any_case_covers,
    "open-row-passes": _open_row_passes,
    "skip-unseen": _skip_unseen,
}


def apply_marked(marker_dir: Path, module: ModuleType) -> list[str]:
    """Apply the plants the environment or `.plant/<name>` files name; an unknown name is an error, never ignored. Returns the names applied."""
    names = [n for n in (os.environ.get("NOEMA_MATRIX_PLANT", ""),) if n]
    if marker_dir.is_dir():
        names += sorted(p.name for p in marker_dir.iterdir() if p.is_file() and not p.name.lower().startswith("readme") and p.name != ".gitkeep")
    for name in names:
        if name not in PLANTS:
            raise ValueError(f"no plant named {name!r}")
        PLANTS[name](module)
    return names
