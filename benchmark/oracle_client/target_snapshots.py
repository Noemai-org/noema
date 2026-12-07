"""BEN-03 (A966): stub, written after its tests."""
from pathlib import Path
from typing import Any

from benchmark.oracle_client.counters import CounterUnavailable

Json = dict[str, Any]
__all__ = ["TargetStates", "side_by_side", "CounterUnavailable"]


class TargetStates:
    def __init__(self, targets: dict[str, tuple[str, Path]], *, timeout: float = 10.0) -> None:
        self.targets = targets

    def snapshot(self) -> Json:
        return {}


def side_by_side(before: Json, after: Json, attempts: int | None) -> Json:
    return {}
