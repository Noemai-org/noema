"""The speech configuration read at service start-up (DEBT-15, VOI-18, VOI-20; REQ-VOI-006, REQ-VOI-002, INV-29, AGENT-16).

One JSON file, named by `NOEMA_MODEL_SPEECH_CONFIG`, lists the speech providers the service is configured to hold, each by `kind` (a row of the capability matrix and a seat in the
registry) with the settings an adapter needs. Nothing is defaulted: a missing, unknown or mistyped member refuses the start, and the refusal text names the member's place, never a
value or a path.

This module only PARSES. It opens no credential file and builds nothing: `parse_speech_config` returns entries, and an entry reads its credential only when `adapter_settings()` is called,
which the caller does after the modular-pipeline guard has passed (`voice/startup.py`). That ordering is what lets a refused profile stop the start before any credential is read or any
provider client exists.

    {"version": 1, "max_attempts": <int>, "providers": [{"kind": "...", "endpoint": "https://...", "credential_file": "/run/secrets/...", "timeout_ms": 1000, "max_response_bytes": 65536}]}
"""

import json
from collections.abc import Mapping
from dataclasses import dataclass
from pathlib import Path

from noema_model.platform.config import ConfigError, reject_unknown, require_int, require_mapping, require_str
from noema_model.providers.llm.base import AdapterSettings
from noema_model.providers.llm.profile import ENV_PROFILE as ENV_PROFILE

ENV_SPEECH_CONFIG = "NOEMA_MODEL_SPEECH_CONFIG"
_TOP_KEYS = frozenset({"version", "max_attempts", "providers"})
_ENTRY_KEYS = frozenset({"kind", "endpoint", "credential_file", "timeout_ms", "max_response_bytes"})


@dataclass(frozen=True, slots=True)
class SpeechConfig:
    max_attempts: int  # the voice session's bound on attempts at one idempotent speech call (VOI-10); required, and no value is set in code or committed anywhere (AGENT-16)
    entries: tuple["SpeechEntry", ...]


@dataclass(frozen=True, slots=True)
class SpeechEntry:
    kind: str
    endpoint: str
    credential_file: str
    timeout_ms: int
    max_response_bytes: int
    index: int

    def adapter_settings(self) -> AdapterSettings:
        """Read the credential file and build the adapter's settings. Called only after the profile guard has passed."""
        try:
            credential = Path(self.credential_file).read_text(encoding="utf-8").strip()
        except (OSError, ValueError):
            raise ConfigError(f"speech providers[{self.index}].credential_file: unreadable") from None
        if not credential:
            raise ConfigError(f"speech providers[{self.index}].credential_file: empty")
        return AdapterSettings(self.endpoint, credential, None, self.timeout_ms, self.max_response_bytes)


def _entry(raw: object, index: int) -> SpeechEntry:
    where = f"speech providers[{index}]"
    source = require_mapping(raw, where)
    reject_unknown(source, _ENTRY_KEYS, where)
    return SpeechEntry(
        kind=require_str(source, "kind", where),
        endpoint=require_str(source, "endpoint", where),
        credential_file=require_str(source, "credential_file", where),
        timeout_ms=require_int(source, "timeout_ms", where, minimum=1),
        max_response_bytes=require_int(source, "max_response_bytes", where, minimum=1),
        index=index,
    )


def parse_speech_config(document: object) -> SpeechConfig:
    top = require_mapping(document, "speech config")
    reject_unknown(top, _TOP_KEYS, "speech config")
    if require_int(top, "version", "speech config", minimum=1) != 1:
        raise ConfigError("speech config.version: unsupported")
    attempts = require_int(top, "max_attempts", "speech config", minimum=1)
    rows = top.get("providers")
    if not isinstance(rows, list) or not rows:
        raise ConfigError("speech config.providers: expected a non-empty list")
    entries = tuple(_entry(row, index) for index, row in enumerate(rows))
    if len({entry.kind for entry in entries}) != len(entries):
        raise ConfigError("speech config.providers: duplicate kind")
    return SpeechConfig(attempts, entries)


def read_speech_config(environ: Mapping[str, str]) -> SpeechConfig | None:
    """None when no speech configuration is named (voice is off and the channel is text). A name that is set but empty, unreadable or not valid JSON refuses the start."""
    if ENV_SPEECH_CONFIG not in environ:
        return None
    path = environ[ENV_SPEECH_CONFIG]
    if not path:
        raise ConfigError(f"{ENV_SPEECH_CONFIG}: set but empty")
    try:
        document = json.loads(Path(path).read_text(encoding="utf-8"))
    except OSError:
        raise ConfigError("speech config: unreadable") from None
    except ValueError:
        raise ConfigError("speech config: not valid JSON") from None
    return parse_speech_config(document)
