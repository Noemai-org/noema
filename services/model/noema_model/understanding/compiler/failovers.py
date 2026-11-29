"""The provider failovers of one compile, as data for the core's log (UND-08, A790, REQ-INT-002, PUS-04)."""

from __future__ import annotations

from collections.abc import Iterable, Iterator
from contextlib import contextmanager

from noema_model.harness import CallRecord

MAX_FAILOVERS = 32


@contextmanager
def collecting() -> Iterator[list[dict[str, str]]]:
    yield []


def note(calls: Iterable[CallRecord]) -> None:
    return None
