"""The lab measurement glue (VOI-20; REQ-VOI-003, REQ-AMB-007, REQ-VOI-005, EC-A11, EC-V04; SoT §38.2): from a final transcript and the slots its script says were spoken, to the key-slot document the lab gate reads.

The expected slots come from the utterance's own script text (the text the synthetic audio was made from), never from an oracle (INV-22). The threshold is an argument (the pack's, AGENT-16). A slot whose words are not
found in the transcript is incorrect and UNMATCHED: no token vouches for it, so no production confidence exists to judge, and it is not counted in the low-confidence totals (it cannot make the clarification
rule look better than it is); it lowers key-slot accuracy and is reported on its own. A found slot with a missing token confidence counts as low (REQ-VOI-003); a low slot is clarified, never acted on. Everything here is SYNTHETIC (AGENT-25).
"""

import json

import pytest

from noema_model.providers.speech.base import FinalTranscript, Locale, TokenConfidence
from noema_model.voice import lab_gate
from noema_model.voice.lab_measure import ExpectedSlot, LabTally, UtteranceMeasure, key_slot_document, measure_utterance

THRESHOLD = 0.8  # a SYNTHETIC test value: the real one is the pack's, read by the caller
LOCALE = next(iter(__import__("noema_model.providers.speech.locales", fromlist=["LOCALES"]).LOCALES))


def transcript(*pairs: tuple[str, float | None]) -> FinalTranscript:
    return FinalTranscript(" ".join(text for text, _ in pairs), tuple(TokenConfidence(text, conf) for text, conf in pairs), 0.9, Locale(LOCALE), "m1")


AMOUNT = ExpectedSlot("amount", ("ten", "thousand"))
PAYEE = ExpectedSlot("payee", ("ada",))


def test_a_slot_heard_right_with_high_confidence_is_correct_and_not_low() -> None:
    m = measure_utterance(transcript(("send", 0.9), ("ten", 0.95), ("thousand", 0.9), ("to", 0.9), ("ada", 0.99)), (AMOUNT, PAYEE), threshold=THRESHOLD, max_failed_turns=2)
    assert (m.slots, m.correct, m.low, m.clarified, m.acted_on) == (2, 2, 0, 0, 0)


def test_the_slot_confidence_is_the_minimum_over_its_tokens_and_a_low_slot_is_clarified_not_acted_on() -> None:
    m = measure_utterance(transcript(("send", 0.9), ("ten", 0.95), ("thousand", 0.5), ("to", 0.9), ("ada", 0.99)), (AMOUNT, PAYEE), threshold=THRESHOLD, max_failed_turns=2)
    assert (m.slots, m.correct, m.low, m.clarified, m.acted_on) == (2, 2, 1, 1, 0)  # right, but not vouched for: it is confirmed, never acted on


def test_a_missing_token_confidence_counts_as_low() -> None:
    m = measure_utterance(transcript(("ten", None), ("thousand", 0.99), ("ada", 0.99)), (AMOUNT, PAYEE), threshold=THRESHOLD, max_failed_turns=2)
    assert (m.low, m.clarified, m.acted_on) == (1, 1, 0)


def test_a_slot_not_found_is_incorrect_and_unmatched_and_is_not_counted_as_a_clarification() -> None:
    m = measure_utterance(transcript(("send", 0.9), ("ten", 0.95), ("to", 0.9), ("ada", 0.99)), (AMOUNT, PAYEE), threshold=THRESHOLD, max_failed_turns=2)
    assert (m.slots, m.correct, m.unmatched, m.low, m.clarified, m.acted_on) == (2, 1, 1, 0, 0, 0)


def test_a_slot_heard_wrong_with_high_confidence_is_incorrect_and_never_hidden_as_a_clarification() -> None:
    """The case the threshold cannot catch: it lowers key-slot accuracy and is reported as unmatched; it is not turned into a clarification that the production path would not make."""
    m = measure_utterance(transcript(("ten", 0.99), ("million", 0.99), ("ada", 0.99)), (AMOUNT, PAYEE), threshold=THRESHOLD, max_failed_turns=2)
    assert (m.correct, m.unmatched, m.low, m.clarified, m.acted_on) == (1, 1, 0, 0, 0)


def test_confidence_at_the_threshold_is_acceptable_and_just_under_is_low() -> None:
    at = measure_utterance(transcript(("ada", 0.8)), (PAYEE,), threshold=THRESHOLD, max_failed_turns=2)
    under = measure_utterance(transcript(("ada", 0.79)), (PAYEE,), threshold=THRESHOLD, max_failed_turns=2)
    assert (at.low, under.low, under.clarified) == (0, 1, 1)


def test_case_and_punctuation_are_not_errors_and_the_words_must_be_contiguous_and_in_order() -> None:
    assert measure_utterance(transcript(("Ten,", 0.9), ("Thousand.", 0.9)), (AMOUNT,), threshold=THRESHOLD, max_failed_turns=2).correct == 1
    assert measure_utterance(transcript(("ten", 0.9), ("and", 0.9), ("thousand", 0.9)), (AMOUNT,), threshold=THRESHOLD, max_failed_turns=2).correct == 0
    assert measure_utterance(transcript(("thousand", 0.9), ("ten", 0.9)), (AMOUNT,), threshold=THRESHOLD, max_failed_turns=2).correct == 0


@pytest.mark.parametrize("threshold", [0.0, -0.1, 1.1, float("nan")])
def test_a_threshold_that_would_fail_open_or_is_not_a_ratio_is_refused(threshold: float) -> None:
    with pytest.raises(ValueError):
        measure_utterance(transcript(("ada", 0.9)), (PAYEE,), threshold=threshold, max_failed_turns=2)


def test_the_threshold_is_checked_even_when_no_slot_was_found() -> None:
    with pytest.raises(ValueError):
        measure_utterance(transcript(("nothing", 0.9)), (PAYEE,), threshold=0.0, max_failed_turns=2)


def test_no_expected_slot_or_an_empty_slot_is_refused() -> None:
    with pytest.raises(ValueError):
        measure_utterance(transcript(("ada", 0.9)), (), threshold=THRESHOLD, max_failed_turns=2)
    with pytest.raises(ValueError):
        ExpectedSlot("amount", ())
    with pytest.raises(ValueError):
        ExpectedSlot("", ("ten",))


def test_the_document_sums_the_utterances_by_condition_and_is_what_the_gate_reads() -> None:
    tally = LabTally(run_id="lab-1")
    tally.add("case-1", "clean", measure_utterance(transcript(("ten", 0.95), ("thousand", 0.95), ("ada", 0.95)), (AMOUNT, PAYEE), threshold=THRESHOLD, max_failed_turns=2), origin="SYNTHETIC")
    tally.add("case-2", "market_10db", measure_utterance(transcript(("ten", 0.4), ("thousand", 0.95)), (AMOUNT, PAYEE), threshold=THRESHOLD, max_failed_turns=2), origin="SYNTHETIC")
    doc = key_slot_document(tally)
    assert doc == {"version": 1, "run_id": "lab-1", "cases": 2, "origins": {"SYNTHETIC": 2}, "slots": {"n": 4, "correct": 3, "unmatched": 1},
                   "low_confidence": {"n": 1, "clarified": 1, "acted_on": 0}, "by_condition": {"clean": {"n": 2, "correct": 2}, "market_10db": {"n": 2, "correct": 1}}}
    assert json.loads(json.dumps(doc)) == doc
    record = lab_gate.evaluate(lab_gate.GateInputs(None, None, None, doc, None), lab_gate.LAB_GATE)
    assert next(c for c in record["criteria"] if c["id"] == "LOW_CONFIDENCE_CLARIFIES")["status"] == "PASS"
    assert next(c for c in record["criteria"] if c["id"] == "KEY_SLOT_ACCURACY")["status"] == "FAIL"  # 3 of 4 is under 95%


def test_one_case_under_several_conditions_is_one_case_and_several_origins_counts() -> None:
    tally = LabTally(run_id="lab-3")
    for condition in ("clean", "street_20db", "faster"):
        tally.add("case-1", condition, measure_utterance(transcript(("ada", 0.95)), (PAYEE,), threshold=THRESHOLD, max_failed_turns=2), origin="SYNTHETIC")
    doc = key_slot_document(tally)
    assert doc["cases"] == 1 and doc["origins"] == {"SYNTHETIC": 3} and doc["slots"] == {"n": 3, "correct": 3, "unmatched": 0}


def test_an_origin_that_is_not_synthetic_is_carried_into_the_document_so_the_gate_fails_it() -> None:
    tally = LabTally(run_id="lab-2")
    tally.add("case-1", "clean", measure_utterance(transcript(("ada", 0.95)), (PAYEE,), threshold=THRESHOLD, max_failed_turns=2), origin="TEAM_RECORDING")
    assert key_slot_document(tally)["origins"] == {"TEAM_RECORDING": 1}


def test_an_empty_tally_has_no_document() -> None:
    with pytest.raises(ValueError):
        key_slot_document(LabTally(run_id="x"))


def test_the_measure_holds_counts_only_no_transcript_text() -> None:
    m = measure_utterance(transcript(("secret-canary", 0.9), ("ada", 0.9)), (PAYEE,), threshold=THRESHOLD, max_failed_turns=2)
    assert isinstance(m, UtteranceMeasure) and "secret-canary" not in repr(m)
