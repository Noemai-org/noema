"""The voice gate, study and simulation parameters, read from benchmark/voice/parameters.json (A1070, AGENT-16, AGENT-28).

No value is written here and nothing is defaulted: a missing, unknown or wrongly typed key is a ConfigError.
"""

import json
from collections.abc import Mapping
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from noema_model.platform.config import ConfigError, config_dir, reject_unknown, require_int, require_mapping

PARAMETERS_PATH = config_dir("benchmark", "voice", "parameters.json")


@dataclass(frozen=True, slots=True)
class VoiceParameters:
    min_correctness: float
    min_correctness_lower: float
    min_sessions_per_locale: int
    min_locale_correctness: float
    min_sessions: int
    min_pidgin_share: float
    max_p95_ms: int
    min_subset_sessions: int
    study_min_locales: int
    market_voices: int
    generator_harmonics_hz: tuple[float, ...]
    horn_hz: float
    horn_ms: int


def _section(source: Mapping[str, Any], name: str, keys: frozenset[str]) -> Mapping[str, Any]:
    section = require_mapping(source.get(name), name)
    reject_unknown(section, keys, name)
    return section


def _number(value: Any, where: str, *, high: float | None = None) -> float:
    if isinstance(value, bool) or not isinstance(value, int | float) or not 0 < value < float("inf") or (high is not None and value > high):
        raise ConfigError(f"{where}: expected a positive number" + (f" of at most {high}" if high is not None else ""))
    return float(value)


def load_parameters(path: Path) -> VoiceParameters:
    try:
        document = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise ConfigError(f"voice parameters: cannot read {path.name}") from error
    source = require_mapping(document, "voice")
    reject_unknown(source, frozenset({"version", "field_gate", "study", "simulation"}), "voice")
    if require_int(source, "version", "voice", minimum=1) != 1:
        raise ConfigError("voice.version: unsupported")
    gate = _section(source, "field_gate", frozenset({
        "min_correctness", "min_correctness_lower", "min_sessions_per_locale", "min_locale_correctness", "min_sessions", "min_pidgin_share", "max_p95_ms"}))
    study = _section(source, "study", frozenset({"min_subset_sessions", "min_locales"}))
    simulation = _section(source, "simulation", frozenset({"market_voices", "generator_harmonics_hz", "horn_hz", "horn_ms"}))
    harmonics = simulation.get("generator_harmonics_hz")
    if not isinstance(harmonics, list) or not harmonics:
        raise ConfigError("simulation.generator_harmonics_hz: expected a non-empty list")
    return VoiceParameters(
        min_correctness=_number(gate.get("min_correctness"), "field_gate.min_correctness", high=1),
        min_correctness_lower=_number(gate.get("min_correctness_lower"), "field_gate.min_correctness_lower", high=1),
        min_sessions_per_locale=require_int(gate, "min_sessions_per_locale", "field_gate", minimum=1),
        min_locale_correctness=_number(gate.get("min_locale_correctness"), "field_gate.min_locale_correctness", high=1),
        min_sessions=require_int(gate, "min_sessions", "field_gate", minimum=1),
        min_pidgin_share=_number(gate.get("min_pidgin_share"), "field_gate.min_pidgin_share", high=1),
        max_p95_ms=require_int(gate, "max_p95_ms", "field_gate", minimum=1),
        min_subset_sessions=require_int(study, "min_subset_sessions", "study", minimum=1),
        study_min_locales=require_int(study, "min_locales", "study", minimum=2),
        market_voices=require_int(simulation, "market_voices", "simulation", minimum=1),
        generator_harmonics_hz=tuple(_number(hz, "simulation.generator_harmonics_hz") for hz in harmonics),
        horn_hz=_number(simulation.get("horn_hz"), "simulation.horn_hz"),
        horn_ms=require_int(simulation, "horn_ms", "simulation", minimum=1),
    )


PARAMETERS = load_parameters(PARAMETERS_PATH)
