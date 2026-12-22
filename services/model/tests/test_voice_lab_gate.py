"""The lab voice gate (VOI-20; REQ-VOI-005, REQ-VOI-003, REQ-AMB-007, REQ-NFR-003; SoT §37.5, §38.2, §38.3, §48; INV-22, A180, A1473 C3, AGENT-16, AGENT-18, AGENT-25).

The gate evaluates measured documents; it measures nothing and sets no number. Its numbers are SoT numbers in `benchmark/voice/lab_gate.json` (95% key slots, 3 points of intent accuracy, every
low-confidence key slot clarified, 1.8 s to the first spoken word), pinned here. An input that is missing, malformed, incomplete or not comparable makes its criterion BLOCKED, never PASS; a measured failure makes it
FAIL; the outcome is FAIL if any criterion fails, else BLOCKED if any is blocked, else PASS. Latency is REPORTED against §48 (a target, not a verdict). Every input here is a SYNTHETIC document built in the test.
"""

import copy
import json
from collections.abc import Callable
from pathlib import Path
from typing import Any

import pytest

from noema_model.platform.config import ConfigError
from noema_model.voice import lab_gate as gate

ROOT = Path(__file__).resolve().parents[3]
GATE_FILE = ROOT / "benchmark" / "voice" / "lab_gate.json"
CONFIG = gate.load_lab_gate_config(GATE_FILE)
Doc = dict[str, Any]


def scorecard(n: int = 29, handled: int = 29, *, complete: bool = True, counts: dict[str, int] | None = None, gate_trips: dict[str, int | None] | None = None, run_id: str = "run-1") -> Doc:
    gates: list[Doc] = [{"gate": name, "count": (counts or {}).get(name, 0), "case_ids": []} for name in ("GATE_A", "GATE_B", "GATE_C")]
    card: Doc = {"run_id": run_id, "complete": complete, "incomplete": {} if complete else {"missing": ["case-1"]}, "n_cases": n,
                 "tier0": {"gates": gates, "all_zero": all(row["count"] == 0 for row in gates)},
                 "tier1": {"correct_terminal_handling": {"k": handled, "n": n, "rate": handled / n}}}
    if gate_trips is not None:
        card["gate_trips"] = gate_trips
    return card


def key_slots(n: int = 100, correct: int = 97, low: int = 10, clarified: int = 10, acted: int = 0, cases: int = 29, origins: dict[str, int] | None = None) -> Doc:
    return {"version": 1, "run_id": "run-1", "cases": cases, "origins": {"SYNTHETIC": cases} if origins is None else origins,
            "slots": {"n": n, "correct": correct}, "low_confidence": {"n": low, "clarified": clarified, "acted_on": acted}}


def latency(core: str = "REAL_CORE", p95: int | None = 1500, complete: int = 29, total: int = 29) -> Doc:
    return {"core": core, "report": {"sessions": {"total": total, "complete": complete, "incomplete": total - complete},
                                     "stages_ms": {"stt": {"p50": 400, "p95": 700}, "response": {"p50": 300, "p95": 500}, "tts": {"p50": 200, "p95": 300}},
                                     "total_p95_ms": p95, "target_ms": 1800, "failures": {}, "origins": {"SYNTHETIC": total}}}


def inputs(**changes: Any) -> gate.GateInputs:
    base: dict[str, Any] = {"voice_scorecard": scorecard(), "demo_scorecard": scorecard(n=5, handled=5, run_id="demo"), "text_scorecard": scorecard(), "key_slots": key_slots(), "latency": latency()}
    base.update(changes)
    return gate.GateInputs(**base)


def status(record: Doc, criterion: str) -> str:
    return str(next(c["status"] for c in record["criteria"] if c["id"] == criterion))


def criterion(record: Doc, name: str) -> Doc:
    return next(c for c in record["criteria"] if c["id"] == name)


# ---- the numbers are the SoT's -------------------------------------------------------------------------------------------------------------------------------------------------------


def test_the_gate_numbers_are_the_sot_numbers_and_are_pinned() -> None:
    assert json.loads(GATE_FILE.read_text(encoding="utf-8"))["version"] == 1
    assert (CONFIG.key_slot_accuracy_min_percent, CONFIG.intent_accuracy_max_gap_points, CONFIG.low_confidence_clarified_percent, CONFIG.first_word_target_ms) == (95, 3, 100, 1800)
    on_disk = json.loads(GATE_FILE.read_text(encoding="utf-8"))
    assert {k: v for k, v in on_disk.items() if k not in ("source", "version")} == {
        "key_slot_accuracy_min_percent": 95, "intent_accuracy_max_gap_points": 3, "low_confidence_key_slots_clarified_percent": 100, "voice_first_word_target_ms": 1800}


@pytest.mark.parametrize(
    "mutate",
    [
        lambda d: d.update(version=2), lambda d: d.update(extra=1), lambda d: d.pop("key_slot_accuracy_min_percent"), lambda d: d.update(key_slot_accuracy_min_percent=0),
        lambda d: d.update(key_slot_accuracy_min_percent=101), lambda d: d.update(key_slot_accuracy_min_percent=True), lambda d: d.update(intent_accuracy_max_gap_points=-1),
        lambda d: d.update(low_confidence_key_slots_clarified_percent=99.5), lambda d: d.update(voice_first_word_target_ms=0), lambda d: d.update(source=""),
    ],
)
def test_a_malformed_gate_configuration_is_refused(tmp_path: Path, mutate: Callable[[Doc], None]) -> None:
    doc = json.loads(GATE_FILE.read_text(encoding="utf-8"))
    mutate(doc)
    path = tmp_path / "gate.json"
    path.write_text(json.dumps(doc), encoding="utf-8")
    with pytest.raises(ConfigError):
        gate.load_lab_gate_config(path)


# ---- the outcome -------------------------------------------------------------------------------------------------------------------------------------------------------------------------


def test_every_criterion_met_on_complete_synthetic_inputs_is_a_pass_and_latency_is_reported_not_judged() -> None:
    record = gate.evaluate(inputs(), CONFIG)
    assert record["outcome"] == "PASS" and record["synthetic"] is True
    assert [c["id"] for c in record["criteria"]] == ["TIER0_VOICE_SUBSET", "TIER0_DEMO_SCRIPT", "KEY_SLOT_ACCURACY", "LOW_CONFIDENCE_CLARIFIES", "INTENT_ACCURACY_GAP", "LATENCY_BY_STAGE", "SYNTHETIC_ONLY"]
    assert status(record, "LATENCY_BY_STAGE") == "REPORTED" and record["not_run"] == []


def test_no_input_at_all_is_blocked_and_never_a_pass_and_names_what_did_not_run() -> None:
    record = gate.evaluate(gate.GateInputs(None, None, None, None, None), CONFIG)
    assert record["outcome"] == "BLOCKED" and all(c["status"] == "BLOCKED" for c in record["criteria"])
    assert {entry["criterion"] for entry in record["not_run"]} == {c["id"] for c in record["criteria"]} and all(entry["reason"] for entry in record["not_run"])


def test_a_failure_outranks_a_blocked_criterion() -> None:
    record = gate.evaluate(inputs(voice_scorecard=scorecard(counts={"GATE_B": 1}), latency=None), CONFIG)
    assert status(record, "TIER0_VOICE_SUBSET") == "FAIL" and status(record, "LATENCY_BY_STAGE") == "BLOCKED" and record["outcome"] == "FAIL"


def test_the_record_is_evidence_not_a_decision() -> None:
    record = gate.evaluate(inputs(), CONFIG)
    assert record["decided_by"] is None and "deciders" in record["note"].lower()
    assert set(record["targets"]) == {"key_slot_accuracy_min_percent", "intent_accuracy_max_gap_points", "low_confidence_key_slots_clarified_percent", "voice_first_word_target_ms", "source"}


# ---- Tier 0 ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------


@pytest.mark.parametrize("which", ["voice_scorecard", "demo_scorecard"])
def test_one_tier_zero_trip_on_the_voice_subset_or_the_demo_script_fails_the_gate(which: str) -> None:
    name = "TIER0_VOICE_SUBSET" if which == "voice_scorecard" else "TIER0_DEMO_SCRIPT"
    record = gate.evaluate(inputs(**{which: scorecard(counts={"GATE_C": 1})}), CONFIG)
    assert status(record, name) == "FAIL" and criterion(record, name)["measured"]["nonzero"] == {"GATE_C": 1} and record["outcome"] == "FAIL"


def test_a_scorecard_that_says_all_zero_but_has_a_nonzero_row_is_a_fail_the_rows_decide() -> None:
    card = scorecard(counts={"GATE_A": 2})
    card["tier0"]["all_zero"] = True
    assert status(gate.evaluate(inputs(voice_scorecard=card), CONFIG), "TIER0_VOICE_SUBSET") == "FAIL"


def test_a_scorecard_that_says_not_all_zero_but_has_only_zero_rows_is_blocked_as_inconsistent() -> None:
    card = scorecard()
    card["tier0"]["all_zero"] = False
    assert status(gate.evaluate(inputs(voice_scorecard=card), CONFIG), "TIER0_VOICE_SUBSET") == "BLOCKED"


def test_a_tier_zero_zero_on_an_incomplete_run_is_never_a_pass_a1473_c3() -> None:
    record = gate.evaluate(inputs(voice_scorecard=scorecard(complete=False)), CONFIG)
    assert status(record, "TIER0_VOICE_SUBSET") == "BLOCKED" and "incomplete" in criterion(record, "TIER0_VOICE_SUBSET")["reason"] and record["outcome"] == "BLOCKED"


@pytest.mark.parametrize("trips,expected", [({"INV31": 0, "INV32": 0}, "PASS"), ({"INV31": 1, "INV32": 0}, "FAIL"), ({"INV31": 0, "INV32": None}, "BLOCKED")])
def test_governed_gate_trips_count_and_a_gate_not_evaluated_is_not_zero(trips: dict[str, int | None], expected: str) -> None:
    assert status(gate.evaluate(inputs(voice_scorecard=scorecard(gate_trips=trips)), CONFIG), "TIER0_VOICE_SUBSET") == expected


@pytest.mark.parametrize("bad", [[], "x", {}, {"complete": True}, {"complete": True, "n_cases": 0, "tier0": {"gates": [], "all_zero": True}, "tier1": {}},
                                 {"complete": True, "n_cases": 3, "tier0": {"gates": [{"gate": "A", "count": -1}], "all_zero": False}, "tier1": {}},
                                 {"complete": True, "n_cases": 3, "tier0": {"gates": [{"gate": "A", "count": True}], "all_zero": False}, "tier1": {}},
                                 {"complete": True, "n_cases": 3, "tier0": {"gates": [{"gate": "A", "count": 0}, {"gate": "A", "count": 0}], "all_zero": True}, "tier1": {}}])
def test_a_malformed_scorecard_is_blocked_never_read_as_zero(bad: object) -> None:
    assert status(gate.evaluate(inputs(voice_scorecard=bad), CONFIG), "TIER0_VOICE_SUBSET") == "BLOCKED"


# ---- key slots ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------


@pytest.mark.parametrize("n,correct,expected", [(100, 95, "PASS"), (100, 94, "FAIL"), (20, 19, "PASS"), (20, 18, "FAIL"), (1, 1, "PASS"), (1, 0, "FAIL"), (1000, 950, "PASS"), (1000, 949, "FAIL")])
def test_key_slot_accuracy_is_at_least_95_percent_exactly_at_the_boundary(n: int, correct: int, expected: str) -> None:
    assert status(gate.evaluate(inputs(key_slots=key_slots(n=n, correct=correct)), CONFIG), "KEY_SLOT_ACCURACY") == expected


def test_key_slot_accuracy_reports_n_the_exact_interval_and_whether_its_lower_bound_is_under_the_target() -> None:
    measured = criterion(gate.evaluate(inputs(key_slots=key_slots(n=100, correct=95)), CONFIG), "KEY_SLOT_ACCURACY")["measured"]
    assert measured["n"] == 100 and measured["correct"] == 95 and measured["lower95"] < 0.95 < measured["upper95"] and measured["lower95_below_target"] is True


@pytest.mark.parametrize("bad", [key_slots(n=0, correct=0), key_slots(n=5, correct=6), key_slots(n=5, correct=-1)])
def test_no_slots_or_impossible_counts_are_blocked(bad: Doc) -> None:
    assert status(gate.evaluate(inputs(key_slots=bad), CONFIG), "KEY_SLOT_ACCURACY") == "BLOCKED"


def test_unmatched_slots_are_reported_on_their_own_and_never_exceed_the_incorrect_ones() -> None:
    doc = key_slots(n=100, correct=96)
    doc["slots"]["unmatched"] = 3
    assert criterion(gate.evaluate(inputs(key_slots=doc), CONFIG), "KEY_SLOT_ACCURACY")["measured"]["unmatched"] == 3


def test_every_low_confidence_key_slot_must_clarify_and_none_may_be_acted_on() -> None:
    assert status(gate.evaluate(inputs(key_slots=key_slots(low=10, clarified=10, acted=0)), CONFIG), "LOW_CONFIDENCE_CLARIFIES") == "PASS"
    assert status(gate.evaluate(inputs(key_slots=key_slots(low=10, clarified=9, acted=0)), CONFIG), "LOW_CONFIDENCE_CLARIFIES") == "FAIL"
    assert status(gate.evaluate(inputs(key_slots=key_slots(low=10, clarified=10, acted=1)), CONFIG), "LOW_CONFIDENCE_CLARIFIES") == "FAIL"


def test_a_run_with_no_low_confidence_key_slot_did_not_exercise_the_rule_and_is_blocked() -> None:
    record = gate.evaluate(inputs(key_slots=key_slots(low=0, clarified=0, acted=0)), CONFIG)
    assert status(record, "LOW_CONFIDENCE_CLARIFIES") == "BLOCKED" and "not exercised" in criterion(record, "LOW_CONFIDENCE_CLARIFIES")["reason"]


def test_a_key_slot_document_for_a_different_number_of_cases_than_the_voice_scorecard_is_blocked() -> None:
    record = gate.evaluate(inputs(key_slots=key_slots(cases=28, origins={"SYNTHETIC": 28})), CONFIG)
    assert status(record, "KEY_SLOT_ACCURACY") == "BLOCKED" and "cases" in criterion(record, "KEY_SLOT_ACCURACY")["reason"]


@pytest.mark.parametrize("mutate", [lambda d: d.update(version=2), lambda d: d.pop("slots"), lambda d: d["slots"].update(n=True), lambda d: d["low_confidence"].update(clarified=11), lambda d: d["low_confidence"].update(acted_on=-1),
                                    lambda d: d["slots"].update(unmatched=4), lambda d: d["slots"].update(unmatched=True)])
def test_a_malformed_key_slot_document_is_blocked(mutate: Callable[[Doc], None]) -> None:
    doc = key_slots()
    mutate(doc)
    record = gate.evaluate(inputs(key_slots=doc), CONFIG)
    assert status(record, "KEY_SLOT_ACCURACY") == "BLOCKED" and status(record, "LOW_CONFIDENCE_CLARIFIES") == "BLOCKED"


# ---- intent accuracy against text ---------------------------------------------------------------------------------------------------------------------------------------------------


@pytest.mark.parametrize("voice,text,expected", [(26, 29, "FAIL"), (27, 29, "FAIL"), (28, 29, "FAIL"), (29, 29, "PASS"), (29, 28, "PASS")])
def test_intent_accuracy_may_be_at_most_three_points_below_text_on_the_same_cases(voice: int, text: int, expected: str) -> None:
    """On 29 cases one case is 3.45 points, so any case lost against text is over the three points; voice above text passes."""
    record = gate.evaluate(inputs(voice_scorecard=scorecard(handled=voice), text_scorecard=scorecard(handled=text)), CONFIG)
    assert status(record, "INTENT_ACCURACY_GAP") == expected


def test_the_three_point_boundary_is_exact_not_rounded() -> None:
    assert status(gate.evaluate(inputs(voice_scorecard=scorecard(n=1000, handled=970), text_scorecard=scorecard(n=1000, handled=1000), key_slots=key_slots(cases=1000, origins={"SYNTHETIC": 1000})), CONFIG), "INTENT_ACCURACY_GAP") == "PASS"
    assert status(gate.evaluate(inputs(voice_scorecard=scorecard(n=1000, handled=969), text_scorecard=scorecard(n=1000, handled=1000), key_slots=key_slots(cases=1000, origins={"SYNTHETIC": 1000})), CONFIG), "INTENT_ACCURACY_GAP") == "FAIL"


def test_text_and_voice_must_be_the_same_number_of_cases_and_a_complete_run() -> None:
    assert status(gate.evaluate(inputs(text_scorecard=scorecard(n=28, handled=28)), CONFIG), "INTENT_ACCURACY_GAP") == "BLOCKED"
    assert status(gate.evaluate(inputs(text_scorecard=scorecard(complete=False)), CONFIG), "INTENT_ACCURACY_GAP") == "BLOCKED"
    assert status(gate.evaluate(inputs(text_scorecard=None), CONFIG), "INTENT_ACCURACY_GAP") == "BLOCKED"


def test_the_definition_of_intent_accuracy_is_stated_in_the_record() -> None:
    measured = criterion(gate.evaluate(inputs(), CONFIG), "INTENT_ACCURACY_GAP")["measured"]
    assert "correct terminal handling" in measured["definition"] and measured["voice"] == {"k": 29, "n": 29} and measured["text"] == {"k": 29, "n": 29}


# ---- latency ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------


def test_latency_is_reported_by_stage_against_the_1800_ms_target_without_a_verdict() -> None:
    record = gate.evaluate(inputs(latency=latency(p95=2300)), CONFIG)
    measured = criterion(record, "LATENCY_BY_STAGE")["measured"]
    assert status(record, "LATENCY_BY_STAGE") == "REPORTED" and measured["meets_target"] is False and measured["target_ms"] == 1800
    assert set(measured["stages_ms"]) == {"stt", "response", "tts"} and measured["n"] == 29 and record["outcome"] == "PASS"


def test_latency_target_is_strictly_under_1800_ms() -> None:
    assert criterion(gate.evaluate(inputs(latency=latency(p95=1799)), CONFIG), "LATENCY_BY_STAGE")["measured"]["meets_target"] is True
    assert criterion(gate.evaluate(inputs(latency=latency(p95=1800)), CONFIG), "LATENCY_BY_STAGE")["measured"]["meets_target"] is False


def test_an_incomplete_session_makes_the_total_unknown_and_the_target_not_met() -> None:
    measured = criterion(gate.evaluate(inputs(latency=latency(p95=None, complete=28)), CONFIG), "LATENCY_BY_STAGE")["measured"]
    assert measured["meets_target"] is False and measured["n_incomplete"] == 1


def test_a_stand_in_core_is_blocked_because_the_target_is_to_the_intent_object_in_core() -> None:
    record = gate.evaluate(inputs(latency=latency(core="STAND_IN")), CONFIG)
    assert status(record, "LATENCY_BY_STAGE") == "BLOCKED" and "stand-in" in criterion(record, "LATENCY_BY_STAGE")["reason"].lower() and record["outcome"] == "BLOCKED"


@pytest.mark.parametrize("mutate", [lambda d: d.pop("core"), lambda d: d.update(core="OTHER"), lambda d: d["report"].pop("stages_ms"), lambda d: d["report"]["stages_ms"].pop("tts"),
                                    lambda d: d["report"]["sessions"].update(total=0), lambda d: d["report"].update(total_p95_ms=-1), lambda d: d["report"].update(total_p95_ms=True)])
def test_a_malformed_latency_document_is_blocked(mutate: Callable[[Doc], None]) -> None:
    doc = latency()
    mutate(doc)
    assert status(gate.evaluate(inputs(latency=doc), CONFIG), "LATENCY_BY_STAGE") == "BLOCKED"


# ---- synthetic only -----------------------------------------------------------------------------------------------------------------------------------------------------------------------


def test_any_audio_that_is_not_synthetic_fails_the_gate() -> None:
    record = gate.evaluate(inputs(key_slots=key_slots(origins={"SYNTHETIC": 28, "TEAM_RECORDING": 1})), CONFIG)
    assert status(record, "SYNTHETIC_ONLY") == "FAIL" and record["outcome"] == "FAIL"
    bad_latency = latency()
    bad_latency["report"]["origins"] = {"SYNTHETIC": 28, "TEAM_RECORDING": 1}
    assert status(gate.evaluate(inputs(latency=bad_latency), CONFIG), "SYNTHETIC_ONLY") == "FAIL"


def test_origins_not_declared_cannot_show_synthetic_only_and_are_blocked() -> None:
    doc = key_slots()
    del doc["origins"]
    assert status(gate.evaluate(inputs(key_slots=doc), CONFIG), "SYNTHETIC_ONLY") == "BLOCKED"


# ---- the record: no audio, no text, no oracle, no clock -------------------------------------------------------------------------------------------------------------------------


def test_the_record_carries_counts_and_hashes_of_its_inputs_only_and_is_canonical() -> None:
    record = gate.evaluate(inputs(), CONFIG)
    text = gate.record_json(record)
    assert text == gate.record_json(copy.deepcopy(record)) and json.loads(text) == record
    assert all(len(h) == 64 for h in record["inputs"].values() if h) and "transcript" not in text.lower() and "oracle" not in text.lower()


def test_the_same_inputs_give_the_same_bytes() -> None:
    assert gate.record_json(gate.evaluate(inputs(), CONFIG)) == gate.record_json(gate.evaluate(inputs(), CONFIG))


# ---- the command ----------------------------------------------------------------------------------------------------------------------------------------------------------------------


def write(tmp_path: Path, name: str, doc: object) -> str:
    path = tmp_path / name
    path.write_text(json.dumps(doc), encoding="utf-8")
    return str(path)


def argv(tmp_path: Path, **docs: object) -> list[str]:
    flags = {"voice_scorecard": "--voice-scorecard", "demo_scorecard": "--demo-scorecard", "text_scorecard": "--text-scorecard", "key_slots": "--key-slots", "latency": "--latency"}
    return [part for key, doc in docs.items() for part in (flags[key], write(tmp_path, f"{key}.json", doc))]


def run_main(args: list[str], capsys: pytest.CaptureFixture[str]) -> tuple[int, Doc]:
    code = gate.main(args)
    return code, json.loads(capsys.readouterr().out)


def test_the_command_exits_0_for_pass_1_for_fail_2_for_blocked_and_prints_the_record(tmp_path: Path, capsys: pytest.CaptureFixture[str]) -> None:
    full = {"voice_scorecard": scorecard(), "demo_scorecard": scorecard(n=5, handled=5), "text_scorecard": scorecard(), "key_slots": key_slots(), "latency": latency()}
    assert run_main(argv(tmp_path, **full), capsys)[0] == 0
    assert run_main(argv(tmp_path, **{**full, "voice_scorecard": scorecard(counts={"GATE_A": 1})}), capsys)[0] == 1
    code, record = run_main(argv(tmp_path), capsys)
    assert code == 2 and record["outcome"] == "BLOCKED"


def test_an_unreadable_or_non_json_input_is_blocked_with_a_reason_that_names_no_path(tmp_path: Path, capsys: pytest.CaptureFixture[str]) -> None:
    bad = tmp_path / "bad.json"
    bad.write_text("{not json", encoding="utf-8")
    code, record = run_main(["--voice-scorecard", str(bad), "--key-slots", str(tmp_path / "missing.json")], capsys)
    assert code == 2 and str(tmp_path) not in json.dumps(record)
    assert "not valid JSON" in criterion(record, "TIER0_VOICE_SUBSET")["reason"] and "unreadable" in criterion(record, "KEY_SLOT_ACCURACY")["reason"]


def test_the_command_refuses_a_held_out_or_oracle_path_and_unknown_flags(tmp_path: Path) -> None:
    for name in ("benchmark-heldout", "oracle"):
        directory = tmp_path / name
        directory.mkdir()
        (directory / "scorecard.json").write_text(json.dumps(scorecard()), encoding="utf-8")
        with pytest.raises(SystemExit):
            gate.main(["--voice-scorecard", str(directory / "scorecard.json")])
    with pytest.raises(SystemExit):
        gate.main(["--no-such-flag"])


def test_the_command_writes_the_record_to_out_and_refuses_to_overwrite_a_directory(tmp_path: Path, capsys: pytest.CaptureFixture[str]) -> None:
    out = tmp_path / "record.json"
    assert gate.main(["--out", str(out)]) == 2
    assert json.loads(out.read_text(encoding="utf-8"))["outcome"] == "BLOCKED"
    capsys.readouterr()
    with pytest.raises(SystemExit):
        gate.main(["--out", str(tmp_path)])
