"""DEBT-15, VOI-18, VOI-20 · REQ-VOI-006, REQ-VOI-002, INV-29, AGENT-16: the modular-pipeline guard runs at service start-up.

The speech configuration is read when the service starts and passed through `check_modular_pipeline` BEFORE any provider is built or any credential file is opened, so a service
cannot start in the `bench` or `demo` profile with a speech-to-speech provider (REQ-VOI-006), and an unknown, absent or mistyped profile is refused rather than guessed at.
Every provider here is a SYNTHETIC stand-in row of a test matrix: no vendor is contacted and no credential is real (AGENT-25).
"""

import dataclasses
import json
from collections.abc import Callable, Mapping
from pathlib import Path

import pytest
from hypothesis import given, settings
from hypothesis import strategies as st

from noema_model.platform.config import ConfigError
from noema_model.providers.llm.base import AdapterSettings
from noema_model.providers.speech.base import PipelineMode, ProviderCapabilities, SpeechProvider
from noema_model.providers.speech.matrix import load_matrix
from noema_model.voice import startup
from noema_model.voice.startup import ENV_SPEECH_CONFIG, SpeechAssembly, assemble_speech

BASE = next(iter(load_matrix().values()))
TRANSCRIBE = dataclasses.replace(BASE, name="stt_vendor", mode=PipelineMode.TRANSCRIBE_ONLY)
S2S = dataclasses.replace(BASE, name="s2s_vendor", mode=PipelineMode.SPEECH_TO_SPEECH)
MATRIX: Mapping[str, ProviderCapabilities] = {"stt_vendor": TRANSCRIBE, "s2s_vendor": S2S}  # SYNTHETIC test rows


class Built:
    """A provider stand-in that records that it was built, so a test can show nothing was built before a refusal."""

    def __init__(self, log: list[str]) -> None:
        self.log = log

    def factory(self, name: str, settings: AdapterSettings, capabilities: ProviderCapabilities) -> SpeechProvider:
        self.log.append(name)

        class _Provider:
            def __init__(self) -> None:
                self.name = name
                self.capabilities = capabilities

            def transcribe(self, *_: object, **__: object) -> object:  # pragma: no cover - never called here
                raise AssertionError("not called")

        return _Provider()  # type: ignore[return-value]


def write_config(tmp_path: Path, kinds: list[str], *, credential: bool = True, extra: Mapping[str, object] | None = None) -> dict[str, str]:
    key = tmp_path / "synthetic-key"
    if credential:
        key.write_text("synthetic-not-a-secret\n", encoding="utf-8")
    entries = [{"kind": kind, "endpoint": "https://speech.example.invalid/v1", "credential_file": str(key), "timeout_ms": 1000, "max_response_bytes": 4096} for kind in kinds]
    path = tmp_path / "speech.json"
    path.write_text(json.dumps({"version": 1, "max_attempts": 2, "providers": entries, **(extra or {})}), encoding="utf-8")
    return {ENV_SPEECH_CONFIG: str(path)}


def assemble(env: Mapping[str, str], log: list[str]) -> SpeechAssembly | None:
    built = Built(log)
    return assemble_speech(env, matrix=MATRIX, kinds={"stt_vendor": built.factory, "s2s_vendor": built.factory})


def test_the_attempt_bound_is_configuration_and_reaches_the_assembly_unchanged(tmp_path: Path) -> None:
    """VOI-10: the retry bound of the voice session is read from the speech configuration, required and never defaulted (AGENT-16); no value is committed in code or in a deployment file."""
    assembled = assemble({**write_config(tmp_path, ["stt_vendor"]), "NOEMA_PROFILE": "bench"}, [])
    assert assembled is not None and assembled.max_attempts == 2


def test_no_speech_configuration_means_no_voice_and_nothing_is_built() -> None:
    log: list[str] = []
    assert assemble({"NOEMA_PROFILE": "bench"}, log) is None
    assert log == []


@pytest.mark.parametrize("profile", ["bench", "demo"])
def test_a_speech_to_speech_provider_stops_the_start_in_bench_and_demo_and_nothing_is_built(tmp_path: Path, profile: str) -> None:
    """REQ-VOI-006: the check is made by the start-up path itself. The transcribing provider listed first is not built either."""
    env = {**write_config(tmp_path, ["stt_vendor", "s2s_vendor"]), "NOEMA_PROFILE": profile}
    log: list[str] = []
    with pytest.raises(ConfigError) as caught:
        assemble(env, log)
    assert "s2s_vendor" in str(caught.value) and profile in str(caught.value)
    assert log == []


def test_the_refusal_comes_before_any_credential_file_is_opened(tmp_path: Path) -> None:
    env = {**write_config(tmp_path, ["s2s_vendor"], credential=False), "NOEMA_PROFILE": "bench"}
    with pytest.raises(ConfigError) as caught:
        assemble(env, [])
    assert "speech-to-speech" in str(caught.value) and "credential" not in str(caught.value)


@pytest.mark.parametrize("profile", ["dev", "ci"])
def test_dev_and_ci_may_hold_a_speech_to_speech_provider_to_benchmark_it(tmp_path: Path, profile: str) -> None:
    log: list[str] = []
    assembled = assemble({**write_config(tmp_path, ["s2s_vendor"]), "NOEMA_PROFILE": profile}, log)
    assert assembled is not None and log == ["s2s_vendor"] and assembled.profile == profile


@pytest.mark.parametrize("profile", ["bench", "demo", "dev", "ci"])
def test_transcribing_providers_start_in_every_profile_and_are_kept_by_kind(tmp_path: Path, profile: str) -> None:
    log: list[str] = []
    assembled = assemble({**write_config(tmp_path, ["stt_vendor"]), "NOEMA_PROFILE": profile}, log)
    assert assembled is not None and list(assembled.providers) == ["stt_vendor"] and log == ["stt_vendor"]


@pytest.mark.parametrize("profile", [None, "", "BENCH", "bench ", " bench", "Demo", "prod", "test", "bench\n", "dev\x00"])
def test_an_absent_or_unknown_profile_is_refused_and_nothing_is_built(tmp_path: Path, profile: str | None) -> None:
    """Fail closed: a profile that cannot be shown to be one of the four is never read as `dev` (REQ-VOI-006; the guard's own rule)."""
    env = write_config(tmp_path, ["s2s_vendor"])
    if profile is not None:
        env["NOEMA_PROFILE"] = profile
    log: list[str] = []
    with pytest.raises(ConfigError):
        assemble(env, log)
    assert log == []


@settings(max_examples=200, deadline=None)
@given(profile=st.text(max_size=12))
def test_property_a_speech_to_speech_provider_starts_only_in_dev_and_ci(tmp_path_factory: pytest.TempPathFactory, profile: str) -> None:
    env = {**write_config(tmp_path_factory.mktemp("speech"), ["s2s_vendor"]), "NOEMA_PROFILE": profile}
    log: list[str] = []
    try:
        assemble(env, log)
    except ConfigError:
        assert log == []
    else:
        assert profile in {"dev", "ci"} and log == ["s2s_vendor"]


def test_the_guard_is_called_before_the_first_factory(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    order: list[str] = []
    real = startup.check_modular_pipeline

    def spy(profile: str, providers: object) -> None:
        order.append("guard")
        real(profile, providers)  # type: ignore[arg-type]

    monkeypatch.setattr(startup, "check_modular_pipeline", spy)
    built = Built(order)
    assemble_speech({**write_config(tmp_path, ["stt_vendor"]), "NOEMA_PROFILE": "bench"}, matrix=MATRIX, kinds={"stt_vendor": built.factory, "s2s_vendor": built.factory})
    assert order == ["guard", "stt_vendor"]


@pytest.mark.parametrize(
    "mutate",
    [
        lambda d: d.update(version=2),
        lambda d: d.pop("max_attempts"),
        lambda d: d.update(max_attempts=0),
        lambda d: d.update(max_attempts=True),
        lambda d: d.update(max_attempts=1.5),
        lambda d: d.update(max_attempts="2"),
        lambda d: d.update(version=True),
        lambda d: d.update(unexpected=1),
        lambda d: d.update(providers=[]),
        lambda d: d.update(providers="stt_vendor"),
        lambda d: d["providers"][0].update(kind="nobody"),
        lambda d: d["providers"][0].update(extra="x"),
        lambda d: d["providers"][0].pop("endpoint"),
        lambda d: d["providers"][0].update(timeout_ms=0),
        lambda d: d["providers"][0].update(timeout_ms=True),
        lambda d: d["providers"][0].update(max_response_bytes=-1),
        lambda d: d["providers"].append(dict(d["providers"][0])),
    ],
)
def test_a_malformed_configuration_is_refused_and_nothing_is_built(tmp_path: Path, mutate: Callable[[dict[str, object]], None]) -> None:
    env = {**write_config(tmp_path, ["stt_vendor"]), "NOEMA_PROFILE": "bench"}
    path = Path(env[ENV_SPEECH_CONFIG])
    document = json.loads(path.read_text(encoding="utf-8"))
    mutate(document)
    path.write_text(json.dumps(document), encoding="utf-8")
    log: list[str] = []
    with pytest.raises(ConfigError):
        assemble(env, log)
    assert log == []


@pytest.mark.parametrize("setting", ["", "/nonexistent/speech.json"])
def test_a_named_but_missing_or_empty_configuration_is_refused(setting: str) -> None:
    with pytest.raises(ConfigError):
        assemble({ENV_SPEECH_CONFIG: setting, "NOEMA_PROFILE": "bench"}, [])


def test_a_configuration_that_is_not_json_is_refused_without_echoing_it(tmp_path: Path) -> None:
    path = tmp_path / "speech.json"
    path.write_text("{synthetic-marker-not-json", encoding="utf-8")
    with pytest.raises(ConfigError) as caught:
        assemble({ENV_SPEECH_CONFIG: str(path), "NOEMA_PROFILE": "bench"}, [])
    assert "synthetic-marker" not in str(caught.value)


def test_a_missing_or_empty_credential_is_refused_and_the_credential_is_never_in_the_message_or_repr(tmp_path: Path) -> None:
    env = {**write_config(tmp_path, ["stt_vendor"], credential=False), "NOEMA_PROFILE": "bench"}
    with pytest.raises(ConfigError) as caught:
        assemble(env, [])
    assert str(tmp_path) not in str(caught.value)
    (tmp_path / "synthetic-key").write_text("  \n", encoding="utf-8")
    with pytest.raises(ConfigError):
        assemble(env, [])
    (tmp_path / "synthetic-key").write_text("synthetic-canary-credential\n", encoding="utf-8")
    seen: list[AdapterSettings] = []

    def factory(name: str, settings: AdapterSettings, capabilities: ProviderCapabilities) -> SpeechProvider:
        seen.append(settings)
        return Built([]).factory(name, settings, capabilities)

    assemble_speech(env, matrix=MATRIX, kinds={"stt_vendor": factory, "s2s_vendor": factory})
    assert seen[0].credential == "synthetic-canary-credential" and "synthetic-canary" not in repr(seen[0])


def test_the_matrix_and_the_kinds_must_list_the_same_providers(tmp_path: Path) -> None:
    env = {**write_config(tmp_path, ["stt_vendor"]), "NOEMA_PROFILE": "bench"}
    with pytest.raises(ConfigError):
        assemble_speech(env, matrix=MATRIX, kinds={"stt_vendor": Built([]).factory})


def test_the_committed_matrix_and_registry_start_with_the_scaffolds_and_no_voice_route_exists(tmp_path: Path) -> None:
    """The real matrix and registry (no injected rows): the three refusing scaffolds are transcribe-only, so they pass the guard in bench and refuse every call."""
    env = {**write_config(tmp_path, ["aethex_ai"]), "NOEMA_PROFILE": "bench"}
    assembled = assemble_speech(env)
    assert assembled is not None and list(assembled.providers) == ["aethex_ai"]
