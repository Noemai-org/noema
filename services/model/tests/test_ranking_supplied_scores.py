"""A name is matched in core and never leaves it (A676): the ranking uses the share the core supplies for a feature, and carries it from the evidence answer (A1248; REQ-AMB-003, INV-14). All data is SYNTHETIC."""

from datetime import UTC, datetime, timedelta
from fractions import Fraction
from typing import Any

from noema_model.evidence.attributes import AttributeValue, PackCandidate
from noema_model.evidence.client import candidate_of
from noema_model.understanding.resolution import Candidate, Context, PartyMatcher, RankingConfig, ResolutionState, Target, rank
from tests.support_candidates import matcher_file
from tests.test_ranking_declared import CONFIG, MATCHER, T0, WINDOW, cand

F = Fraction


def test_the_answers_feature_scores_reach_the_candidate_the_ranking_reads() -> None:
    pc = PackCandidate("cand_a1", "res.item:A1", T0, {"seats": AttributeValue(100, "SEA")}, {"who": (3, 4)})
    assert candidate_of(pc).scores == {"who": F(3, 4)}


def test_a_party_share_supplied_by_core_is_the_alias_features_score() -> None:
    nameless = Candidate("cand_a1", "res_a1", T0, {"seats": 100, "unit_code": "SEA", "priority": False, "cabin": "FRONT"}, {"who": F(1)})
    target = Target(100, "SEA", WINDOW, "Tunde", {"cabin": "FRONT"})
    res = rank((nameless,), target, Context(material_flag_present=False, key_slot_low_asr=False, phonetic=False), CONFIG, MATCHER, candidate_set_id="set", candidate_set_version=1)
    assert res.ranked[0].features["who"] == F(1)


def test_without_a_supplied_share_a_missing_name_still_scores_zero() -> None:
    nameless = cand("a1")
    nameless = Candidate(nameless.candidate_id, nameless.resource_ref, nameless.occurred_at, {k: v for k, v in nameless.fields.items() if k != "traveller"})
    target = Target(100, "SEA", WINDOW, "Tunde", {"cabin": "FRONT"})
    res = rank((nameless,), target, Context(material_flag_present=False, key_slot_low_asr=False, phonetic=False), CONFIG, MATCHER, candidate_set_id="set", candidate_set_version=1)
    assert res.ranked[0].features["who"] == F(0)
