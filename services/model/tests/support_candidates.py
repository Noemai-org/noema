"""Test-side construction of candidates, targets and a ranking declared as pack data (PCK-07, A1049, A1051).

The model service holds no candidate field, feature or unit in code: they are the pack's. These helpers are the test's own pack: a
set of candidate fields and five declared features in the shape of `understanding.ranking` of pack.v3. The values are the adopted
test values of PERD REQ-AMB-003 (weights, ratio, tolerance, floor); production reads them from the pack.
"""

import copy
import json
from collections.abc import Mapping
from datetime import datetime
from pathlib import Path
from typing import Any

from noema_model.understanding.resolution import Candidate, Target

ROOT = Path(__file__).resolve().parents[3]

# The test pack's declared features: id, kind, the candidate field each reads and its weight.
FEATURES: list[dict[str, Any]] = [
    {"id": "amount", "kind": "tolerance", "field": "amount_minor", "weight": "0.35", "tolerance_ratio": "0.01", "unit_field": "currency"},
    {"id": "recipient", "kind": "alias", "field": "counterparty", "weight": "0.25"},
    {"id": "temporal", "kind": "temporal", "field": "occurred_at", "weight": "0.20", "tolerance_seconds": 7200},
    {"id": "relationship", "kind": "exact", "field": "known_party", "weight": "0.10"},
    {"id": "type_direction", "kind": "categorical", "field": "direction", "weight": "0.10"},
]
CANDIDATE_FEATURES: list[dict[str, Any]] = [
    {"key": "amount_minor", "value_type": "INTEGER", "filter": "RANGE"},
    {"key": "currency", "value_type": "STRING", "filter": "EQUALS", "values": ["NGN"]},
    {"key": "occurred_at", "value_type": "STRING", "filter": "WINDOW"},
    {"key": "counterparty", "value_type": "STRING", "filter": "TEXT"},
    {"key": "account_last4", "value_type": "STRING"},
    {"key": "known_party", "value_type": "BOOLEAN"},
    {"key": "direction", "value_type": "STRING", "filter": "EQUALS", "values": ["OUTGOING", "INCOMING"]},
]


def ranking_raw(**over: Any) -> dict[str, Any]:
    """The mapping RankingConfig reads: the declared features and the thresholds of the adopted test values."""
    raw: dict[str, Any] = {
        "features": copy.deepcopy(FEATURES), "auto_resolve_margin": "0.35", "absolute_floor": "0.70",
        "max_candidates_before_escalate": 4, "max_raw_candidates": 20,
    }
    raw.update(over)
    return raw


def fin_candidate(candidate_id: str, resource_ref: str, amount_minor: int, currency: str, occurred_at: datetime, party: str, last4: str,
                  direction: str, known: bool | None) -> Candidate:
    """A candidate of the test pack's fields. `known` None leaves the field out, as an answer without it does."""
    fields: dict[str, str | int | bool] = {"amount_minor": amount_minor, "currency": currency, "counterparty": party, "account_last4": last4, "direction": direction}
    if known is not None:
        fields["known_party"] = known
    return Candidate(candidate_id, resource_ref, occurred_at, fields)


def fin_target(amount_minor: int | None, currency: str | None, window: tuple[datetime, datetime] | None, party: str | None,
               direction: str | None) -> Target:
    expected: Mapping[str, str] = {} if direction is None else {"direction": direction}
    return Target(amount_minor, currency, window, party, expected)


def as_v3(pack: Mapping[str, Any]) -> dict[str, Any]:
    """The loaded fintech pack as pack.v3 data. A pack already at 3.x is returned as it is; an earlier one is rewritten the way the pack
    move does it (ranking as declared features, the node's matcher as `party_matcher`, the candidate fields), so these tests do not depend
    on which of the two the repository holds at this commit."""
    out = copy.deepcopy(dict(pack))
    if str(out.get("schema_version", "")).startswith("3."):
        return out
    out["schema_version"] = "3.0"
    out["candidate_features"] = copy.deepcopy(CANDIDATE_FEATURES)
    ranking = out["understanding"]["ranking"]
    out["understanding"]["ranking"] = {"features": copy.deepcopy(FEATURES), "absolute_floor": ranking["absolute_floor"], "max_raw_candidates": ranking["max_raw_candidates"]}
    for node in out["intent_nodes"]:
        dis = node.get("disambiguation")
        if isinstance(dis, dict) and "matcher_ref" in dis:
            direction = dis.pop("expected_direction", None)
            party: dict[str, Any] = {"matcher_ref": dis.pop("matcher_ref")}
            if direction is not None:
                party["expected_values"] = {"direction": direction}
            dis["party_matcher"] = party
    return out


def matcher_file() -> Path:
    """The party matcher's data file of the fintech pack, whichever of its two names the repository holds at this commit."""
    base = ROOT / "packs" / "fintech" / "lexicons"
    return next(p for p in (base / "party_matcher.json", base / "recipient_matcher.json") if p.is_file())


def load_pack() -> dict[str, Any]:
    return as_v3(json.loads((ROOT / "packs" / "fintech_v1.json").read_text(encoding="utf-8")))
