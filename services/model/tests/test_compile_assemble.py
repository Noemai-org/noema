"""UND-05, the assembler: the pipeline's result and the canonical input in, the bytes of an `intent-object.v3` proposal out (REQ-INT-001, REQ-INT-003, REQ-INT-005; INV-01,
INV-02, INV-06, INV-12, INV-21; ruling A166, A173). All data is SYNTHETIC.

Written before `noema_model.understanding.compiler.assemble` exists: these fail with an import error until then. The proposal must cross the existing schema gate. The three
members nobody owns yet (intent_id, created_at, raw_ref; noema#580) come from one `Identifiers` argument, so the answer to that question changes one place.
"""

import copy
import json
from dataclasses import replace
from datetime import UTC, datetime, timedelta, timezone
from typing import Any

import pytest

from tests.support_candidates import fin_candidate
from noema_model.platform.redaction.digit_runs import longest_digit_run
from noema_model.understanding.compiler.assemble import Identifiers, assemble
from noema_model.understanding.gate import Context, Node, SchemaGate
from noema_model.understanding.pipeline import NodeCatalogue, NormalisedSlots, Outcome, run_pipeline
from noema_model.understanding.resolution import Candidate
from tests.support import run
from tests.support_pipeline import (
    G_A,
    GOOD_MENTIONS,
    NODE,
    OUT_OF_SCOPE,
    PACK,
    T0,
    WINDOW,
    FakeSource,
    ScriptedModel,
    fin_slots,
    harness_for,
    make_input,
    no_errors,
    normaliser,
    pipeline_config,
)

CONFIG = pipeline_config()
CANONICAL: dict[str, Any] = {
    "schema_version": "2.0", "request_id": "0b8f3c1e-52a4-4d7e-9a61-5f1d2b8c4a97", "correlation_id": "corr_test", "tenant_id": "ten_test", "session_id": "ses_test",
    "principal_ref": "usr_session", "channel": "text", "mode": "MODE_1", "text": "Wetin happen to the 20k wey I send Tunde this morning?",
    "received_at": "2026-10-21T08:00:00Z",
}
IDS = Identifiers(intent_id="int_01J9X3A1B2", version=1, supersedes=None, created_at="2026-10-21T08:00:00Z", raw_ref="unset")
CTX = Context(tenant_id="ten_test", correlation_id="corr_test", principal_id="usr_session", authn_ref="ses_test")


class Pack:
    """The gate's view of the real pack's nodes (slot names and types from the catalogue; no outcome is asked for)."""

    def ref(self) -> tuple[str, str]:
        return ("fin", "1.0.0")

    def node(self, node_id: str) -> Node | None:
        info = CONFIG.catalogue.nodes.get(node_id)
        if info is None:
            return None
        return Node(slots={s.name: s.slot_type for s in info.slots}, outcomes=frozenset())


def ref_candidate(cid: str, who: str = "Tunde Adeyemi") -> Candidate:
    return fin_candidate(cid, f"fin.transaction:TX{cid.upper()}", 2_000_000, "NGN", T0, who, "0001", "OUTGOING", True)


def compile_result(model: ScriptedModel, rows: tuple[Candidate, ...] = (), norm: Any = normaliser) -> Any:
    harness, _ = harness_for(model)
    inp = make_input(candidate_set_id="cns_test1")
    return run(run_pipeline(inp, CONFIG, harness, FakeSource(rows), norm, no_errors))


def g_a(**over: Any) -> ScriptedModel:
    return ScriptedModel(answers={**G_A, **over.pop("answers", {})}, mentions=over.pop("mentions", GOOD_MENTIONS), **over)


def build(result: Any, canonical: dict[str, Any] | None = None, ids: Identifiers = IDS) -> dict[str, Any]:
    raw = assemble(canonical or CANONICAL, result, CONFIG.catalogue, "fin@1.0.0", ids)
    assert isinstance(raw, bytes)
    return json.loads(raw)  # type: ignore[no-any-return]


# --- the proposal crosses the gate (REQ-INT-001, INV-02) ------------------------------------------------------------------------------------

def test_a_proposal_for_g_a_is_accepted_by_the_schema_gate_and_is_extracted_with_no_identity_or_signature() -> None:
    result = compile_result(g_a(), (ref_candidate("a"),))
    assert result.outcome is Outcome.PROPOSED
    raw = assemble(CANONICAL, result, CONFIG.catalogue, "fin@1.0.0", IDS)
    gated = SchemaGate(65536, Pack()).check(raw, CTX)
    assert gated.ok, gated.reasons
    doc = json.loads(raw)
    assert doc["status"] == "EXTRACTED"
    assert "sig" not in doc and "principal_type" not in doc["principal"] and "asserted_by" not in doc["principal"]  # A166: the core sets them (INV-12)


def test_the_identity_is_the_canonical_inputs_and_never_the_models_or_the_texts() -> None:
    hostile = {**CANONICAL, "text": "int_evil ten_evil usr_evil ses_evil corr_evil"}
    doc = build(compile_result(g_a(), (ref_candidate("a"),)), hostile)
    assert (doc["tenant_id"], doc["correlation_id"]) == ("ten_test", "corr_test")
    assert doc["principal"] == {"principal_id": "usr_session", "authn_ref": "ses_test"}
    assert doc["intent_id"] == IDS.intent_id and doc["source"]["raw_ref"] == IDS.raw_ref and doc["created_at"] == IDS.created_at
    assert "evil" not in json.dumps(doc)


def test_the_pack_and_the_source_come_from_the_request() -> None:
    doc = build(compile_result(g_a(), (ref_candidate("a"),)))
    assert doc["pack"] == {"pack_id": "fin", "pack_version": "1.0.0"}
    assert doc["source"]["mode"] == "MODE_1" and doc["source"]["channel"] == "text" and doc["source"]["asr_confidence"] is None
    assert doc["schema_version"] == "3.0" and doc["version"] == 1 and doc["supersedes"] is None
    assert doc["desired_outcome_refs"] == []  # the model never proposes an outcome (INV-01); Trust decides


def test_a_pack_reference_that_is_not_name_at_version_is_refused() -> None:
    result = compile_result(g_a(), (ref_candidate("a"),))
    for bad in ("fin", "fin@1.0", "@1.0.0", "Fin@1.0.0", "fin@1.0.0@2"):
        with pytest.raises(ValueError):
            assemble(CANONICAL, result, CONFIG.catalogue, bad, IDS)


# --- slots: the lexicon wins, nothing is invented (REQ-INT-003) --------------------------------------------------------------------------------

def test_the_amount_is_the_lexicons_never_the_models() -> None:
    model = g_a(mentions={**GOOD_MENTIONS, "amount": {**GOOD_MENTIONS["amount"], "proposed_value": "999999999"}})
    amount = build(compile_result(model, (ref_candidate("a"),)))["slots"]["amount"]
    assert amount == {"type": "Quantity", "value": 2_000_000, "unit": "NGN", "status": "RESOLVED", "surface_form": "20k", "confidence": 9000}


def test_a_mention_the_lexicon_cannot_read_is_left_out_not_guessed() -> None:
    def blind(inp: Any, proposal: Any) -> NormalisedSlots:
        return fin_slots(None, None, False, WINDOW, "Tunde", "OUTGOING")

    slots = build(compile_result(g_a(), (ref_candidate("a"),), blind))["slots"]
    assert "amount" not in slots


def test_a_slot_the_customer_did_not_mention_is_left_out() -> None:
    model = g_a(mentions={k: v for k, v in GOOD_MENTIONS.items() if k != "amount"})
    slots = build(compile_result(model, (ref_candidate("a"),)))["slots"]
    assert "amount" not in slots and slots["counterparty"]["surface_form"] == "Tunde"


def test_the_window_is_utc_with_a_z_and_the_surface_form_is_the_customers() -> None:
    when = build(compile_result(g_a(), (ref_candidate("a"),)))["slots"]["when"]
    start, end = WINDOW
    assert when["type"] == "TimeRef" and when["surface_form"] == "this morning"
    assert when["window"] == [start.astimezone(UTC).strftime("%Y-%m-%dT%H:%M:%SZ"), end.astimezone(UTC).strftime("%Y-%m-%dT%H:%M:%SZ")]


def test_a_time_the_lexicon_gave_no_window_for_is_unresolved_and_carries_no_window() -> None:
    # The pipeline reads no candidates when there is no window (A535), so this result is built from a real one with the window taken out: the assembler is a pure function.
    real = compile_result(g_a(), (ref_candidate("a"),))
    assert real.normalised is not None
    result = replace(real, normalised=replace(real.normalised, slots={k: v for k, v in real.normalised.slots.items() if k != "when"}))
    when = build(result)["slots"]["when"]
    assert when["status"] == "UNRESOLVED" and "window" not in when and when["surface_form"] == "this morning"


def test_the_reference_slots_carry_the_models_closed_vocabulary_choice() -> None:
    slots = build(compile_result(g_a(), (ref_candidate("a"),)))["slots"]
    assert slots["question_type"] == {"type": "Reference", "value": "STATUS"}


def test_a_confidence_is_floored_to_integer_basis_points_and_never_rounded_up() -> None:
    model = g_a(mentions={**GOOD_MENTIONS, "amount": {**GOOD_MENTIONS["amount"], "confidence": 0.87659}})
    assert build(compile_result(model, (ref_candidate("a"),)))["slots"]["amount"]["confidence"] == 8765  # A173: an integer, so the JCS hash can cover it
    model = g_a(mentions={**GOOD_MENTIONS, "amount": {**GOOD_MENTIONS["amount"], "confidence": 1.0}})
    assert build(compile_result(model, (ref_candidate("a"),)))["slots"]["amount"]["confidence"] == 10000


def test_a_confidence_outside_zero_to_one_is_clamped_into_the_contracts_range() -> None:
    for said, want in ((1.7, 10000), (-0.2, 0)):
        model = g_a(mentions={**GOOD_MENTIONS, "amount": {**GOOD_MENTIONS["amount"], "confidence": said}})
        assert build(compile_result(model, (ref_candidate("a"),)))["slots"]["amount"]["confidence"] == want


def test_a_mention_with_no_words_of_the_customers_is_left_out_because_the_contract_needs_the_surface_form() -> None:
    model = g_a(mentions={**GOOD_MENTIONS, "counterparty": {**GOOD_MENTIONS["counterparty"], "surface_form": ""}, "when": {**GOOD_MENTIONS["when"], "surface_form": ""}})
    slots = build(compile_result(model, (ref_candidate("a"),)))["slots"]
    assert "counterparty" not in slots and "when" not in slots and "amount" in slots


def test_a_node_with_two_slots_of_one_lexicon_type_is_assembled_and_the_unread_one_is_left_out() -> None:
    # A1064: the one-per-type limit is gone. The slot the lexicon did not read is left out, never guessed; the others are assembled as before.
    pack = copy.deepcopy(PACK)
    node = next(n for n in pack["intent_nodes"] if n["node_id"] == NODE)
    node["slots"].append({"name": "second_amount", "type": "Quantity", "required": False})
    catalogue = NodeCatalogue.from_pack(pack, out_of_scope_node=OUT_OF_SCOPE)
    doc = json.loads(assemble(CANONICAL, compile_result(g_a(), (ref_candidate("a"),)), catalogue, "fin@1.0.0", IDS))
    assert "amount" in doc["slots"] and "second_amount" not in doc["slots"]


def test_a_confidence_is_read_as_its_decimal_so_a_float_that_is_a_hair_under_does_not_lose_a_basis_point() -> None:
    model = g_a(mentions={**GOOD_MENTIONS, "amount": {**GOOD_MENTIONS["amount"], "confidence": 0.29}})
    assert build(compile_result(model, (ref_candidate("a"),)))["slots"]["amount"]["confidence"] == 2900  # as a binary float 0.29 is 0.28999...; read as binary it would give 2899


def test_a_window_in_another_zone_is_written_as_the_same_instant_in_utc() -> None:
    wat = timezone(timedelta(hours=1))

    def lagos(inp: Any, proposal: Any) -> NormalisedSlots:
        return fin_slots(2_000_000, "NGN", False, (datetime(2026, 10, 21, 5, 0, tzinfo=wat), datetime(2026, 10, 21, 12, 0, tzinfo=wat)), "Tunde", "OUTGOING")

    when = build(compile_result(g_a(), (ref_candidate("a"),), lagos))["slots"]["when"]
    assert when["window"] == ["2026-10-21T04:00:00Z", "2026-10-21T11:00:00Z"]


def test_the_flags_are_sorted_and_unique() -> None:
    real = compile_result(g_a(), (ref_candidate("a"),))
    assert build(replace(real, ambiguity_flags=("ZED_FLAG", "ALPHA_FLAG", "ZED_FLAG")))["ambiguity_flags"] == ["ALPHA_FLAG", "ZED_FLAG"]


def test_no_number_in_the_proposal_is_fractional() -> None:
    def walk(node: Any) -> None:
        if isinstance(node, dict):
            for v in node.values():
                walk(v)
        elif isinstance(node, list):
            for v in node:
                walk(v)
        else:
            assert not isinstance(node, float), node

    walk(build(compile_result(g_a(), (ref_candidate("a"),))))


# --- the resource slot follows the ranking (INV-06) ---------------------------------------------------------------------------------------------

def test_one_match_resolves_the_resource_to_that_candidates_reference() -> None:
    subject = build(compile_result(g_a(), (ref_candidate("a"),)))["slots"]["subject_resource"]
    assert subject["status"] == "RESOLVED" and subject["resolved_ref"] == "fin.transaction:TXA" and subject["candidates_ref"] == "cns_test1"
    assert isinstance(subject["confidence"], int) and 0 <= subject["confidence"] <= 10000


def test_two_matches_leave_the_resource_ambiguous_with_no_resolved_reference() -> None:
    doc = build(compile_result(g_a(), (ref_candidate("a"), ref_candidate("b"))))
    subject = doc["slots"]["subject_resource"]
    assert subject["status"] == "AMBIGUOUS" and "resolved_ref" not in subject and subject["candidates_ref"] == "cns_test1"
    assert "MULTIPLE_TRANSACTIONS_MATCH" in doc["ambiguity_flags"]


def test_no_match_leaves_the_resource_unresolved_and_flags_it() -> None:
    doc = build(compile_result(g_a(), ()))
    subject = doc["slots"]["subject_resource"]
    assert subject["status"] == "UNRESOLVED" and "resolved_ref" not in subject
    assert "NO_TRANSACTION_MATCH" in doc["ambiguity_flags"]


def test_a_candidate_set_id_that_is_not_the_contracts_is_a_bug_not_a_silent_omission() -> None:
    harness, _ = harness_for(g_a())
    result = run(run_pipeline(make_input(candidate_set_id="cs_test"), CONFIG, harness, FakeSource((ref_candidate("a"),)), normaliser, no_errors))
    with pytest.raises(ValueError):
        assemble(CANONICAL, result, CONFIG.catalogue, "fin@1.0.0", IDS)


# --- the two nodes, and a rejection is never assembled (REQ-INT-005, REQ-INT-002) ----------------------------------------------------------------

def test_an_out_of_scope_request_compiles_to_the_out_of_scope_node_with_its_flag_and_no_slots() -> None:
    model = ScriptedModel(answers={"intent_node": OUT_OF_SCOPE}, mentions={})
    result = compile_result(model)
    assert result.outcome is Outcome.OUT_OF_SCOPE
    doc = build(result)
    assert doc["intent_node"] == OUT_OF_SCOPE and doc["slots"] == {} and doc["ambiguity_flags"] == ["OUT_OF_SCOPE_REQUEST"]
    assert SchemaGate(65536, Pack()).check(json.dumps(doc).encode(), CTX).ok


def test_an_unclear_request_compiles_to_the_out_of_scope_node_with_the_unclear_flag() -> None:
    result = compile_result(ScriptedModel(answers={}, mentions={}))
    assert result.outcome is Outcome.UNCLEAR
    doc = build(result)
    assert doc["intent_node"] == OUT_OF_SCOPE and doc["ambiguity_flags"] == ["INTENT_UNCLEAR"] and doc["slots"] == {}


def test_a_rejected_result_is_never_assembled() -> None:
    harness, _ = harness_for(g_a())
    result = run(run_pipeline(make_input(candidate_set_id="cns_test1"), CONFIG, harness, FakeSource(()), normaliser, lambda p, n: ("SCHEMA_INVALID",)))
    assert result.outcome is Outcome.REJECTED_AT_GATE
    with pytest.raises(ValueError):
        assemble(CANONICAL, result, CONFIG.catalogue, "fin@1.0.0", IDS)


def test_the_node_is_one_of_exactly_two() -> None:
    nodes = {build(compile_result(g_a(), (ref_candidate("a"),)))["intent_node"], build(compile_result(ScriptedModel(answers={}, mentions={})))["intent_node"]}
    assert nodes <= {NODE, OUT_OF_SCOPE}


# --- replay (INV-21) --------------------------------------------------------------------------------------------------------------------------

def test_the_same_inputs_give_the_same_bytes() -> None:
    first = assemble(CANONICAL, compile_result(g_a(), (ref_candidate("a"),)), CONFIG.catalogue, "fin@1.0.0", IDS)
    second = assemble(CANONICAL, compile_result(g_a(), (ref_candidate("a"),)), CONFIG.catalogue, "fin@1.0.0", IDS)
    assert first == second
    assert datetime.fromisoformat(IDS.created_at.replace("Z", "+00:00")).tzinfo is not None  # the clock is the request's, not the process's


# --- the model's words are bounded and checked before they enter the object (the Security Reviewer's blocking finding on noema#598) --------------------------------------------------
# A surface form is the customer's own words: a span of the text the model was given, no longer than the lexicon's bound, with no digit run over four (the Record's guard, noema#536 and
# noema#600, would refuse such a string in a stored intent: an unknown outcome for a harmless request, and a way to push model text into the Record). The assembler is the boundary.

def _assembled(text: str, mentions: dict[str, Any]) -> dict[str, Any]:
    """The slots of a G-A compile whose utterance is `text` and whose model proposes `mentions` (a hostile model: the lexicon reads what the text holds, the model's spans are its own)."""
    canonical = {**CANONICAL, "text": text}
    harness, _ = harness_for(g_a(mentions=mentions))
    result = run(run_pipeline(make_input(text, candidate_set_id="cns_test1"), CONFIG, harness, FakeSource((ref_candidate("a"),)), normaliser, no_errors))
    return build(result, canonical)["slots"]  # type: ignore[no-any-return]


def _mention(surface: str, **over: Any) -> dict[str, Any]:
    return {"present": True, "surface_form": surface, "proposed_value": "x", "confidence": 0.9, **over}


GOOD = "Wetin happen to the 20k wey I send Tunde this morning?"
HOSTILE = {
    "a span the text does not hold": "somebody else entirely",
    "longer than the lexicon's bound": "x" * 65,
    "a digit run over four (sixteen digits)": "4111 1111 1111 1111",
    "a digit run of five": "12345",
    "a digit run joined by hyphens": "1-2-3-4-5",
    # The separators of the core's guard (record/payloadguard `digitRun`, noema#536, and the display mask's extra set of noema#600): any number of them, in any script, joins digits into one run.
    "digits joined by dots": "4111.1111.1111.1111",
    "digits joined by slashes": "4111/1111/1111/1111",
    "digits joined by a tab": "4111\t1111\t1111\t1111",
    "digits joined by a newline": "4111\n1111\n1111\n1111",
    "digits joined by no-break spaces": "4111\u00a01111\u00a01111\u00a01111",
    "digits joined by en dashes": "4111\u20131111\u20131111\u20131111",
    "digits joined by the minus sign": "1\u22122\u22123\u22124\u22125",
    "digits joined by soft hyphens": "4111\u00ad1111\u00ad1111\u00ad1111",
    "digits joined by zero-width joiners": "1\u200d2\u200d3\u200d4\u200d5",
    "digits joined by a combining mark": "1\u03012\u03013\u03014\u03015",
    "digits joined by several separators": "1234 - 5",
    "digits joined by two spaces": "1  2  3  4  5",
    "digits joined by an underscore": "1_2_3_4_5",
    "digits joined by brackets": "12(34)5",
    "digits joined by colons": "1:2:3:4:5",
    # The core's `separators` of noema#600 (A194, A231; head 75beb587): every kind of space (\p{Z}), every dash (Pd), every bracket (Ps, Pe), the middle dots and the full-width forms.
    "digits joined by an Armenian hyphen (Pd)": "1234\u058a5678",
    "digits joined by a two-em dash (Pd)": "1234\u2e3a5678",
    "digits joined by square brackets (Ps, Pe)": "1234[5678]",
    "digits joined by a curly bracket (Ps)": "1234{5678",
    "digits joined by round brackets": "(4111)(1111)5",
    "digits joined by a corner bracket (Ps)": "1234\u300c5678",
    "digits joined by a middle dot": "1234\u00b75678",
    "digits joined by a katakana middle dot": "1234\u30fb5678",
    "digits joined by a full-width dot": "1234\uff0e5678",
    "digits joined by a full-width slash": "1234\uff0f5678",
    "digits joined by a full-width colon": "1234\uff1a5678",
    "digits joined by a full-width low line": "1234\uff3f5678",
    "digits joined by a vertical tab": "1234\x0b5678",
    "digits joined by a next-line character": "1234\x855678",
    "digits joined by a line separator (Zl)": "1234\u20285678",
    "digits joined by a paragraph separator (Zp)": "1234\u20295678",
    "arabic-indic digits": "\u0661\u0662\u0663\u0664\u0665",
    "full-width digits": "\uff11\uff12\uff13\uff14\uff15",
}


@pytest.mark.parametrize("name", sorted(HOSTILE))
def test_a_party_surface_form_that_is_not_the_customers_bounded_words_is_never_copied(name: str) -> None:
    surface = HOSTILE[name]
    text = GOOD + " " + surface if name != "a span the text does not hold" else GOOD  # the span is in the text for every case but the first, so only one rule fails at a time
    slots = _assembled(text, {**GOOD_MENTIONS, "counterparty": _mention(surface)})
    assert "counterparty" not in slots and surface not in json.dumps(slots)


@pytest.mark.parametrize("name", sorted(HOSTILE))
def test_a_time_surface_form_that_is_not_the_customers_bounded_words_is_never_copied(name: str) -> None:
    surface = HOSTILE[name]
    text = GOOD + " " + surface if name != "a span the text does not hold" else GOOD
    slots = _assembled(text, {**GOOD_MENTIONS, "when": _mention(surface)})
    assert "when" not in slots and surface not in json.dumps(slots)


@pytest.mark.parametrize("name", sorted(HOSTILE))
def test_a_quantity_keeps_the_lexicons_value_but_never_a_surface_form_that_is_not_the_customers_bounded_words(name: str) -> None:
    surface = HOSTILE[name]
    text = GOOD + " " + surface if name != "a span the text does not hold" else GOOD
    slots = _assembled(text, {**GOOD_MENTIONS, "amount": _mention("20k") | {"surface_form": surface}})
    amount = slots.get("amount")
    assert amount is not None and "value" in amount, "the lexicon's value stays; only the quotation is withheld"
    assert "surface_form" not in amount and surface not in json.dumps(slots)


def test_good_surface_forms_pass_unchanged() -> None:
    slots = _assembled(GOOD, GOOD_MENTIONS)
    assert (slots["amount"]["surface_form"], slots["counterparty"]["surface_form"], slots["when"]["surface_form"]) == ("20k", "Tunde", "this morning")


def test_a_surface_form_of_exactly_the_bound_and_a_digit_run_of_exactly_four_are_accepted() -> None:
    name = "N" * 64
    slots = _assembled(f"{GOOD} {name} 1234", {**GOOD_MENTIONS, "counterparty": _mention(name), "when": _mention("1234")})
    assert slots["counterparty"]["surface_form"] == name and slots["when"]["surface_form"] == "1234"
    joined = "1 2-3 4"  # four digits written with separators: a run of four, not of seven
    assert _assembled(f"{GOOD} {joined}", {**GOOD_MENTIONS, "when": _mention(joined)})["when"]["surface_form"] == joined


@pytest.mark.parametrize("text", ["1234,5678", "1234+5678", "1234\u20165678", "1234a5678", "1234\u00d75678"])
def test_a_character_the_core_does_not_join_digits_with_ends_a_run(text: str) -> None:
    """The comma (so `20,000,000` is groups of three), a plus, a double vertical line, a letter and a multiplication sign end a run in the core's `separators`; the check follows the core in both directions."""
    assert longest_digit_run(text) == 4
