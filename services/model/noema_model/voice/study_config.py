"""The configuration of the voice study, read from study_config.json (VOI-19, N15): which locales the study and the field gate require, and which one is Pidgin.

No floor or threshold moves here: they stay where they were (field.py, study.py). The set may not be weakened by editing the data: every locale must be a configured one, and fewer
than the five of Founder decision F5 and the decision on noema#349 are refused.
"""

import json
from collections.abc import Sequence
from dataclasses import dataclass
from pathlib import Path

from noema_model.platform.config import ConfigError, reject_unknown, require_int, require_mapping, require_str
from noema_model.providers.speech.locales import LOCALES

STUDY_PATH = Path(__file__).with_name("study_config.json")
MIN_STUDY_LOCALES = 5  # F5 and the noema#349 decision: Pidgin and four others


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
    reject_unknown(source, frozenset({"version", "locales", "pidgin_locale"}), "study")
    if require_int(source, "version", "study", minimum=1) != 1:
        raise ConfigError("study.version: unsupported")
    tags = source.get("locales")
    if not isinstance(tags, list) or not all(isinstance(tag, str) and tag in configured for tag in tags):
        raise ConfigError("study.locales: expected a list of configured locales")
    if len(set(tags)) != len(tags) or len(tags) < MIN_STUDY_LOCALES:
        raise ConfigError(f"study.locales: expected at least {MIN_STUDY_LOCALES} distinct locales")
    pidgin = require_str(source, "pidgin_locale", "study")
    if pidgin not in tags:
        raise ConfigError("study.pidgin_locale: not one of the study's locales")
    return StudyConfig(tuple(tags), pidgin)


STUDY = load_study_config(STUDY_PATH, LOCALES)
