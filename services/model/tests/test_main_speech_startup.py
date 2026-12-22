"""DEBT-15, VOI-20 · REQ-VOI-006: the SERVICE refuses to start in `bench` or `demo` with a speech-to-speech provider configured (the start-up test DEBT-15 asks for).

`create_app` is the start-up path: `app = create_app()` runs at import, so a ConfigError here is a service that does not start. The matrix row is a SYNTHETIC test row (AGENT-25).
"""

import ast
import dataclasses
import json
from pathlib import Path

import pytest

from noema_model import main
from noema_model.platform.config import ConfigError
from noema_model.providers.speech.base import PipelineMode
from noema_model.providers.speech.matrix import load_matrix

REAL = load_matrix()
S2S_ROW = dataclasses.replace(REAL["aethex_ai"], name="aethex_ai", mode=PipelineMode.SPEECH_TO_SPEECH)  # the scaffold's seat, declared speech-to-speech in this test only


def env_for(tmp_path: Path, profile: str | None) -> dict[str, str]:
    key = tmp_path / "synthetic-key"
    key.write_text("synthetic-not-a-secret\n", encoding="utf-8")
    config = tmp_path / "speech.json"
    config.write_text(json.dumps({"version": 1, "max_attempts": 2, "providers": [{"kind": "aethex_ai", "endpoint": "https://speech.example.invalid/v1", "credential_file": str(key), "timeout_ms": 1000, "max_response_bytes": 4096}]}), encoding="utf-8")
    env = {"NOEMA_MODEL_SPEECH_CONFIG": str(config)}
    if profile is not None:
        env["NOEMA_PROFILE"] = profile
    return env


@pytest.fixture
def s2s_matrix(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr("noema_model.voice.startup.load_matrix", lambda: {**REAL, "aethex_ai": S2S_ROW})


@pytest.mark.parametrize("profile", ["bench", "demo"])
def test_the_service_does_not_start_in_bench_or_demo_with_a_speech_to_speech_provider(tmp_path: Path, s2s_matrix: None, profile: str) -> None:
    with pytest.raises(ConfigError) as caught:
        main.create_app(environ=env_for(tmp_path, profile))
    assert "aethex_ai" in str(caught.value)


@pytest.mark.parametrize("profile", [None, "", "BENCH", "prod"])
def test_the_service_does_not_start_with_voice_configured_and_no_known_profile(tmp_path: Path, profile: str | None) -> None:
    with pytest.raises(ConfigError):
        main.create_app(environ=env_for(tmp_path, profile))


@pytest.mark.parametrize("profile", ["dev", "ci"])
def test_dev_and_ci_start_with_a_speech_to_speech_provider(tmp_path: Path, s2s_matrix: None, profile: str) -> None:
    app = main.create_app(environ=env_for(tmp_path, profile))
    assert list(app.state.speech.providers) == ["aethex_ai"]


def test_the_service_starts_with_a_transcribing_provider_in_bench_and_keeps_it_on_the_app(tmp_path: Path) -> None:
    app = main.create_app(environ=env_for(tmp_path, "bench"))
    assert app.state.speech.profile == "bench" and list(app.state.speech.providers) == ["aethex_ai"]


def test_the_service_starts_without_voice_and_says_so() -> None:
    assert main.create_app(environ={}).state.speech is None


def test_the_speech_check_runs_before_the_model_transport_or_the_harness_is_built(tmp_path: Path, s2s_matrix: None, monkeypatch: pytest.MonkeyPatch) -> None:
    """The refusal is first: no harness assembly (and so no provider transport) happens in a service that is refused."""
    called: list[str] = []
    monkeypatch.setattr(main, "assemble_harness", lambda *a, **k: called.append("harness"))
    with pytest.raises(ConfigError):
        main.create_app(environ=env_for(tmp_path, "bench"))
    assert called == []


def test_create_app_calls_assemble_speech_before_assemble_harness() -> None:
    """A structural pin (the behavioural tests above are the proof): the speech assembly is the first assembly in `create_app`, so no later edit can slip a client in front of it."""
    tree = ast.parse(Path(main.__file__).read_text(encoding="utf-8"))
    create_app = next(n for n in ast.walk(tree) if isinstance(n, ast.FunctionDef) and n.name == "create_app")
    order = [n.func.id for n in ast.walk(create_app) if isinstance(n, ast.Call) and isinstance(n.func, ast.Name) and n.func.id in {"assemble_speech", "assemble_harness", "build_compile_service"}]
    assert order[0] == "assemble_speech" and "assemble_harness" in order


def test_importing_the_service_and_starting_without_voice_reads_no_deployment_configuration() -> None:
    """The container image holds only the package (services/model/Dockerfile): `deploy/speech` is not there, and the speech modules locate it at import time. A service with no speech
    configuration must never import them, or it cannot start (the compose job at 0064f331). Voice configured is the only case that needs them, and then a missing root refuses the start."""
    import subprocess
    import sys

    code = (
        "import sys; from noema_model import main; main.create_app(environ={}); "
        "bad = [m for m in ('noema_model.voice.startup', 'noema_model.providers.speech.matrix', 'noema_model.providers.speech.locales') if m in sys.modules]; "
        "sys.exit(1 if bad else 0)"
    )
    done = subprocess.run([sys.executable, "-c", code], capture_output=True, text=True, cwd=Path(main.__file__).resolve().parents[1])
    assert done.returncode == 0, done.stderr[-300:]


def test_the_environment_name_main_checks_is_the_one_the_speech_configuration_reads() -> None:
    from noema_model.providers.speech.startup import ENV_SPEECH_CONFIG

    assert main.SPEECH_ENV == ENV_SPEECH_CONFIG
