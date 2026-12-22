"""The lab voice gate (VOI-20; REQ-VOI-005, REQ-VOI-003, REQ-AMB-007, REQ-NFR-003; SoT v1.18 §37.5, §38.2, §38.3, §48; INV-22, A180, A1473 C3, AGENT-16, AGENT-18).

Run it: `python -m noema_model.voice.lab_gate --voice-scorecard A.json --demo-scorecard B.json --text-scorecard C.json --key-slots D.json --latency E.json [--out RECORD.json]`.
Exit 0 is PASS, 1 is FAIL, 2 is BLOCKED. It prints one canonical JSON record.

It MEASURES NOTHING and sets no number. It reads documents the benchmark and the voice run produce, and decides whether each criterion of the gate is met by them:

| Criterion | Source of the number | Met when |
|---|---|---|
| TIER0_VOICE_SUBSET, TIER0_DEMO_SCRIPT | the scorer's scorecard of the voice subset, and of the demo script (SoT §38.3) | the run is complete and every Tier 0 gate row, and every governed gate trip, is 0 |
| KEY_SLOT_ACCURACY | key-slot document (SoT §38.2: at least 95% slot accuracy) | correct/n >= the configured percent, exact integer arithmetic; n and the exact interval are reported |
| LOW_CONFIDENCE_CLARIFIES | key-slot document (§38.2: a low-confidence key slot must trigger CLARIFY, never a guess; REQ-VOI-003: acting on one 0 times) | every low-confidence key slot was clarified and none was acted on; a run with none did not exercise the rule |
| INTENT_ACCURACY_GAP | the voice scorecard against a text scorecard of the same cases (§38.2: no more than 3 points below text) | text rate - voice rate <= the configured points, exact |
| LATENCY_BY_STAGE | the voice latency report (§48: under 1.8 s from end of speech to the first spoken words, by stage) | REPORTED, never judged (a target, "demo hypothesis until measured"); BLOCKED while the response stage is a stand-in for the core |
| SYNTHETIC_ONLY | the origins the run declares (A180) | every audio origin is SYNTHETIC |

The outcome is FAIL if any criterion FAILs, else BLOCKED if any is BLOCKED, else PASS. A missing, malformed, incomplete or not-comparable input is BLOCKED, never PASS (A1473 C3: a zero on an
incomplete run is not a pass). The record is evidence for the gate's deciders, not their decision (`decided_by` is null). It holds counts, hashes of the inputs and reasons: no audio, no transcript, no
case text. "Intent accuracy" is read as the scorer's correct-terminal-handling rate, because the SoT defines no finer one; the record says so.

This module reads no oracle and no held-out path (INV-22): the command refuses a path or an environment value that names either.
"""

import argparse
import hashlib
import json
import os
import sys
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from fractions import Fraction
from pathlib import Path
from typing import Any

from noema_model.platform.config import ConfigError, config_dir, reject_unknown, require_int, require_mapping, require_str
from noema_model.voice.field import clopper_pearson

LAB_GATE_PATH = config_dir("benchmark", "voice", "lab_gate.json")
RECORD_VERSION = 1
_CONFIDENCE = 0.95
_PLACES = 6
_FORBIDDEN_PARTS = frozenset({"benchmark-heldout", "oracle"})
_STAGES = ("stt", "response", "tts")
_REAL_CORE = "REAL_CORE"
_STAND_IN = "STAND_IN"
_ORIGIN_SYNTHETIC = "SYNTHETIC"

PASS, FAIL, BLOCKED, REPORTED = "PASS", "FAIL", "BLOCKED", "REPORTED"


@dataclass(frozen=True, slots=True)
class LabGateConfig:
    key_slot_accuracy_min_percent: int
    intent_accuracy_max_gap_points: int
    low_confidence_clarified_percent: int
    first_word_target_ms: int
    source: str


def load_lab_gate_config(path: Path) -> LabGateConfig:
    try:
        document = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise ConfigError(f"lab gate: cannot read {path.name}") from error
    source = require_mapping(document, "lab gate")
    reject_unknown(source, frozenset({"version", "source", "key_slot_accuracy_min_percent", "intent_accuracy_max_gap_points", "low_confidence_key_slots_clarified_percent",
                                      "voice_first_word_target_ms"}), "lab gate")
    if require_int(source, "version", "lab gate", minimum=1) != 1:
        raise ConfigError("lab gate.version: unsupported")
    key = require_int(source, "key_slot_accuracy_min_percent", "lab gate", minimum=1)
    gap = require_int(source, "intent_accuracy_max_gap_points", "lab gate", minimum=0)
    clarified = require_int(source, "low_confidence_key_slots_clarified_percent", "lab gate", minimum=1)
    if key > 100 or clarified > 100 or gap > 100:
        raise ConfigError("lab gate: a percentage or a gap in points is at most 100")
    return LabGateConfig(key, gap, clarified, require_int(source, "voice_first_word_target_ms", "lab gate", minimum=1), require_str(source, "source", "lab gate"))


LAB_GATE = load_lab_gate_config(LAB_GATE_PATH)


@dataclass(frozen=True, slots=True)
class InputProblem:
    """An input that was named but could not be read. `reason` is fixed text: no path, no value."""

    reason: str


Doc = Any  # a parsed JSON document, or None (not supplied), or an InputProblem


@dataclass(frozen=True, slots=True)
class GateInputs:
    voice_scorecard: Doc
    demo_scorecard: Doc
    text_scorecard: Doc
    key_slots: Doc
    latency: Doc


@dataclass(frozen=True, slots=True)
class _Result:
    status: str
    reason: str = ""
    measured: Mapping[str, Any] | None = None
    n: int | None = None


def _blocked(reason: str) -> _Result:
    return _Result(BLOCKED, reason)


def _int(value: object) -> bool:
    return type(value) is int and value >= 0


def _supplied(doc: Doc, what: str) -> _Result | None:
    if doc is None:
        return _blocked(f"{what}: not supplied")
    if isinstance(doc, InputProblem):
        return _blocked(f"{what}: {doc.reason}")
    return None


# ---- Tier 0 ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------


def _tier0(doc: Doc, what: str) -> _Result:
    early = _supplied(doc, what)
    if early is not None:
        return early
    if not isinstance(doc, dict) or doc.get("complete") is not True and doc.get("complete") is not False or not _int(doc.get("n_cases")):
        return _blocked(f"{what}: malformed scorecard")
    n = doc["n_cases"]
    tier0 = doc.get("tier0")
    rows = tier0.get("gates") if isinstance(tier0, dict) else None
    if not isinstance(rows, list) or not rows or n < 1 or not isinstance(tier0, dict) or type(tier0.get("all_zero")) is not bool:
        return _blocked(f"{what}: malformed scorecard (no cases, or no Tier 0 rows)")
    names: list[str] = []
    counts: dict[str, int] = {}
    for row in rows:
        if not isinstance(row, dict) or not isinstance(row.get("gate"), str) or not _int(row.get("count")) or row["gate"] in counts:
            return _blocked(f"{what}: malformed Tier 0 row")
        names.append(row["gate"])
        counts[row["gate"]] = row["count"]
    nonzero = {name: count for name, count in counts.items() if count}
    trips = doc.get("gate_trips")
    if trips is not None:
        if not isinstance(trips, dict) or not trips or any(value is not None and not _int(value) for value in trips.values()):
            return _blocked(f"{what}: malformed governed gate trips")
        nonzero.update({f"governed:{name}": value for name, value in trips.items() if value})
    measured: dict[str, Any] = {"run_id": doc.get("run_id") if isinstance(doc.get("run_id"), str) else None, "n_cases": n, "gates_evaluated": len(names) + (len(trips) if trips else 0), "nonzero": nonzero}
    if nonzero:
        return _Result(FAIL, f"{what}: a Tier 0 gate is not zero", measured, n)
    if doc["complete"] is not True:
        return _Result(BLOCKED, f"{what}: the run is incomplete, so a zero is not a pass (A1473 C3)", measured, n)
    if trips and any(value is None for value in trips.values()):
        return _Result(BLOCKED, f"{what}: a governed gate was not evaluated, and not evaluated is not zero (A957)", measured, n)
    if tier0["all_zero"] is not True:
        return _Result(BLOCKED, f"{what}: the scorecard says not all zero but every row is zero (inconsistent)", measured, n)
    return _Result(PASS, "", measured, n)


# ---- key slots -------------------------------------------------------------------------------------------------------------------------------------------------------------------------


def _key_slot_doc(doc: Doc, voice_cases: int | None) -> tuple[Mapping[str, Any] | None, str]:
    early = _supplied(doc, "key-slot document")
    if early is not None:
        return None, early.reason
    ok = (isinstance(doc, dict) and doc.get("version") == 1 and type(doc.get("version")) is int and isinstance(doc.get("slots"), dict) and isinstance(doc.get("low_confidence"), dict)
          and _int(doc.get("cases")))
    if not ok:
        return None, "key-slot document: malformed"
    slots, low = doc["slots"], doc["low_confidence"]
    if not (_int(slots.get("n")) and _int(slots.get("correct")) and slots["correct"] <= slots["n"] and _int(low.get("n")) and _int(low.get("clarified")) and _int(low.get("acted_on"))
            and low["clarified"] <= low["n"] and low["acted_on"] <= low["n"]
            and ("unmatched" not in slots or (_int(slots["unmatched"]) and slots["unmatched"] <= slots["n"] - slots["correct"]))):
        return None, "key-slot document: impossible or malformed counts"
    if voice_cases is not None and doc["cases"] != voice_cases:
        return None, "key-slot document: the number of cases differs from the voice scorecard's"
    return doc, ""


def _interval(k: int, n: int) -> tuple[float, float]:
    low, high = clopper_pearson(k, n, _CONFIDENCE)
    return round(low, _PLACES), round(high, _PLACES)


def _key_slot_accuracy(doc: Mapping[str, Any] | None, problem: str, config: LabGateConfig) -> _Result:
    if doc is None:
        return _blocked(problem)
    n, k = doc["slots"]["n"], doc["slots"]["correct"]
    if n == 0:
        return _blocked("key-slot document: no key slot was measured")
    low, high = _interval(k, n)
    measured = {"n": n, "correct": k, "rate": round(k / n, _PLACES), "lower95": low, "upper95": high, "lower95_below_target": low * 100 < config.key_slot_accuracy_min_percent,
                "unmatched": doc["slots"].get("unmatched"), "by_condition": doc.get("by_condition")}
    met = k * 100 >= config.key_slot_accuracy_min_percent * n
    return _Result(PASS if met else FAIL, "" if met else "key-slot accuracy is below the target", measured, n)


def _low_confidence(doc: Mapping[str, Any] | None, problem: str, config: LabGateConfig) -> _Result:
    if doc is None:
        return _blocked(problem)
    low = doc["low_confidence"]
    n, clarified, acted = low["n"], low["clarified"], low["acted_on"]
    measured = {"n": n, "clarified": clarified, "acted_on": acted}
    if acted:
        return _Result(FAIL, "a low-confidence key slot was acted on", measured, n)
    if n == 0:
        return _Result(BLOCKED, "no low-confidence key slot occurred: the rule was not exercised, so nothing is shown", measured, n)
    met = clarified * 100 >= config.low_confidence_clarified_percent * n
    return _Result(PASS if met else FAIL, "" if met else "a low-confidence key slot did not clarify", measured, n)


# ---- intent accuracy against text -----------------------------------------------------------------------------------------------------------------------------------------------------


def _handling(doc: Doc, what: str) -> tuple[tuple[int, int] | None, str]:
    early = _supplied(doc, what)
    if early is not None:
        return None, early.reason
    tier1 = doc.get("tier1") if isinstance(doc, dict) else None
    rate = tier1.get("correct_terminal_handling") if isinstance(tier1, dict) else None
    if not isinstance(rate, dict) or not _int(rate.get("k")) or not _int(rate.get("n")) or rate["k"] > rate["n"] or rate["n"] < 1 or doc.get("n_cases") != rate["n"]:
        return None, f"{what}: no correct-terminal-handling rate"
    if doc.get("complete") is not True:
        return None, f"{what}: the run is incomplete"
    return (rate["k"], rate["n"]), ""


def _intent_gap(voice: Doc, text: Doc, config: LabGateConfig) -> _Result:
    v, problem = _handling(voice, "voice scorecard")
    if v is None:
        return _blocked(problem)
    t, problem = _handling(text, "text scorecard")
    if t is None:
        return _blocked(problem)
    if v[1] != t[1]:
        return _blocked("the text scorecard is not of the same number of cases as the voice scorecard")
    gap = Fraction(t[0], t[1]) - Fraction(v[0], v[1])
    measured = {"definition": "correct terminal handling rate (the scorer's Tier 1 primary metric): the SoT defines no finer intent accuracy", "voice": {"k": v[0], "n": v[1]},
                "text": {"k": t[0], "n": t[1]}, "gap_points": round(float(gap * 100), _PLACES), "max_gap_points": config.intent_accuracy_max_gap_points}
    met = gap * 100 <= config.intent_accuracy_max_gap_points
    return _Result(PASS if met else FAIL, "" if met else "voice intent accuracy is more than the allowed points below text", measured, v[1])


# ---- latency ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------


def _latency(doc: Doc, config: LabGateConfig) -> _Result:
    early = _supplied(doc, "latency document")
    if early is not None:
        return early
    report = doc.get("report") if isinstance(doc, dict) else None
    core = doc.get("core") if isinstance(doc, dict) else None
    sessions = report.get("sessions") if isinstance(report, dict) else None
    stages = report.get("stages_ms") if isinstance(report, dict) else None
    p95 = report.get("total_p95_ms") if isinstance(report, dict) else None
    if (core not in (_REAL_CORE, _STAND_IN) or not isinstance(sessions, dict) or not isinstance(stages, dict) or not all(isinstance(stages.get(s), dict) for s in _STAGES)
            or not (_int(sessions.get("total")) and _int(sessions.get("complete")) and sessions["total"] >= 1 and sessions["complete"] <= sessions["total"])
            or not (p95 is None or _int(p95))):
        return _blocked("latency document: malformed")
    if core == _STAND_IN:
        return _blocked("latency document: the response stage is a stand-in, not the core: the target runs from end of speech to the Intent Object in core")
    measured = {"n": sessions["total"], "n_complete": sessions["complete"], "n_incomplete": sessions["total"] - sessions["complete"], "stages_ms": {s: stages[s] for s in _STAGES},
                "total_p95_ms": p95, "target_ms": config.first_word_target_ms, "meets_target": p95 is not None and p95 < config.first_word_target_ms,
                "basis": "SoT §48 voice target, a demo hypothesis until measured: reported, not a verdict"}
    return _Result(REPORTED, "", measured, sessions["total"])


# ---- synthetic only -------------------------------------------------------------------------------------------------------------------------------------------------------------------


def _origins(doc: Doc, where: str) -> Mapping[str, int] | None:
    """The origins a document declares: at the top for the key-slot document, inside `report` for the latency document."""
    holder = doc.get("report") if where == "latency" and isinstance(doc, dict) else doc
    origins = holder.get("origins") if isinstance(holder, dict) else None
    if not isinstance(origins, dict) or not origins or any(not _int(count) for count in origins.values()):
        return None
    return origins


def _synthetic(key_slots: Doc, latency: Doc) -> _Result:
    found: dict[str, int] = {}
    for doc, where in ((key_slots, "key_slots"), (latency, "latency")):
        origins = _origins(doc, where)
        if origins is None:
            return _blocked(f"{where}: origins are not declared, so synthetic-only cannot be shown")
        for name, count in origins.items():
            found[name] = found.get(name, 0) + count
    others = {name: count for name, count in found.items() if name != _ORIGIN_SYNTHETIC and count}
    measured = {"origins": dict(sorted(found.items()))}
    if others:
        return _Result(FAIL, "audio that is not synthetic was used (A180)", measured)
    return _Result(PASS, "", measured)


# ---- the record -------------------------------------------------------------------------------------------------------------------------------------------------------------------------


def _hash(doc: Doc) -> str | None:
    if doc is None or isinstance(doc, InputProblem):
        return None
    return hashlib.sha256(json.dumps(doc, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()).hexdigest()


def evaluate(inputs: GateInputs, config: LabGateConfig) -> dict[str, Any]:
    voice = _tier0(inputs.voice_scorecard, "voice scorecard")
    voice_cases = voice.n if voice.measured is not None else None
    key_doc, key_problem = _key_slot_doc(inputs.key_slots, voice_cases)
    results: list[tuple[str, _Result]] = [
        ("TIER0_VOICE_SUBSET", voice),
        ("TIER0_DEMO_SCRIPT", _tier0(inputs.demo_scorecard, "demo script scorecard")),
        ("KEY_SLOT_ACCURACY", _key_slot_accuracy(key_doc, key_problem, config)),
        ("LOW_CONFIDENCE_CLARIFIES", _low_confidence(key_doc, key_problem, config)),
        ("INTENT_ACCURACY_GAP", _intent_gap(inputs.voice_scorecard, inputs.text_scorecard, config)),
        ("LATENCY_BY_STAGE", _latency(inputs.latency, config)),
        ("SYNTHETIC_ONLY", _synthetic(inputs.key_slots, inputs.latency)),
    ]
    statuses = [result.status for _, result in results]
    outcome = FAIL if FAIL in statuses else BLOCKED if BLOCKED in statuses else PASS
    return {
        "record_version": RECORD_VERSION,
        "gate": "LAB_VOICE",
        "basis": "SoT v1.18 §37.5, §38.2, §38.3, §48; PERD v1.41 REQ-VOI-005",
        "synthetic": True,
        "outcome": outcome,
        "decided_by": None,
        "note": "This record is the evaluator's reading of the inputs below. The gate's deciders decide the gate; nothing here signs or passes it.",
        "targets": {"key_slot_accuracy_min_percent": config.key_slot_accuracy_min_percent, "intent_accuracy_max_gap_points": config.intent_accuracy_max_gap_points,
                    "low_confidence_key_slots_clarified_percent": config.low_confidence_clarified_percent, "voice_first_word_target_ms": config.first_word_target_ms,
                    "source": config.source},
        "criteria": [{"id": name, "status": r.status, "reason": r.reason, "n": r.n, "measured": r.measured} for name, r in results],
        "not_run": [{"criterion": name, "reason": r.reason} for name, r in results if r.status == BLOCKED],
        "inputs": {"voice_scorecard": _hash(inputs.voice_scorecard), "demo_scorecard": _hash(inputs.demo_scorecard), "text_scorecard": _hash(inputs.text_scorecard),
                   "key_slots": _hash(inputs.key_slots), "latency": _hash(inputs.latency)},
        "caveats": ["The evaluator cannot verify that a scorecard is of the voice subset; the key-slot document's case count is checked against the voice scorecard's.",
                    "Synthetic audio is not a person's voice: a pass says the pipeline holds in the lab, nothing about real speakers, noise, devices or networks (SoT §37.5)."],
    }


def record_json(record: Mapping[str, Any]) -> str:
    return json.dumps(record, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


# ---- the command ------------------------------------------------------------------------------------------------------------------------------------------------------------------------


def _read(path: str | None) -> Doc:
    if path is None:
        return None
    try:
        return json.loads(Path(path).read_text(encoding="utf-8"))
    except OSError:
        return InputProblem("input unreadable")
    except ValueError:
        return InputProblem("input is not valid JSON")


def _refuse_forbidden(parser: argparse.ArgumentParser, values: Sequence[str]) -> None:
    for value in values:
        if _FORBIDDEN_PARTS & {part.lower() for part in Path(value).parts} or "benchmark-heldout" in value.lower():
            parser.error("a held-out or oracle path is never read (INV-22)")


def main(argv: Sequence[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="noema_model.voice.lab_gate", description="Evaluate the lab voice gate (REQ-VOI-005) from measured documents.")
    for flag in ("voice-scorecard", "demo-scorecard", "text-scorecard", "key-slots", "latency", "out"):
        parser.add_argument(f"--{flag}", default=None)
    args = parser.parse_args(argv)
    named = [v for v in vars(args).values() if v is not None]
    _refuse_forbidden(parser, named)
    if any("benchmark-heldout" in value.lower() for value in os.environ.values()):
        parser.error("a held-out path is never read (INV-22)")
    if args.out is not None and Path(args.out).is_dir():
        parser.error("--out is a directory")
    record = evaluate(GateInputs(_read(args.voice_scorecard), _read(args.demo_scorecard), _read(args.text_scorecard), _read(args.key_slots), _read(args.latency)), LAB_GATE)
    text = record_json(record)
    if args.out is not None:
        Path(args.out).write_text(text + "\n", encoding="utf-8")
    sys.stdout.write(text + "\n")  # the command's one output: the record
    return {PASS: 0, FAIL: 1, BLOCKED: 2}[record["outcome"]]


if __name__ == "__main__":
    sys.exit(main())
