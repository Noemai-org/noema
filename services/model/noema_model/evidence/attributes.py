"""The candidate attribute table of a loaded pack, and the typed values the pack-driven client sends and receives (N17, ruling A905; INV-14, AGENT-04).

The table says, for one pack, which attribute keys exist, what type each value has, how a caller may filter on it and which values an attribute may take, and which feature
ids a candidate may be scored on. The client holds none of this in code: a filter or an answer that the table does not describe is refused. The member of the pack that
carries the table is a later pack.v2 slice (plan revision 3 section 5.4, A909); until then the table is passed in as data and read strictly here.
"""

import re
from collections.abc import Mapping
from dataclasses import dataclass
from datetime import datetime
from typing import Any

from noema_model.platform.config import (
    ConfigError,
    reject_unknown,
    require_mapping,
    require_str,
)

KEY = re.compile(r"^[a-z][a-z0-9_]{0,63}$")  # AttributeKey of candidates-request.v2 and Key of candidates-response.v3; a test compares both
TOKEN = re.compile(r"^[A-Z][A-Z0-9_]{0,63}$")  # a token of a pack value set (EqualsFilter of candidates-request.v2)
VALUE_TYPES = frozenset({"STRING", "INTEGER", "BOOLEAN"})  # Attribute.value_type of candidates-response.v3
FILTER_KINDS = frozenset({"RANGE", "WINDOW", "TEXT", "EQUALS"})  # the four filters of candidates-request.v2
MAX_ATTRIBUTES = 16  # maxItems of Candidate.attributes
MAX_FEATURES = 16  # maxProperties of Candidate.feature_scores

_FILTER_TYPE = {"RANGE": "INTEGER", "TEXT": "STRING", "EQUALS": "STRING"}  # the value type a filter kind needs; a window needs none


@dataclass(frozen=True, slots=True)
class AttributeSpec:
    key: str
    value_type: str
    filter_kind: str | None
    values: frozenset[str]


@dataclass(frozen=True, slots=True)
class CandidateAttributes:
    attributes: Mapping[str, AttributeSpec]
    features: frozenset[str]

    @classmethod
    def from_mapping(cls, raw: Any) -> "CandidateAttributes":
        src = require_mapping(raw, "candidates")
        reject_unknown(src, frozenset({"attributes", "features"}), "candidates")
        rows, feature_ids = src.get("attributes"), src.get("features")
        if not isinstance(rows, list) or not 1 <= len(rows) <= MAX_ATTRIBUTES:
            raise ConfigError(f"candidates.attributes: a list of 1 to {MAX_ATTRIBUTES} attributes")
        if not isinstance(feature_ids, list) or len(feature_ids) > MAX_FEATURES:
            raise ConfigError(f"candidates.features: a list of at most {MAX_FEATURES} feature ids")
        specs: dict[str, AttributeSpec] = {}
        for index, row in enumerate(rows):
            spec = _spec(row, f"candidates.attributes[{index}]")
            if spec.key in specs:
                raise ConfigError(f"candidates.attributes[{index}]: the key {spec.key} is declared twice")
            specs[spec.key] = spec
        for fid in feature_ids:
            if not isinstance(fid, str) or not KEY.fullmatch(fid):
                raise ConfigError("candidates.features: a feature id is a lower-case key")
        if len(set(feature_ids)) != len(feature_ids):
            raise ConfigError("candidates.features: a feature id is declared twice")
        return cls(specs, frozenset(feature_ids))


def _spec(raw: Any, where: str) -> AttributeSpec:
    src = require_mapping(raw, where)
    reject_unknown(src, frozenset({"key", "value_type", "filter", "values", "source_role"}), where)  # source_role (A1108) is for the core's source reader; this client does not read it
    key, value_type = require_str(src, "key", where), require_str(src, "value_type", where)
    if not KEY.fullmatch(key):
        raise ConfigError(f"{where}.key: a lower-case key")
    if value_type not in VALUE_TYPES:
        raise ConfigError(f"{where}.value_type: one of {sorted(VALUE_TYPES)}")
    kind = src.get("filter")
    if kind is not None and kind not in FILTER_KINDS:
        raise ConfigError(f"{where}.filter: one of {sorted(FILTER_KINDS)}")
    if kind in _FILTER_TYPE and _FILTER_TYPE[kind] != value_type:
        raise ConfigError(f"{where}.filter: a {kind} filter is for a {_FILTER_TYPE[kind]} attribute")
    raw_values = src.get("values")
    if kind == "EQUALS":
        if not isinstance(raw_values, list) or not raw_values or not all(isinstance(v, str) and TOKEN.fullmatch(v) for v in raw_values) or len(set(raw_values)) != len(raw_values):
            raise ConfigError(f"{where}.values: an EQUALS filter needs the pack's value set, upper-case tokens without repeats")
        return AttributeSpec(key, value_type, kind, frozenset(raw_values))
    if raw_values is not None:
        raise ConfigError(f"{where}.values: only an EQUALS filter has a value set")
    return AttributeSpec(key, value_type, kind, frozenset())


@dataclass(frozen=True, slots=True)
class Range:
    low: int
    high: int
    unit: str | None = None


@dataclass(frozen=True, slots=True)
class Window:
    start: datetime
    end: datetime


@dataclass(frozen=True, slots=True)
class Text:
    text: str


@dataclass(frozen=True, slots=True)
class Equals:
    value: str


Filter = Range | Window | Text | Equals


@dataclass(frozen=True, slots=True)
class AttributeQuery:
    """The filters of REQ-CTX-006, keyed by pack attribute. The principal and tenant come from the authenticated session, never from text."""

    correlation_id: str
    principal_ref: str
    tenant_id: str
    resource_kind: str | None
    filters: Mapping[str, Filter]


@dataclass(frozen=True, slots=True)
class AttributeValue:
    value: str | int | bool
    unit: str | None


@dataclass(frozen=True, slots=True)
class PackCandidate:
    candidate_id: str
    resource_ref: str
    occurred_at: datetime
    attributes: Mapping[str, AttributeValue]
    feature_scores: Mapping[str, tuple[int, int]]
