"""A1064, A1070 (D4), A1074 (D8), PCK-07 · E; REQ-INT-003; INV-14, INV-21: the model service reads a pack's slot schema, not a fixed set of names. A minimal synthetic pack with
neutral names and more than one slot of a lexicon type is normalised, assembled and searched by the same code that serves the fin pack. All data is SYNTHETIC.
"""

import json
from datetime import UTC, datetime, timedelta
from typing import Any

from noema_model.understanding.compiler.assemble import Identifiers, assemble
from noema_model.understanding.compiler.lexicon import Lexicon, Normaliser
from noema_model.understanding.pipeline import (
    AmountFilter,
    MentionProposal,
    NodeCatalogue,
    NormalisedSlots,
    Outcome,
    PartyReading,
    PipelineResult,
    Proposal,
    QuantityReading,
    WindowReading,
    build_query,
)
from tests.support_pipeline import make_input, pipeline_config

SEED = "[synthetic seed]"
# SYNTHETIC (D8): a minimal neutral lexicon, enough to read a quantity, two time phrases and one direction word.
RAW: dict[str, Any] = {
    "lexicon_id": "syn.lex.en", "version": "1.0.0", "mark": SEED, "note": "SYNTHETIC test data", "utc_offset_minutes": 0,
    "currency": {"code": "ZZZ", "minor_per_major": 100, "words": ["zed"], "mark": SEED},
    "multipliers": [{"word": "k", "value": 1000, "mark": SEED}],
    "relative_times": [
        {"phrase": "this morning", "day_offset": 0, "from": "05:00", "to": "12:00", "mark": SEED},
        {"phrase": "yesterday", "day_offset": -1, "from": "00:00", "to": "24:00", "mark": SEED},
    ],
    "directions": [{"word": "sent", "value": "OUTGOING", "mark": SEED}],
    "numerals": [{"word": "one", "value": 1, "mark": SEED}],
    "joiners": [{"word": "and", "mark": SEED}],
    "uncertain_words": [{"word": "about", "mark": SEED}],
}
NOW = datetime(2026, 11, 14, 10, 0, tzinfo=UTC)
NODE = "syn.work.report"
PACK: dict[str, Any] = {
    "intent_nodes": [
        {"node_id": NODE, "display_name": "Report an item", "slots": [
            {"name": "first_size", "type": "Quantity", "required": False},
            {"name": "second_size", "type": "Quantity", "required": False},
            {"name": "opened", "type": "TimeRef", "required": False},
            {"name": "closed", "type": "TimeRef", "required": False},
            {"name": "contact", "type": "Party", "required": False},
            {"name": "subject", "type": "Resource", "required": True, "resolution": "candidate_search", "resource_kind": "syn.item"},
        ]},
        {"node_id": "syn.meta.out_of_scope", "display_name": "Something else", "slots": []},
    ],
}
CATALOGUE = NodeCatalogue.from_pack(PACK, out_of_scope_node="syn.meta.out_of_scope")


def lexicon() -> Lexicon:
    return Lexicon.from_mapping(RAW)


def mention(surface: str) -> MentionProposal:
    return MentionProposal(present=True, surface_form=surface, proposed_value="x", confidence=0.9)


def proposal(**mentions: MentionProposal) -> Proposal:
    return Proposal(intent_node=NODE, reference_slots={}, mentions=mentions, ambiguity_flags=(), locale="en-NG", code_switching=False, probabilities={})


def read(text: str, **mentions: MentionProposal) -> NormalisedSlots:
    return Normaliser(lexicon(), NOW, CATALOGUE).normalise(make_input(text), proposal(**mentions))


def test_every_slot_of_a_lexicon_type_is_read_from_its_own_mention_under_its_own_name() -> None:
    got = read("20k zed then 5k zed, from yesterday until this morning, sent to Ada", first_size=mention("20k zed"), second_size=mention("5k zed"), opened=mention("yesterday"),
              closed=mention("this morning"), contact=mention("Ada"))
    assert list(got.slots) == ["first_size", "second_size", "opened", "closed", "contact"]  # the node's own slot order
    assert got.slots["first_size"] == QuantityReading(2_000_000, "ZZZ", False)
    assert got.slots["second_size"] == QuantityReading(500_000, "ZZZ", False)
    assert isinstance(got.slots["opened"], WindowReading) and isinstance(got.slots["closed"], WindowReading) and got.slots["opened"] != got.slots["closed"]
    assert got.slots["contact"] == PartyReading("Ada")


def test_a_mention_the_customers_words_do_not_hold_is_unread_under_any_slot_name() -> None:
    got = read("nothing here", first_size=mention("20k zed"), contact=mention("Ada"))
    assert got.slots == {}


def test_the_fin_slot_names_mean_nothing_to_the_reader_of_another_pack() -> None:
    assert read("20k zed to Ada", amount=mention("20k zed"), counterparty=mention("Ada")).slots == {}  # the names come from the pack's node, never from code


def result_of(normalised: NormalisedSlots) -> PipelineResult:
    return PipelineResult(Outcome.PROPOSED, proposal(first_size=mention("20k zed"), second_size=mention("5k zed"), opened=mention("yesterday"), closed=mention("this morning"), contact=mention("Ada")),
                          normalised, (), (), None, None, {}, ())


def test_the_assembler_takes_any_number_of_pack_declared_slots_of_one_type() -> None:
    got = read("20k zed then 5k zed, from yesterday until this morning, sent to Ada", first_size=mention("20k zed"), second_size=mention("5k zed"), opened=mention("yesterday"),
              closed=mention("this morning"), contact=mention("Ada"))
    canonical = {"text": "20k zed then 5k zed, from yesterday until this morning, sent to Ada", "tenant_id": "ten_test", "correlation_id": "corr_test", "principal_ref": "usr_test", "session_id": "ses_test",
                 "mode": "MODE_1", "channel": "text"}
    doc = json.loads(assemble(canonical, result_of(got), CATALOGUE, "syn@1.0.0", Identifiers("int_01J9X3A1B2", 1, None, "2026-11-14T10:00:00Z", "unset")))
    slots = doc["slots"]
    assert slots["first_size"]["value"] == 2_000_000 and slots["second_size"]["value"] == 500_000 and slots["first_size"]["unit"] == "ZZZ"
    assert slots["opened"]["window"] != slots["closed"]["window"] and slots["opened"]["status"] == slots["closed"]["status"] == "RESOLVED"
    assert slots["contact"]["surface_form"] == "Ada"


def test_the_candidate_query_is_a_filter_map_keyed_by_the_pack_slot_names() -> None:
    got = NormalisedSlots({"first_size": QuantityReading(2_000_000, "ZZZ", False), "closed": WindowReading(NOW, NOW + timedelta(hours=1)), "contact": PartyReading("Ada")}, None)
    query = build_query(make_input(), got, "syn.item", pipeline_config())
    assert query.filters["first_size"] == AmountFilter(2_000_000, 2_000_000, "ZZZ") and set(query.filters) == {"first_size", "closed", "contact"}
    assert query.amount_range == (2_000_000, 2_000_000) and query.currency == "ZZZ" and query.counterparty_surface == "Ada"  # the contract's members: the first filter of each kind
