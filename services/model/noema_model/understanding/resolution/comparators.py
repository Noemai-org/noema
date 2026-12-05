"""The comparators a pack's ranking features are made of (UND-19, N12 to N14; REQ-UND-001; INV-14, INV-21).

A comparator knows a kind of value, never a vertical's field: which attribute of a candidate feeds which comparator, with what weight and tolerance, is the pack's data. Each returns a feature in [0, 1] as an
exact Fraction, never a float. The Go ranker runs the same shared vectors (contracts/fixtures/comparator_vectors.json) and must give the same numbers. Name match is not here: it is the matcher's.
"""

from datetime import datetime, timedelta
from fractions import Fraction

_ZERO = Fraction(0)
_ONE = Fraction(1)
_MICROSECOND = timedelta(microseconds=1)
_MICROSECONDS_PER_SECOND = 1_000_000


def _ramp(distance: Fraction, tolerance: Fraction) -> Fraction:
    """1 at distance 0, falling in a straight line to 0 at the tolerance; 0 beyond it and when there is no tolerance."""
    if distance == 0:
        return _ONE
    if tolerance <= 0 or distance >= tolerance:
        return _ZERO
    return _ONE - distance / tolerance


def quantity_tolerance(wanted: tuple[int, str] | None, candidate: tuple[int, str], tolerance_ratio: Fraction) -> Fraction:
    """1 at the wanted quantity, falling in a straight line to 0 at the tolerance (a share of the wanted quantity); 0 when nothing was wanted, no currency was named or the currencies differ."""
    if wanted is None or not wanted[1] or wanted[1] != candidate[1]:
        return _ZERO
    wanted_minor = Fraction(wanted[0])
    return _ramp(abs(Fraction(candidate[0]) - wanted_minor), tolerance_ratio * wanted_minor)


def time_window(window: tuple[datetime, datetime] | None, at: datetime, tolerance_seconds: int) -> Fraction:
    """1 inside the window (both ends included), ramping to 0 at the tolerance outside it, in whole microseconds; 0 when no window was wanted."""
    if window is None:
        return _ZERO
    start, end = window
    if start <= at <= end:
        return _ONE
    gap = start - at if at < start else at - end
    return _ramp(Fraction(gap // _MICROSECOND, _MICROSECONDS_PER_SECOND), Fraction(tolerance_seconds))


def boolean_match(wanted: bool | None, candidate: bool | None) -> Fraction:
    """1 when the candidate's value is the wanted one; with nothing wanted, 1 when the candidate's value is true. An unknown candidate value scores 0."""
    if candidate is None:
        return _ZERO
    if wanted is None:
        return _ONE if candidate else _ZERO
    return _ONE if wanted == candidate else _ZERO


def enum_equality(wanted: str | None, candidate: str | None) -> Fraction:
    """1 when a value was wanted and the candidate has exactly it (case matters); 0 for nothing wanted, an empty wanted value, an unknown candidate or any other value."""
    if not wanted or candidate is None:
        return _ZERO
    return _ONE if wanted == candidate else _ZERO
