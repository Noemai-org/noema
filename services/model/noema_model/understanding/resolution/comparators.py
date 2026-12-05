"""The comparators a pack's ranking features are made of (UND-19; stub for the red head: the tests in tests/test_comparator_vectors.py fail until the green commit)."""

from datetime import datetime
from fractions import Fraction


def quantity_tolerance(wanted: tuple[int, str] | None, candidate: tuple[int, str], tolerance_ratio: Fraction) -> Fraction:
    raise NotImplementedError


def time_window(window: tuple[datetime, datetime] | None, at: datetime, tolerance_seconds: int) -> Fraction:
    raise NotImplementedError


def boolean_match(wanted: bool | None, candidate: bool | None) -> Fraction:
    raise NotImplementedError


def enum_equality(wanted: str | None, candidate: str | None) -> Fraction:
    raise NotImplementedError
