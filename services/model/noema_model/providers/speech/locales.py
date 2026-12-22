"""The voice locales, read from locales.json and validated against the provider map (VOI-19, N15, REQ-UND-002, INV-14).

No locale is written in code. Both files are deployment config in `deploy/speech/` (A1070). `locales.json` is the configured list, in the order reports use; `intron_locales.json` is the provider map: each locale the adapter supports and the
code its wire takes (docs/voice/intron-docs-notes-DRAFT.md). A configured locale the provider map does not support is refused at load, and nothing is defaulted. The capability
matrix is checked against the same list (matrix.py): every row has a cell for every configured locale and no other.
"""

import json
import re
from collections.abc import Mapping
from pathlib import Path
from types import MappingProxyType

from noema_model.platform.config import ConfigError, config_dir, reject_unknown, require_int, require_mapping

LOCALES_PATH = config_dir("deploy", "speech", "locales.json")
PROVIDER_MAP_PATH = config_dir("deploy", "speech", "intron_locales.json")
_CODE = re.compile(r"[A-Za-z]+(-[A-Za-z]+)*")  # a tag or a vendor code is put into a URL: letters and hyphens only


def _read(path: Path) -> object:
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise ConfigError(f"locales: cannot read {path.name}") from error


def _is_code(value: object) -> bool:
    return isinstance(value, str) and _CODE.fullmatch(value) is not None


def load_provider_map(path: Path) -> Mapping[str, str]:
    source = require_mapping(_read(path), "provider_map")
    if not source or not all(_is_code(tag) and _is_code(code) for tag, code in source.items()):
        raise ConfigError("provider_map: expected locale tags, each with the provider's code")
    return MappingProxyType(dict(source))


def load_locales(path: Path, provider_map: Mapping[str, str]) -> tuple[str, ...]:
    source = require_mapping(_read(path), "locales")
    reject_unknown(source, frozenset({"version", "locales"}), "locales")
    if require_int(source, "version", "locales", minimum=1) != 1:
        raise ConfigError("locales.version: unsupported")
    tags = source.get("locales")
    if not isinstance(tags, list) or not tags or not all(_is_code(tag) for tag in tags) or len(set(tags)) != len(tags):
        raise ConfigError("locales.locales: expected a non-empty list of distinct locale tags")
    unsupported = [tag for tag in tags if tag not in provider_map]
    if unsupported:
        raise ConfigError(f"locales.locales: not supported by the provider map: {unsupported}")
    return tuple(tags)


PROVIDER_MAP = load_provider_map(PROVIDER_MAP_PATH)
LOCALES = load_locales(LOCALES_PATH, PROVIDER_MAP)
