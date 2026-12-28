"""Inputs and outputs of ranking. Plain frozen data: no behaviour, no I/O, no clock (D3).

A `Candidate` is the masked, principal-scoped row of REQ-CTX-006: its id, its resource reference, its time and the attribute values the pack
declares for it, keyed by the pack's own attribute keys. A `Target` is what the request described, in universal terms (a magnitude and its
unit, a time window, a party, and the value the intent expects of a candidate per attribute). Neither names a field of any pack (A1049).
"""

from collections.abc import Mapping
from dataclasses import dataclass, field
from datetime import datetime
from enum import StrEnum
from fractions import Fraction
from types import MappingProxyType

FieldValue = str | int | bool


class ResolutionState(StrEnum):
    """What the ranking found. A proposal for Trust, which decides: ranking never allows, clarifies or escalates."""

    NO_CANDIDATES = "NO_CANDIDATES"
    AUTO_RESOLVED = "AUTO_RESOLVED"
    AMBIGUOUS = "AMBIGUOUS"
    TOO_MANY_CANDIDATES = "TOO_MANY_CANDIDATES"


class Why(StrEnum):
    """Every rule that kept a top candidate from auto-resolving (all that apply are listed)."""

    TIE_AT_TOP = "TIE_AT_TOP"
    MARGIN_NOT_MET = "MARGIN_NOT_MET"
    BELOW_FLOOR = "BELOW_FLOOR"
    MATERIAL_FLAG = "MATERIAL_FLAG"
    LOW_ASR_CONFIDENCE = "LOW_ASR_CONFIDENCE"
    TOO_MANY_ABOVE_FLOOR = "TOO_MANY_ABOVE_FLOOR"


@dataclass(frozen=True, slots=True)
class Candidate:
    candidate_id: str
    resource_ref: str
    occurred_at: datetime
    fields: Mapping[str, FieldValue]
    scores: Mapping[str, Fraction] = field(default_factory=lambda: MappingProxyType({}))
    """Shares the evidence answer supplied per feature id. A name is matched in core and never leaves it (A676): for a feature with a share here, ranking uses the share."""

    def __post_init__(self) -> None:
        if not self.candidate_id or not self.resource_ref:
            raise ValueError("a candidate needs an id and a resource reference")
        if self.occurred_at.tzinfo is None or self.occurred_at.utcoffset() is None:
            raise ValueError("occurred_at must be timezone-aware")
        for key, value in self.fields.items():
            if not key or not isinstance(value, (str, int, bool)):
                raise ValueError("a candidate field holds a string, an integer or a boolean")
            if isinstance(value, int) and not isinstance(value, bool) and value < 0:
                raise ValueError("an integer field is a non-negative integer in the pack's unit")


@dataclass(frozen=True, slots=True)
class Target:
    """What the request described, after the deterministic lexicon: the values ranking compares candidates to."""

    magnitude: int | None
    unit: str | None
    window: tuple[datetime, datetime] | None
    party: str | None
    expected: Mapping[str, str] = field(default_factory=lambda: MappingProxyType({}))
    """The value the intent expects of a candidate, per candidate field (a categorical feature reads the one for its field). Absent: that feature scores 0."""

    def __post_init__(self) -> None:
        if self.window is not None:
            start, end = self.window
            if start.tzinfo is None or end.tzinfo is None or end < start:
                raise ValueError("window must be timezone-aware and ordered")
        if self.magnitude is not None and (isinstance(self.magnitude, bool) or self.magnitude < 0):
            raise ValueError("magnitude is a non-negative integer in the pack's unit")


@dataclass(frozen=True, slots=True)
class Context:
    """Facts from outside ranking that the auto-resolve rule needs (REQ-AMB-003, REQ-AMB-007)."""

    material_flag_present: bool
    key_slot_low_asr: bool
    phonetic: bool


@dataclass(frozen=True, slots=True)
class ScoredCandidate:
    candidate: Candidate
    features: Mapping[str, Fraction]
    score: Fraction


@dataclass(frozen=True, slots=True)
class Resolution:
    state: ResolutionState
    ranked: tuple[ScoredCandidate, ...]
    resolved_candidate_id: str | None
    top_score: Fraction
    second_score: Fraction
    margin: Fraction
    above_floor_count: int
    why_not: tuple[Why, ...]
    candidate_set_id: str
    candidate_set_version: int
    content_hash: str
