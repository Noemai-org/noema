"""Candidate resolution reads only the pack's declarations (PCK-07; A1049, A1051; findings A6, A10, A11; INV-14, AGENT-04, REQ-AMB-003).

The ranking, the loader and the evidence client are shown on a pack that shares no name with the fintech pack: other candidate fields, other
feature ids, another unit. If any of them held a field name, a unit, a direction or a feature id in code, these tests would fail. All data is
SYNTHETIC.
"""

import copy
from datetime import UTC, datetime, timedelta
from fractions import Fraction
import json
from pathlib import Path
from typing import Any

import pytest

from noema_model.evidence.attributes import AttributeValue, CandidateAttributes, PackCandidate
from noema_model.evidence.client import attribute_query, build_request_v2, candidate_of
from noema_model.platform.config import ConfigError
from noema_model.understanding.pipeline.types import AmountFilter, CandidateQuery, PartyReading, WindowReading
from noema_model.understanding.resolution import Candidate, Context, PartyMatcher, RankingConfig, ResolutionState, Target, rank
from noema_model.understanding.resolution.ranking import alias_feature, categorical_feature, exact_feature, temporal_feature, tolerance_feature
from tests.support_candidates import matcher_file

F = Fraction
T0 = datetime(2026, 10, 21, 8, 0, tzinfo=UTC)
WINDOW = (T0 - timedelta(hours=1), T0 + timedelta(hours=1))
MATCHER = PartyMatcher.from_file(matcher_file())

# A pack that is not the fintech pack: seats on a flight-like resource, with its own field names, feature ids and unit.
OTHER_ATTRIBUTES: list[dict[str, Any]] = [
    {"key": "seats", "value_type": "INTEGER", "filter": "RANGE"},
    {"key": "unit_code", "value_type": "STRING", "filter": "EQUALS", "values": ["SEA", "ROW"]},
    {"key": "departs_at", "value_type": "STRING", "filter": "WINDOW"},
    {"key": "traveller", "value_type": "STRING", "filter": "TEXT"},
    {"key": "priority", "value_type": "BOOLEAN"},
    {"key": "cabin", "value_type": "STRING", "filter": "EQUALS", "values": ["FRONT", "BACK"]},
]
OTHER_FEATURES: list[dict[str, Any]] = [
    {"id": "how_many", "kind": "tolerance", "field": "seats", "weight": "0.4", "tolerance_ratio": "1/10", "unit_field": "unit_code"},
    {"id": "who", "kind": "alias", "field": "traveller", "weight": "0.2"},
    {"id": "when", "kind": "temporal", "field": "departs_at", "weight": "0.2", "tolerance_seconds": 3600},
    {"id": "flagged", "kind": "exact", "field": "priority", "weight": "0.1"},
    {"id": "where", "kind": "categorical", "field": "cabin", "weight": "0.1"},
]


def raw(**over: Any) -> dict[str, Any]:
    out: dict[str, Any] = {"features": copy.deepcopy(OTHER_FEATURES), "auto_resolve_margin": "0.35", "absolute_floor": "0.70", "max_candidates_before_escalate": 4, "max_raw_candidates": 20}
    out.update(over)
    return out


CONFIG = RankingConfig.from_mapping(raw())


def cand(cid: str, *, seats: int = 100, unit: str = "SEA", who: str = "Tunde Adeyemi", at: datetime = T0, priority: bool = True, cabin: str = "FRONT") -> Candidate:
    return Candidate(cid, f"res_{cid}", at, {"seats": seats, "unit_code": unit, "traveller": who, "priority": priority, "cabin": cabin})


TARGET = Target(100, "SEA", WINDOW, "Tunde", {"cabin": "FRONT"})
QUIET = Context(material_flag_present=False, key_slot_low_asr=False, phonetic=False)


def run(cands: tuple[Candidate, ...], target: Target = TARGET) -> Any:
    return rank(cands, target, QUIET, CONFIG, MATCHER, candidate_set_id="cs_x", candidate_set_version=1)


# --- the config is the declared features ---------------------------------------------------------------------------------------------

def test_the_config_holds_the_declared_features_and_derives_nothing_from_a_name() -> None:
    assert [f.id for f in CONFIG.features] == ["how_many", "who", "when", "flagged", "where"]
    assert CONFIG.weights == {"how_many": F(2, 5), "who": F(1, 5), "when": F(1, 5), "flagged": F(1, 10), "where": F(1, 10)}
    assert CONFIG.feature("how_many").tolerance_ratio == F(1, 10) and CONFIG.feature("when").tolerance_seconds == 3600
    alias, categorical = CONFIG.feature_of_kind("alias"), CONFIG.feature_of_kind("categorical")
    assert alias is not None and alias.field == "traveller" and categorical is not None and categorical.field == "cabin"


@pytest.mark.parametrize(
    "mutate",
    [
        lambda r: r["features"].pop(0),
        lambda r: r["features"][0].update(kind="other"),
        lambda r: r["features"][0].update(id="Bad Id"),
        lambda r: r["features"][1].update(id="how_many"),
        lambda r: r["features"][0].pop("tolerance_ratio"),
        lambda r: r["features"][2].pop("tolerance_seconds"),
        lambda r: r["features"][1].update(tolerance_seconds=5),
        lambda r: r["features"][3].update(unit_field="unit_code"),
        lambda r: r["features"].append({"id": "again", "kind": "temporal", "field": "departs_at", "weight": "0", "tolerance_seconds": 1}),
        lambda r: r.update(features=[]),
        lambda r: r.pop("features"),
        lambda r: r.update(weights={"x": "1"}),
    ],
)
def test_a_declaration_the_contract_refuses_fails_at_load(mutate: Any) -> None:
    broken = copy.deepcopy(raw())
    mutate(broken)
    with pytest.raises(ConfigError):
        RankingConfig.from_mapping(broken)


# --- each kind, on names the model has never seen ------------------------------------------------------------------------------------

def test_tolerance_scores_a_ramp_in_the_declared_unit_and_zero_for_another_unit() -> None:
    f = CONFIG.feature("how_many")
    assert tolerance_feature(f, TARGET, cand("a", seats=100)) == 1
    assert tolerance_feature(f, TARGET, cand("a", seats=105)) == F(1, 2)
    assert tolerance_feature(f, TARGET, cand("a", seats=110)) == 0
    assert tolerance_feature(f, TARGET, cand("a", unit="ROW")) == 0
    assert tolerance_feature(f, Target(None, None, WINDOW, None, {}), cand("a")) == 0


def test_a_tolerance_feature_with_no_unit_field_ignores_the_unit() -> None:
    declared = raw()
    declared["features"][0].pop("unit_field")
    f = RankingConfig.from_mapping(declared).feature("how_many")
    assert tolerance_feature(f, Target(100, None, None, None, {}), cand("a", unit="ROW")) == 1


def test_temporal_ramps_down_over_the_declared_tolerance() -> None:
    f = CONFIG.feature("when")
    assert temporal_feature(f, TARGET, cand("a", at=WINDOW[1])) == 1
    assert temporal_feature(f, TARGET, cand("a", at=WINDOW[1] + timedelta(minutes=30))) == F(1, 2)
    assert temporal_feature(f, TARGET, cand("a", at=WINDOW[1] + timedelta(hours=1))) == 0
    assert temporal_feature(f, Target(100, "SEA", None, None, {}), cand("a")) == 0


def test_exact_scores_one_only_for_a_true_boolean_field() -> None:
    f = CONFIG.feature("flagged")
    assert exact_feature(f, cand("a", priority=True)) == 1 and exact_feature(f, cand("a", priority=False)) == 0
    assert exact_feature(f, Candidate("a", "r", T0, {"seats": 1})) == 0


def test_categorical_scores_one_when_the_expected_value_for_that_field_is_the_candidates() -> None:
    f = CONFIG.feature("where")
    assert categorical_feature(f, TARGET, cand("a", cabin="FRONT")) == 1
    assert categorical_feature(f, TARGET, cand("a", cabin="BACK")) == 0
    assert categorical_feature(f, Target(100, "SEA", WINDOW, None, {}), cand("a")) == 0
    assert categorical_feature(f, Target(100, "SEA", WINDOW, None, {"other_field": "FRONT"}), cand("a")) == 0


def test_alias_is_the_party_matchers_score_of_the_declared_text_field() -> None:
    f = CONFIG.feature("who")
    assert alias_feature(f, TARGET, cand("a", who="Tunde Adeyemi"), MATCHER, phonetic=False) == MATCHER.score("Tunde", "Tunde Adeyemi", phonetic=False)
    assert alias_feature(f, Target(100, "SEA", WINDOW, None, {}), cand("a"), MATCHER, phonetic=False) == 0


def test_the_whole_ranking_on_another_pack_resolves_and_scores_by_the_declared_weights() -> None:
    best = run((cand("a"),))
    assert best.state is ResolutionState.AUTO_RESOLVED and best.top_score == 1 and set(best.ranked[0].features) == {"how_many", "who", "when", "flagged", "where"}
    worse = run((cand("a", seats=105, priority=False),)).ranked[0]
    assert worse.score == sum((CONFIG.weights[k] * v for k, v in worse.features.items()), F(0))
    assert worse.features["how_many"] == F(1, 2) and worse.features["flagged"] == 0


def test_the_hash_moves_with_a_field_a_feature_or_the_expectation() -> None:
    base = run((cand("a"),)).content_hash
    assert run((cand("a", cabin="BACK"),)).content_hash != base
    assert run((cand("a"),), Target(100, "SEA", WINDOW, "Tunde", {"cabin": "BACK"})).content_hash != base
    other = RankingConfig.from_mapping(raw(absolute_floor="0.71"))
    assert rank((cand("a"),), TARGET, QUIET, other, MATCHER, candidate_set_id="cs_x", candidate_set_version=1).content_hash != base


def test_a_candidate_needs_an_id_a_reference_an_aware_time_and_typed_fields() -> None:
    with pytest.raises(ValueError):
        Candidate("", "r", T0, {})
    with pytest.raises(ValueError):
        Candidate("a", "r", datetime(2026, 1, 1), {})
    with pytest.raises(ValueError):
        Candidate("a", "r", T0, {"seats": -1})
    with pytest.raises(ValueError):
        Target(None, None, (T0, T0 - timedelta(hours=1)), None, {})


# --- the evidence client speaks the pack's attribute table ---------------------------------------------------------------------------

ATTRIBUTES = CandidateAttributes.from_mapping({"attributes": OTHER_ATTRIBUTES, "features": [f["id"] for f in OTHER_FEATURES]})
QUERY = CandidateQuery("corr_abc123", "usr_abc123", "ten_abc123", "xx.thing",
                       {"how_many": AmountFilter(95, 105, "SEA"), "when": WindowReading(*WINDOW), "who": PartyReading("Tunde")})


def test_the_query_is_keyed_by_the_fields_the_declared_features_read() -> None:
    q = attribute_query(QUERY, CONFIG)
    assert set(q.filters) == {"seats", "departs_at", "traveller"}
    body = build_request_v2(q, ATTRIBUTES)
    assert body["filters"]["seats"] == {"kind": "RANGE", "min": 95, "max": 105, "unit": "SEA"}
    assert body["filters"]["departs_at"]["kind"] == "WINDOW" and body["filters"]["traveller"] == {"kind": "TEXT", "text": "Tunde"}


def test_a_pack_that_declares_no_party_feature_sends_no_party_filter() -> None:
    declared = raw()
    declared["features"] = [f for f in declared["features"] if f["kind"] != "alias"]
    declared["features"][0]["weight"] = "0.6"
    config = RankingConfig.from_mapping(declared)
    assert set(attribute_query(QUERY, config).filters) == {"seats", "departs_at"}


def test_a_pack_candidate_becomes_a_candidate_of_the_attributes_it_carries() -> None:
    pack = PackCandidate("cand_ab", "xx.thing:1", T0, {"seats": AttributeValue(100, "SEA"), "traveller": AttributeValue("Tunde A.", None), "priority": AttributeValue(True, None)}, {})
    got = candidate_of(pack)
    assert got == Candidate("cand_ab", "xx.thing:1", T0, {"seats": 100, "traveller": "Tunde A.", "priority": True})


# --- no field, unit, direction or feature id in the code ------------------------------------------------------------------------------

_GENERIC = (
    "noema_model/understanding/resolution/config.py",
    "noema_model/understanding/resolution/ranking.py",
    "noema_model/understanding/resolution/types.py",
    "noema_model/understanding/resolution/matcher.py",
    "noema_model/evidence/attributes.py",
)
# The words of the neutrality guard (read from its own configuration, so they are listed once) and the test pack's field names.
_GUARD_TERMS = json.loads((Path(__file__).resolve().parents[3] / "tools" / "ci" / "neutrality_guard.json").read_text(encoding="utf-8"))["terms"]
_BANNED = (*(term.lower() for term in _GUARD_TERMS), "outgoing", "incoming", "amount_minor", "account_last4", "counterparty", "recipient", "currency", "type_direction")


@pytest.mark.parametrize("path", _GENERIC)
def test_the_generic_modules_hold_no_pack_name_in_code_or_comments(path: str) -> None:
    text = (Path(__file__).resolve().parents[1] / path).read_text(encoding="utf-8").lower()
    assert [w for w in _BANNED if w in text] == []
