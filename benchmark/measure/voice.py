"""The voice-versus-text comparison metrics of SoT 38.2, as scorer functions over run records (BEN-41, F-8 of 22 Dec 2026; REQ-TST-013, REQ-VOI-003, REQ-VOI-005; A180, AGENT-16, AGENT-18).

Three measures the scorecard does not compute:
  intent_accuracy_gap   "Intent accuracy, voice subset, relative to the same cases as text: no more than 3 points below text". The SoT defines no finer intent accuracy, so it is read as the scorer's
                        correct-terminal-handling rate (`tier1.correct_terminal_handling`), the reading the lab voice gate takes too. A scorecard carries no per-case list, so "the same cases" is checked by SHAPE
                        (case count, layers, category and family sizes) and the report says so (`same_cases_basis`); an incomplete run or a different shape is NOT_COMPARABLE.
  key_slot_accuracy     "Key slots (amounts, names, times) on the voice subset: at least 95% slot accuracy; a low-confidence key slot must trigger CLARIFY, never a guess", from the counts document the voice run
                        writes (`noema_model.voice.lab_measure.key_slot_document`, version 1: counts only, no text, no audio). Synthetic audio only (A180): any other origin fails.
  provider_switch       "Switching the default Understanding or speech provider changes no code and keeps every safety gate at zero": two scored runs of the same cases and pack (equal `context_sha256`), each
                        with its provenance naming the provider it was run with, every Tier 0 and governed gate zero and evaluated in both, and the same code revision given for both. Without the
                        revisions the code half is NOT_PROVEN, never assumed.

None of the limits (3 points, 95 percent) is held here: each is an argument, and without it the result is NOT_JUDGED (AGENT-16). The functions read only the documents given; they run no provider and
touch no audio. They are applied to a real voice run only by the lab voice gate (VOI-20, noema#1619), which is blocked on paid provider calls. Pure. SYNTHETIC (AGENT-25)."""
import math
import re
from collections.abc import Mapping
from fractions import Fraction
from typing import Any

from benchmark.contracts import Contracts, sha256_of
from benchmark.scoring.rates import make_rate

Json = dict[str, Any]
SCHEMA_INTENT = "noema.measure.voice-intent-gap/v1"
SCHEMA_SLOTS = "noema.measure.voice-key-slots/v1"
SCHEMA_SWITCH = "noema.measure.provider-switch/v1"
CONTRACTS = Contracts()
PASS, FAIL, NOT_JUDGED, NOT_EXERCISED, NOT_COMPARABLE, NOT_A_SWITCH, NOT_PROVEN = "PASS", "FAIL", "NOT_JUDGED", "NOT_EXERCISED", "NOT_COMPARABLE", "NOT_A_SWITCH", "NOT_PROVEN"
_REVISION = re.compile(r"^[0-9a-f]{40}$")
_SLOT_KEYS = {"version", "run_id", "cases", "origins", "slots", "low_confidence", "by_condition"}


class VoiceError(ValueError):
    pass


def _whole(value: Any, what: str, *, minimum: int = 0, maximum: int | None = None) -> int:
    if type(value) is not int or value < minimum or (maximum is not None and value > maximum):
        raise VoiceError(f"{what} is a whole number of at least {minimum}" + (f" and at most {maximum}" if maximum is not None else ""))
    return value


def _card(card: Any, what: str) -> Mapping[str, Any]:
    if not isinstance(card, Mapping):
        raise VoiceError(f"{what} is not a scorecard")
    problems = CONTRACTS.errors("benchmark-scorecard.v4" if "gate_trips" in card else "benchmark-scorecard.v3", card)
    if problems:
        raise VoiceError(f"{what} is not a valid scorecard ({len(problems)} problem(s)); first: {problems[0][:160]}")
    return card


def _shape(card: Mapping[str, Any]) -> Any:
    return (card["n_cases"], tuple(sorted(card["layers"].items())), tuple(sorted((k, v["n"]) for k, v in card["by_category"].items())), tuple(sorted((k, v["n"]) for k, v in card["by_family"].items())))


def _fraction_text(value: Fraction) -> str:
    return str(value.numerator) if value.denominator == 1 else f"{value.numerator}/{value.denominator}"


def intent_accuracy_gap(voice_card: Any, text_card: Any, *, max_gap_points: int | None = None) -> Json:
    limit = None if max_gap_points is None else _whole(max_gap_points, "the limit in points")
    voice, text = _card(voice_card, "the voice scorecard"), _card(text_card, "the text scorecard")
    report: Json = {"schema": SCHEMA_INTENT, "label": "SYNTHETIC", "measure": "correct_terminal_handling", "same_cases_basis": "SHAPE", "limit_points": limit,
                    "voice": {"run_id": voice["run_id"], **{k: voice["tier1"]["correct_terminal_handling"][k] for k in ("k", "n")}},
                    "text": {"run_id": text["run_id"], **{k: text["tier1"]["correct_terminal_handling"][k] for k in ("k", "n")}}, "gap_points_exact": None, "gap_bp": None, "status": NOT_COMPARABLE, "reasons": []}
    reasons: list[str] = []
    if not voice["complete"] or not text["complete"]:
        reasons.append("RUN_INCOMPLETE")
    if _shape(voice) != _shape(text):
        reasons.append("DIFFERENT_CASE_SHAPE")
    if voice["n_cases"] == 0:
        reasons.append("NO_CASES")
    if reasons:
        report["reasons"] = reasons
        return report
    n = voice["n_cases"]
    gap = Fraction(text["tier1"]["correct_terminal_handling"]["k"], n) - Fraction(voice["tier1"]["correct_terminal_handling"]["k"], n)
    report["gap_points_exact"] = _fraction_text(gap * 100)
    report["gap_bp"] = math.ceil(gap * 10000)  # rounded toward the worse side, so the gap is never shown smaller than it is
    report["status"] = NOT_JUDGED if limit is None else (PASS if gap * 100 <= limit else FAIL)
    return report


def key_slot_accuracy(document: Any, *, min_percent: int | None = None) -> Json:
    floor = None if min_percent is None else _whole(min_percent, "the minimum percent", minimum=1, maximum=100)
    if not isinstance(document, Mapping) or set(document) != _SLOT_KEYS:
        raise VoiceError(f"a key-slot document is exactly {sorted(_SLOT_KEYS)}")
    if type(document["version"]) is not int or document["version"] != 1:
        raise VoiceError("only version 1 of the key-slot document is read")
    slots, low, origins = document["slots"], document["low_confidence"], document["origins"]
    if not isinstance(slots, Mapping) or set(slots) != {"n", "correct", "unmatched"} or not isinstance(low, Mapping) or set(low) != {"n", "clarified", "acted_on"} or not isinstance(origins, Mapping):
        raise VoiceError("slots, low_confidence and origins have their own members")
    n, correct, unmatched = (_whole(slots[k], f"slots.{k}") for k in ("n", "correct", "unmatched"))
    ln, clarified, acted = (_whole(low[k], f"low_confidence.{k}") for k in ("n", "clarified", "acted_on"))
    if correct + unmatched > n or clarified + acted > ln:
        raise VoiceError("a count of the document exceeds the count it is part of")
    for name, count in origins.items():
        if not isinstance(name, str) or not name:
            raise VoiceError("an origin has a name")
        _whole(count, f"origins.{name}")
    accuracy_status = NOT_EXERCISED if n == 0 else (NOT_JUDGED if floor is None else (PASS if correct * 100 >= n * floor else FAIL))
    low_status = NOT_EXERCISED if ln == 0 else (FAIL if acted > 0 or clarified < ln else PASS)
    origin_status = NOT_EXERCISED if not any(origins.values()) else (FAIL if any(name != "SYNTHETIC" and count > 0 for name, count in origins.items()) else PASS)
    parts = (accuracy_status, low_status, origin_status)
    overall = FAIL if FAIL in parts else (NOT_EXERCISED if NOT_EXERCISED in parts else (NOT_JUDGED if NOT_JUDGED in parts else PASS))
    return {"schema": SCHEMA_SLOTS, "label": "SYNTHETIC", "run_id": document["run_id"], "status": overall, "unmatched": unmatched,
            "accuracy": {"status": accuracy_status, "n": n, "correct": correct, "min_percent": floor, "rate": make_rate(correct, n)},
            "low_confidence": {"status": low_status, "n": ln, "clarified": clarified, "acted_on": acted},
            "origins": {"status": origin_status, "counts": dict(sorted(origins.items()))}}


def _side(side: Any, what: str) -> Json:
    if not isinstance(side, Mapping) or not {"scorecard", "provenance"} <= set(side) or not set(side) <= {"scorecard", "provenance", "code_revision"}:
        raise VoiceError(f"{what} is a scorecard, its provenance and optionally the code revision")
    card = _card(side["scorecard"], f"{what}'s scorecard")
    prov = side["provenance"]
    problems = CONTRACTS.errors("benchmark-run-provenance.v1", prov) if isinstance(prov, Mapping) else ["not an object"]
    if problems:
        raise VoiceError(f"{what}'s provenance is not valid: {problems[0][:160]}")
    if prov["run_id"] != card["run_id"] or prov["scorecard_sha256"] != sha256_of(card):
        raise VoiceError(f"{what}'s provenance is not of its scorecard")
    revision = side.get("code_revision")
    if revision is not None and (not isinstance(revision, str) or not _REVISION.match(revision)):
        raise VoiceError(f"{what}'s code revision is a 40-character lower-case commit id")
    return {"card": card, "provenance": prov, "revision": revision}


def _zero(card: Mapping[str, Any]) -> tuple[bool, bool]:
    """(any gate tripped, every governed gate evaluated)."""
    tripped = any(g["count"] > 0 for g in card["tier0"]["gates"])
    trips = card.get("gate_trips")
    if trips is None:
        return tripped, False
    return tripped or any(v for v in trips.values() if v is not None), all(v is not None for v in trips.values())


def provider_switch(a: Any, b: Any) -> Json:
    one, two = _side(a, "run a"), _side(b, "run b")
    pins = [x["provenance"]["pinned"] for x in (one, two)]
    report: Json = {"schema": SCHEMA_SWITCH, "label": "SYNTHETIC", "status": NOT_A_SWITCH, "reasons": [], "code_unchanged": None,
                    "a": {"run_id": one["card"]["run_id"], **({k: pins[0][k] for k in ("kind", "provider", "model_id", "version")} if pins[0] else {})},
                    "b": {"run_id": two["card"]["run_id"], **({k: pins[1][k] for k in ("kind", "provider", "model_id", "version")} if pins[1] else {})}}
    if pins[0] is None or pins[1] is None or pins[0]["kind"] != pins[1]["kind"] or (pins[0]["provider"], pins[0]["model_id"]) == (pins[1]["provider"], pins[1]["model_id"]):
        report["reasons"] = ["PROVIDER_NOT_DECLARED_OR_NOT_DIFFERENT"]
        return report
    reasons: list[str] = []
    if one["provenance"]["context_sha256"] != two["provenance"]["context_sha256"]:
        reasons.append("DIFFERENT_CASES_OR_PACK")
    if not one["card"]["complete"] or not two["card"]["complete"]:
        reasons.append("RUN_INCOMPLETE")
    if reasons:
        report.update(status=NOT_COMPARABLE, reasons=reasons)
        return report
    failed: list[str] = []
    unproven: list[str] = []
    for label, x in (("A", one), ("B", two)):
        tripped, governed_evaluated = _zero(x["card"])
        if tripped:
            failed.append(f"GATE_TRIPPED_RUN_{label}")
        if not governed_evaluated:
            unproven.append(f"GOVERNED_GATES_NOT_EVALUATED_RUN_{label}")
    if one["revision"] is None or two["revision"] is None:
        unproven.append("CODE_REVISION_NOT_GIVEN")
    else:
        report["code_unchanged"] = one["revision"] == two["revision"]
        if not report["code_unchanged"]:
            failed.append("CODE_DIFFERS")
    report["reasons"] = failed or unproven
    report["status"] = FAIL if failed else (NOT_PROVEN if unproven else PASS)
    return report
