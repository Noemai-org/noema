"""Ranking configuration: the declared features, the margin, the floor and the limits, read from pack data, never from code.

A pack declares the features it ranks candidates by (pack.v3 `understanding.ranking.features`): each has an id of the pack's choosing, a kind
(tolerance, exact, alias, temporal or categorical), the candidate field it reads and a weight. The kinds are universal; the ids, the fields and
the units are the pack's. Numbers are read as exact fractions from strings ("0.35", "7/20") or integers; a JSON float is refused, because a
float would make the same file mean different things on different machines (INV-21). Nothing is defaulted. The values live in the pack, and
only a benchmark run plus a founder decision changes them (AGENT-16).
"""

import hashlib
import json
import re
from collections.abc import Mapping
from dataclasses import dataclass
from decimal import Decimal
from fractions import Fraction
from typing import Any

from noema_model.platform.config import ConfigError, reject_unknown, require_int, require_mapping, require_str

_NUMBER = re.compile(r"^(?:[0-9]{1,18}(?:\.[0-9]{1,18})?|[0-9]{1,18}/[1-9][0-9]{0,17})$")


def exact_number(value: Any, where: str) -> Fraction:
    """A non-negative decimal or fraction as a string, or a non-negative integer. Never a float."""
    if isinstance(value, int) and not isinstance(value, bool) and value >= 0:
        return Fraction(value)
    if not isinstance(value, str) or not _NUMBER.match(value):
        raise ConfigError(f"{where}: write the number as a string such as \"0.35\" or \"7/20\", or as an integer")
    return Fraction(value) if "/" in value else Fraction(Decimal(value))


KINDS = frozenset({"tolerance", "exact", "alias", "temporal", "categorical"})  # the universal feature kinds of pack.v3
_ONE_ONLY = ("tolerance", "temporal", "alias", "categorical")  # a kind that reads one target value, so a pack declares it once
_ID = re.compile(r"^[a-z][a-z0-9_]{0,31}$")
_KEY = re.compile(r"^[a-z][a-z0-9_]{0,63}$")
_MEMBERS = frozenset({"id", "kind", "field", "weight", "tolerance_ratio", "tolerance_seconds", "unit_field"})


@dataclass(frozen=True, slots=True)
class Feature:
    id: str
    kind: str
    field: str
    weight: Fraction
    tolerance_ratio: Fraction | None = None
    tolerance_seconds: int | None = None
    unit_field: str | None = None


def _feature(raw: Any, index: int) -> Feature:
    where = f"ranking.features[{index}]"
    src = require_mapping(raw, where)
    reject_unknown(src, _MEMBERS, where)
    fid, kind, fld = require_str(src, "id", where), require_str(src, "kind", where), require_str(src, "field", where)
    if not _ID.fullmatch(fid) or not _KEY.fullmatch(fld):
        raise ConfigError(f"{where}: the id and the field are lower-case keys")
    if kind not in KINDS:
        raise ConfigError(f"{where}.kind: one of {sorted(KINDS)}")
    weight = exact_number(src.get("weight"), f"{where}.weight")
    ratio = exact_number(src["tolerance_ratio"], f"{where}.tolerance_ratio") if "tolerance_ratio" in src else None
    seconds = require_int(src, "tolerance_seconds", where, minimum=0) if "tolerance_seconds" in src else None
    unit_field = require_str(src, "unit_field", where) if "unit_field" in src else None
    if (kind == "tolerance") != (ratio is not None) or (kind == "temporal") != (seconds is not None) or (unit_field is not None and kind != "tolerance"):
        raise ConfigError(f"{where}: a tolerance feature carries tolerance_ratio (and may carry unit_field), a temporal one tolerance_seconds, and no other kind carries either")
    if ratio is not None and not 0 <= ratio <= 1:
        raise ConfigError(f"{where}.tolerance_ratio: lies in [0, 1]")
    if unit_field is not None and not _KEY.fullmatch(unit_field):
        raise ConfigError(f"{where}.unit_field: a lower-case key")
    return Feature(fid, kind, fld, weight, ratio, seconds, unit_field)


@dataclass(frozen=True, slots=True)
class RankingConfig:
    features: tuple[Feature, ...]
    auto_resolve_margin: Fraction
    absolute_floor: Fraction
    max_candidates_before_escalate: int
    max_raw_candidates: int
    digest: str

    @property
    def weights(self) -> Mapping[str, Fraction]:
        return {f.id: f.weight for f in self.features}

    def feature(self, feature_id: str) -> Feature:
        for f in self.features:
            if f.id == feature_id:
                return f
        raise KeyError(feature_id)

    def feature_of_kind(self, kind: str) -> Feature | None:
        """The one feature of a kind that reads a single target value, or None when the pack declares none."""
        return next((f for f in self.features if f.kind == kind), None)

    @property
    def amount_tolerance_ratio(self) -> Fraction:
        """The tolerance of the pack's tolerance feature as a share of the wanted magnitude; 0 when the pack declares none."""
        f = self.feature_of_kind("tolerance")
        return f.tolerance_ratio if f is not None and f.tolerance_ratio is not None else Fraction(0)

    @property
    def time_tolerance_seconds(self) -> int:
        """How far outside the wanted window a candidate may be and still score above 0, in seconds; 0 when the pack declares no temporal feature."""
        f = self.feature_of_kind("temporal")
        return f.tolerance_seconds if f is not None and f.tolerance_seconds is not None else 0

    @classmethod
    def from_mapping(cls, raw: Any) -> "RankingConfig":
        src = require_mapping(raw, "ranking")
        reject_unknown(src, frozenset({"features", "auto_resolve_margin", "absolute_floor", "max_candidates_before_escalate", "max_raw_candidates"}), "ranking")
        rows = src.get("features")
        if not isinstance(rows, list) or not 1 <= len(rows) <= 16:
            raise ConfigError("ranking.features: a list of 1 to 16 declared features")
        features = tuple(_feature(row, i) for i, row in enumerate(rows))
        if len({f.id for f in features}) != len(features):
            raise ConfigError("ranking.features: a feature id is declared twice")
        for kind in _ONE_ONLY:
            if sum(1 for f in features if f.kind == kind) > 1:
                raise ConfigError(f"ranking.features: at most one {kind} feature (it reads one target value)")
        if any(f.weight < 0 for f in features) or sum((f.weight for f in features), Fraction(0)) != 1:
            raise ConfigError("ranking.features: each weight is at least 0 and together they are exactly 1")
        margin = exact_number(src.get("auto_resolve_margin"), "ranking.auto_resolve_margin")
        floor = exact_number(src.get("absolute_floor"), "ranking.absolute_floor")
        if not (0 <= margin <= 1 and 0 <= floor <= 1):
            raise ConfigError("ranking: margin and floor lie in [0, 1]")
        max_above = require_int(src, "max_candidates_before_escalate", "ranking", minimum=1)
        max_raw = require_int(src, "max_raw_candidates", "ranking", minimum=1)
        body = {
            "features": [
                [f.id, f.kind, f.field, _text(f.weight), None if f.tolerance_ratio is None else _text(f.tolerance_ratio), f.tolerance_seconds, f.unit_field] for f in features
            ],
            "margin": _text(margin),
            "floor": _text(floor),
            "max_above_floor": max_above,
            "max_raw": max_raw,
        }
        digest = hashlib.sha256(json.dumps(body, sort_keys=True, separators=(",", ":")).encode()).hexdigest()
        return cls(features, margin, floor, max_above, max_raw, digest)


def _text(value: Fraction) -> str:
    return f"{value.numerator}/{value.denominator}"
