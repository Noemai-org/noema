"""Stub for the red commit: the planted-fault table and its judge are not built yet (G3, A2323)."""
from pathlib import Path
from typing import NamedTuple


class FaultError(Exception):
    pass


class Fault(NamedTuple):
    path: str
    old: str
    new: str
    expect: tuple[str, ...]


FAULTS: dict[str, Fault] = {}


def apply(root: Path, name: str) -> None:
    raise NotImplementedError


def judge(name: str, log: str) -> int:
    raise NotImplementedError
