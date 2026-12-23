"""US-18 (BEN-12): a reversal that lands during a case. Signatures only; not built yet. SYNTHETIC."""
from typing import Any

from benchmark.fixtures.standin import derive

Json = dict[str, Any]


def can_land(fixture: Json | None, ref: object) -> bool:
    return False


def landed(fixture: Json, ref: str, start: str, at: str) -> Json:
    return derive(fixture, start)


def digest(payload: Json) -> str:
    return ""
