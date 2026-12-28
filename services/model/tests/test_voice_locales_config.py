"""VOI-19 (N15), REQ-UND-002: the voice locales are configuration validated against the provider map, and the voice study configuration is data.

Acceptance: "No locale list in code; provider-map validation test". An unknown locale is refused at load (REQ-UND-002 failure behaviour, INV-14).
All data in the tests is SYNTHETIC (AGENT-25).
"""

import ast
import json
from pathlib import Path

import pytest

from noema_model.platform.config import ConfigError
from noema_model.providers.speech import intron_wire
from noema_model.providers.speech.base import Locale
from noema_model.providers.speech.locales import LOCALES, load_locales, load_provider_map
from noema_model.providers.speech.matrix import MATRIX_PATH, parse_matrix
from noema_model.voice import field
from noema_model.voice.study_config import STUDY, load_study_config

MODEL = Path(__file__).resolve().parents[1]
REPO = MODEL.parents[1]
FIVE = ("en-NG", "pcm", "yo", "ha", "ig")
PROVIDER_MAP = {"en-NG": "en", "pcm": "pcm", "yo": "yo", "ha": "ha", "ig": "ig"}


def write(path: Path, document: object) -> Path:
    path.write_text(json.dumps(document), encoding="utf-8")
    return path


def test_the_committed_configuration_keeps_the_five_locales_and_the_vendor_codes() -> None:
    assert LOCALES == FIVE
    assert dict(intron_wire.LOCALE_CODES) == PROVIDER_MAP


def test_a_configured_locale_that_the_provider_map_does_not_support_is_refused(tmp_path: Path) -> None:
    path = write(tmp_path / "locales.json", {"version": 1, "locales": [*FIVE, "fr"]})
    with pytest.raises(ConfigError, match="provider map"):
        load_locales(path, PROVIDER_MAP)


def test_a_provider_map_that_lost_a_configured_locale_is_refused(tmp_path: Path) -> None:
    path = write(tmp_path / "locales.json", {"version": 1, "locales": list(FIVE)})
    with pytest.raises(ConfigError, match="provider map"):
        load_locales(path, {tag: code for tag, code in PROVIDER_MAP.items() if tag != "yo"})


@pytest.mark.parametrize("document", [
    [], {}, {"version": 1}, {"version": 2, "locales": ["pcm"]}, {"version": 1, "locales": []}, {"version": 1, "locales": "pcm"},
    {"version": 1, "locales": ["pcm", "pcm"]}, {"version": 1, "locales": [1]}, {"version": 1, "locales": ["pcm"], "extra": 1},
])
def test_a_malformed_locale_configuration_is_refused(tmp_path: Path, document: object) -> None:
    with pytest.raises(ConfigError):
        load_locales(write(tmp_path / "locales.json", document), PROVIDER_MAP)


@pytest.mark.parametrize("document", [[], {}, {"pcm": ""}, {"pcm": 1}, {"": "pcm"}, {"pcm": "pcm&x=1"}])
def test_a_malformed_provider_map_is_refused(tmp_path: Path, document: object) -> None:
    with pytest.raises(ConfigError):
        load_provider_map(write(tmp_path / "map.json", document))


def test_an_unreadable_file_is_refused(tmp_path: Path) -> None:
    with pytest.raises(ConfigError):
        load_locales(tmp_path / "absent.json", PROVIDER_MAP)
    with pytest.raises(ConfigError):
        load_provider_map(tmp_path / "absent.json")


def test_a_locale_that_is_not_configured_cannot_be_built() -> None:
    assert Locale("pcm") == "pcm" and str(Locale("en-NG")) == "en-NG"
    for tag in ("fr", "en-ng", ""):
        with pytest.raises(ValueError):
            Locale(tag)


@pytest.mark.parametrize("key", ["asr_locales", "tts_locales"])
def test_a_matrix_row_without_a_cell_for_a_configured_locale_is_refused(key: str) -> None:
    document = json.loads(MATRIX_PATH.read_text(encoding="utf-8"))
    del document["providers"][0][key]["yo"]
    with pytest.raises(ConfigError):
        parse_matrix(document)


def test_the_study_configuration_is_data_and_keeps_the_decided_locales() -> None:
    assert STUDY.locales == FIVE and STUDY.pidgin_locale == "pcm"
    assert field.REQUIRED_LOCALES == STUDY.locales


OTHERS = tuple(tag for tag in FIVE if tag != "pcm")


def study_document(**change: object) -> dict[str, object]:
    return {"version": 1, "other_locales": list(OTHERS), "pidgin_locale": "pcm", **change}


def test_the_study_data_names_pidgin_apart_from_the_other_four(tmp_path: Path) -> None:
    study = load_study_config(write(tmp_path / "study.json", study_document()), FIVE)
    assert study.locales == FIVE and study.pidgin_locale == "pcm"  # the five, in the configured order


@pytest.mark.parametrize("change", [
    {"other_locales": [*OTHERS, "fr"]},  # not a configured locale
    {"other_locales": list(OTHERS[:3])},  # fewer than the five of F5 and the noema#349 decision
    {"other_locales": [*OTHERS[:3], OTHERS[0]]},  # a locale named twice
    {"pidgin_locale": "fr"},  # not a configured locale
    {"pidgin_locale": "yo"},  # A963: equal to another study locale, so the Pidgin share floor would count Yoruba
    {"pidgin_locale": "en-NG"},  # A963: the same, English
    {"version": 2},
    {"extra": 1},
])
def test_a_study_configuration_that_is_wrong_or_weaker_is_refused(tmp_path: Path, change: dict[str, object]) -> None:
    with pytest.raises(ConfigError):
        load_study_config(write(tmp_path / "study.json", study_document(**change)), FIVE)


def test_no_configured_locale_is_written_in_code() -> None:
    """The check: no string literal in the service's code equals a configured locale tag. The generated contract types are the one exception: they are written by the code generator from
    the contract schema, not by hand."""
    tags = set(LOCALES)
    found = [f"{path.relative_to(MODEL)}:{node.lineno} {node.value!r}"
             for path in sorted((MODEL / "noema_model").rglob("*.py")) if path.parent.name != "contracts"
             for node in ast.walk(ast.parse(path.read_text(encoding="utf-8")))
             if isinstance(node, ast.Constant) and isinstance(node.value, str) and node.value in tags]
    assert found == []


def test_the_bench_manifest_is_pack_data() -> None:
    assert (REPO / "packs" / "fintech" / "bench" / "manifest.proposed.json").is_file()
    assert not (MODEL / "bench" / "manifest.proposed.json").exists()
