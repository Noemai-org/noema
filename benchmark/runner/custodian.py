"""A2300 (BEN-29, INV-22, REQ-AGT-004): the custodian's own folder of cases, as the runner's `--cases-dir`.
The custodian points the runner at a folder only they hold. This repository never contains it, never reads it except through this one loader, and the command's own output is case ids and counts, never a case's words.
Scoring needs no change: `python -m benchmark.scoring --cases DIR --oracles DIR ...` already takes any folder not named `benchmark-heldout` and counts the HELD_OUT layer (scorecard.py)."""
from pathlib import Path
from typing import Any

from benchmark.generator.generate import ROOT

from .suite import Suite, SuiteError, load_suite

LITERAL = "benchmark-heldout"


def load(root: Path) -> Suite:
    """The custodian's folder: outside this checkout, never this repository's own held-out path, and every case HELD_OUT (a generated or partner case among them refuses the whole folder)."""
    resolved = Path(root).resolve()
    if LITERAL in str(resolved).lower():
        raise SuiteError(f"refused: the path names {LITERAL}, which this repository never reads (INV-22, REQ-AGT-004)")
    if resolved == ROOT or ROOT in resolved.parents:
        raise SuiteError("refused: --cases-dir must be outside this repository; the custodian's folder is never part of a checkout")
    return load_suite(resolved, layer="HELD_OUT", guard=False)


def console_lines(summary: dict[str, Any], errors: list[tuple[str, str]]) -> list[str]:
    """What a custodian run prints: the status, the counts, and each failing case's id with its error code. The error's own text is left out, because a case's words can reach it."""
    counts = summary["counts"]
    lines = [f"{case_id}: {message.split(':', 1)[0]}" for case_id, message in sorted(errors)]
    lines.append(f"{summary['status']}: {counts['completed']} of {counts['total']} cases completed, {counts['error']} errors, {counts['invalid']} excluded")
    return lines
