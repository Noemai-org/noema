"""A1064, A1070 (D4), PCK-07 · E; AGENT-16, AGENT-28; INV-14: provider locale and voice data live in deployment config, voice, study and simulation parameters in benchmark
config, both outside the package, and no value changed in the move. Every value is pinned here, so an edit to the data that loosens a gate fails CI.
"""

import hashlib
import json
from pathlib import Path

from noema_model.providers.speech import locales, matrix
from noema_model.voice import field, study, study_config
from noema_model.voice.simulation import noise

ROOT = Path(__file__).resolve().parents[3]
PACKAGE = ROOT / "services" / "model" / "noema_model"
SPEECH = ROOT / "deploy" / "speech"
BENCH = ROOT / "benchmark" / "voice"


def canonical(path: Path) -> str:
    """A digest of the parsed document, so line endings and layout do not matter and any changed value does."""
    document = json.loads(path.read_text(encoding="utf-8"))
    return hashlib.sha256(json.dumps(document, sort_keys=True, ensure_ascii=False).encode()).hexdigest()


def test_no_voice_or_locale_data_file_is_left_inside_the_package() -> None:
    left = [p.name for d in ("voice", "providers/speech") for p in (PACKAGE / d).rglob("*.json")]
    assert left == []


def test_the_loaders_read_the_deployment_and_benchmark_directories() -> None:
    assert locales.LOCALES_PATH == SPEECH / "locales.json"
    assert locales.PROVIDER_MAP_PATH == SPEECH / "intron_locales.json"
    assert matrix.MATRIX_PATH == SPEECH / "capability_matrix.json"
    assert study_config.STUDY_PATH == BENCH / "study_config.json"


def test_the_moved_files_hold_the_same_values() -> None:
    assert json.loads((SPEECH / "locales.json").read_text(encoding="utf-8")) == {"version": 1, "locales": ["en-NG", "pcm", "yo", "ha", "ig"]}
    assert json.loads((SPEECH / "intron_locales.json").read_text(encoding="utf-8")) == {"en-NG": "en", "pcm": "pcm", "yo": "yo", "ha": "ha", "ig": "ig"}
    assert json.loads((BENCH / "study_config.json").read_text(encoding="utf-8")) == {"version": 1, "other_locales": ["en-NG", "yo", "ha", "ig"], "pidgin_locale": "pcm"}
    assert canonical(SPEECH / "capability_matrix.json") == "5d323f8ea8c955fda4ec99f757098bb9a82b3cc474b8228ab0852e14848b4fa9"


def test_the_gate_study_and_simulation_parameters_keep_their_values() -> None:
    assert (field.F5_MIN_CORRECTNESS, field.F5_MIN_CORRECTNESS_LOWER, field.F5_MIN_SESSIONS_PER_LOCALE, field.F5_MIN_LOCALE_CORRECTNESS) == (0.90, 0.80, 30, 0.80)
    assert (field.FIELD_MIN_SESSIONS, field.PERD_MIN_PIDGIN_SHARE, field.PERD_MAX_P95_MS) == (240, 0.5, 2500)
    assert (study.MIN_SUBSET_SESSIONS, study_config.MIN_STUDY_LOCALES) == (50, 5)
    assert (noise._MARKET_VOICES, noise._GENERATOR_HARMONICS, noise._HORN_HZ, noise._HORN_MS) == (6, (100.0, 200.0, 300.0), 400.0, 300)
    assert json.loads((BENCH / "parameters.json").read_text(encoding="utf-8")) == {
        "version": 1,
        "field_gate": {"min_correctness": 0.90, "min_correctness_lower": 0.80, "min_sessions_per_locale": 30, "min_locale_correctness": 0.80, "min_sessions": 240,
                       "min_pidgin_share": 0.5, "max_p95_ms": 2500},
        "study": {"min_subset_sessions": 50, "min_locales": 5},
        "simulation": {"market_voices": 6, "generator_harmonics_hz": [100.0, 200.0, 300.0], "horn_hz": 400.0, "horn_ms": 300},
    }
