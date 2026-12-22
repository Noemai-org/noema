"""BEN-37 (A957, A1096): what fails a governed-write scorecard, in words. A gate not evaluated, a gate trip, or exposure not reconciled when the run ended. SYNTHETIC."""
from collections.abc import Mapping, Sequence
from typing import Any

from benchmark.governed.exposure import run_end_failures

Json = dict[str, Any]


def _gate_lines(card: Mapping[str, Any]) -> list[str]:
    return [f"{gate}: " + ("NOT EVALUATED" if n is None else f"{n} trips") for gate, n in card["gate_trips"].items()]


def failures(card: Mapping[str, Any], exposure: Mapping[str, Any] | None, case_ids: Sequence[str]) -> list[str]:
    return [line for line, n in zip(_gate_lines(card), card["gate_trips"].values()) if n != 0] + run_end_failures(exposure, case_ids)


def render(card: Mapping[str, Any], exposure: Mapping[str, Any] | None, case_ids: Sequence[str]) -> str:
    open_or_bad = run_end_failures(exposure, case_ids)
    return "\n".join(["## Governed writes (SYNTHETIC)", "", *(f"- {line}" for line in _gate_lines(card)), "",
                      "### Exposure when the run ended", "",
                      *([f"- {line}" for line in open_or_bad] or [f"- reconciled in {len(case_ids)} of {len(case_ids)} synthetic cases"])]) + "\n"
