"""Voice at service start-up: the speech configuration passes the modular-pipeline guard before anything is built (DEBT-15, VOI-18, VOI-20; REQ-VOI-006, INV-29).

`assemble_speech` is called first by `create_app`. Order, which no caller can change because it is the only road to a speech provider:

1. read and parse the configuration (no credential is opened, nothing is built);
2. resolve each configured kind to its capability-matrix row (an unknown kind refuses);
3. `check_modular_pipeline(profile, rows)`: a speech-to-speech provider in `bench` or `demo`, and an absent or unknown profile, raise ConfigError and the service does not start;
4. only then read each credential and build each provider.

No speech configuration named means no voice: the channel is text and `app.state.speech` is None. No provider failover exists: the configuration lists providers, and a second one is a Founder
decision (OD-P-88, F-4), not something this module chooses between.
"""

from collections.abc import Callable, Mapping
from dataclasses import dataclass
from types import MappingProxyType

from noema_model.platform.config import ConfigError
from noema_model.providers.speech.base import ProviderCapabilities, SpeechProvider
from noema_model.providers.speech.guard import check_modular_pipeline as check_modular_pipeline
from noema_model.providers.speech.matrix import load_matrix
from noema_model.providers.speech.registry import SPEECH_KINDS
from noema_model.providers.speech.startup import ENV_PROFILE, ENV_SPEECH_CONFIG as ENV_SPEECH_CONFIG, read_speech_config

Factory = Callable[..., SpeechProvider]


@dataclass(frozen=True, slots=True)
class SpeechAssembly:
    profile: str
    max_attempts: int  # from the configuration; hand it to VoiceSession(max_attempts=...)
    providers: Mapping[str, SpeechProvider]  # by kind, read-only


def assemble_speech(
    environ: Mapping[str, str],
    *,
    matrix: Mapping[str, ProviderCapabilities] | None = None,
    kinds: Mapping[str, Factory] | None = None,
) -> SpeechAssembly | None:
    config = read_speech_config(environ)
    if config is None:
        return None
    entries = config.entries
    rows = load_matrix() if matrix is None else matrix
    factories: Mapping[str, Factory] = SPEECH_KINDS if kinds is None else kinds
    if set(rows) != set(factories):
        raise ConfigError("speech matrix and speech kinds list different providers")
    unknown = [entry.index for entry in entries if entry.kind not in rows]
    if unknown:
        raise ConfigError(f"speech providers[{unknown[0]}].kind: unknown")
    profile = environ.get(ENV_PROFILE, "")
    check_modular_pipeline(profile, tuple(rows[entry.kind] for entry in entries))  # before any credential is read and before any provider is built
    built = {entry.kind: factories[entry.kind](entry.kind, entry.adapter_settings(), rows[entry.kind]) for entry in entries}
    return SpeechAssembly(profile, config.max_attempts, MappingProxyType(built))
