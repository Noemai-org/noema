"""The configuration of the voice study, read from benchmark/voice/study_config.json (VOI-19, N15): which locales the study and the field gate require, and which one is Pidgin.

No floor or threshold moves here: they stay where they were (field.py, study.py). The set may not be weakened by editing the data: every locale must be a configured one, and fewer
than the five of Founder decision F5 and the decision on noema#349 are refused. The Pidgin locale is named apart from the other four and may not equal one of them (A963), so the
share floor cannot be pointed at another language by editing one value; which tag is Pidgin is pinned by the tests, not written here.
"""

import json
from collections.abc import Sequence
from dataclasses import dataclass
from pathlib import Path

from noema_model.platform.config import ConfigError, config_dir, reject_unknown, require_int, require_mapping, require_str
from noema_model.providers.speech.locales import LOCALES
from noema_model.voice.parameters import PARAMETERS

STUDY_PATH = config_dir("benchmark", "voice", "study_config.json")
MIN_STUDY_LOCALES = PARAMETERS.study_min_locales  # F5 and the noema#349 decision: Pidgin and four others


@dataclass(frozen=True, slots=True)
class StudyConfig:
    locales: tuple[str, ...]
    pidgin_locale: str


def load_study_config(path: Path, configured: Sequence[str]) -> StudyConfig:
    try:
        document = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise ConfigError(f"study: cannot read {path.name}") from error
    source = require_mapping(document, "study")
    reject_unknown(source, frozenset({"version", "other_locales", "pidgin_locale"}), "study")
    if require_int(source, "version", "study", minimum=1) != 1:
        raise ConfigError("study.version: unsupported")
    others = source.get("other_locales")
    if not isinstance(others, list) or not all(isinstance(tag, str) and tag in configured for tag in others):
        raise ConfigError("study.other_locales: expected a list of configured locales")
    if len(set(others)) != len(others) or len(others) < MIN_STUDY_LOCALES - 1:
        raise ConfigError(f"study.other_locales: expected at least {MIN_STUDY_LOCALES - 1} distinct locales")
    pidgin = require_str(source, "pidgin_locale", "study")
    if pidgin not in configured:
        raise ConfigError("study.pidgin_locale: not a configured locale")
    if pidgin in others:
        raise ConfigError("study.pidgin_locale: equal to another study locale (A963)")
    return StudyConfig(tuple(tag for tag in configured if tag == pidgin or tag in others), pidgin)


STUDY = load_study_config(STUDY_PATH, LOCALES)
