"""UND / BEN-03 (A812; REQ-TST-004, REQ-TST-006; INV-29, AGENT-13): the harness configuration accepts an `http://` provider endpoint, for the evil provider, only when `NOEMA_PROFILE` is
`bench` or `test`; it is refused in `demo`, `dev`, `ci`, an unset profile and any other value. The credential of such a provider must be a SYNTHETIC credential file, never an environment
variable and never a real key: a cleartext endpoint can carry nothing that is not synthetic. `https://` is unchanged everywhere. The service has no code path that knows the provider is evil
(REQ-TST-006): the rule is about the scheme, the profile and the credential. All data is SYNTHETIC."""

import copy
import json
from pathlib import Path
from typing import Any

import pytest

from noema_model.harness import assemble_harness
from noema_model.harness.assemble import ENV_CONFIG, ENV_LLM_POOL, ENV_MASKING_LIMITS, _selected_transport
from noema_model.harness.config import build_providers, load_harness_config
from noema_model.platform.config import ConfigError
from noema_model.platform.telemetry import InMemoryTelemetry
from noema_model.providers.llm.base import ProviderError, ProviderFailure
from noema_model.providers.llm.profile import ENV_PROFILE, ENV_PROVIDER_PROFILE
from noema_model.providers.llm.transport import UrllibTransport
from tests.support import ManualClock, RecordingTransport, raw_config, run

HTTP_ENDPOINT = "http://evil-provider:8090/v1"
SYNTHETIC_KEY = "SYNTHETIC-EVIL-PROVIDER-KEY"


def http_config(credential: Path) -> dict[str, Any]:
    raw = raw_config(providers=("evil",))
    raw["providers"]["evil"]["endpoint"] = HTTP_ENDPOINT
    raw["providers"]["evil"]["credential_file"] = str(credential)
    return raw


@pytest.fixture
def synthetic(tmp_path: Path) -> Path:
    path = tmp_path / "synthetic.key"
    path.write_text(SYNTHETIC_KEY + "\n")
    return path


@pytest.mark.parametrize("profile", ["bench", "test"])
def test_an_http_endpoint_is_accepted_in_the_bench_and_test_profiles(synthetic: Path, profile: str) -> None:
    assert load_harness_config(http_config(synthetic), profile=profile).providers["evil"].endpoint == HTTP_ENDPOINT


@pytest.mark.parametrize("profile", ["demo", "dev", "ci", None, "", "Bench", " bench", "production", "bench "])
def test_an_http_endpoint_is_refused_in_every_other_profile_and_when_none_is_given(synthetic: Path, profile: str | None) -> None:
    with pytest.raises(ConfigError, match="https"):
        load_harness_config(http_config(synthetic), profile=profile)


def test_the_default_call_with_no_profile_still_refuses_http(synthetic: Path) -> None:
    with pytest.raises(ConfigError, match="https"):
        load_harness_config(http_config(synthetic))


@pytest.mark.parametrize("profile", ["bench", "test", "demo", "dev", "ci", None])
def test_an_https_endpoint_is_unchanged_in_every_profile(profile: str | None) -> None:
    assert load_harness_config(raw_config(providers=("alpha",)), profile=profile).providers["alpha"].endpoint.startswith("https://")


@pytest.mark.parametrize("other", ["ftp://x/v1", "HTTP://evil-provider:8090/v1", "//evil-provider/v1", "evil-provider:8090/v1", "http:/evil", "httpx://x"])
def test_only_the_lower_case_http_scheme_is_allowed_and_only_in_bench_and_test(synthetic: Path, other: str) -> None:
    raw = http_config(synthetic)
    raw["providers"]["evil"]["endpoint"] = other
    with pytest.raises(ConfigError):
        load_harness_config(raw, profile="bench")


def test_an_http_provider_takes_its_credential_from_a_file_never_from_the_environment() -> None:
    raw = http_config(Path("/unused"))
    del raw["providers"]["evil"]["credential_file"]
    raw["providers"]["evil"]["credential_env"] = "EVIL_PROVIDER_KEY"
    with pytest.raises(ConfigError, match="credential_file"):
        load_harness_config(raw, profile="bench")


def test_an_http_providers_credential_must_be_synthetic(tmp_path: Path, synthetic: Path) -> None:
    config = load_harness_config(http_config(synthetic), profile="bench")
    assert "evil" in build_providers(config, RecordingTransport.__new__(RecordingTransport))  # the synthetic key builds
    for content in ["sk-live-1234567890abcdef", "synthetic-lower-case", "NOT-SYNTHETIC-KEY", " SYNTHETIC", "REAL SYNTHETIC"]:
        real = tmp_path / "real.key"
        real.write_text(content)
        bad = load_harness_config(http_config(real), profile="bench")
        with pytest.raises(ConfigError, match="synthetic") as err:
            build_providers(bad, RecordingTransport.__new__(RecordingTransport))
        assert content.strip() not in str(err.value), "the refusal quotes the credential"


def test_an_https_providers_credential_need_not_be_synthetic(tmp_path: Path) -> None:
    key = tmp_path / "live.key"
    key.write_text("sk-a-vendor-key-not-synthetic")
    raw = raw_config(providers=("alpha",))
    raw["providers"]["alpha"]["credential_file"] = str(key)
    assert "alpha" in build_providers(load_harness_config(raw, profile="demo"), RecordingTransport.__new__(RecordingTransport))


def write_env(tmp_path: Path, raw: dict[str, Any], profile: str | None) -> dict[str, str]:
    cfg = tmp_path / "harness.json"
    cfg.write_text(json.dumps(raw))
    limits = tmp_path / "masking_limits.json"
    limits.write_text(json.dumps({"schema_version": "1.0", "pack_id": "fintech", "label": "SYNTHETIC", "max_unmasked_digit_run": 4}))
    env = {ENV_CONFIG: str(cfg), ENV_LLM_POOL: "2", ENV_MASKING_LIMITS: str(limits), ENV_PROVIDER_PROFILE: "live"}
    if profile is not None:
        env[ENV_PROFILE] = profile
    return env


@pytest.mark.parametrize("profile", ["bench", "test"])
def test_the_service_builds_its_harness_from_an_http_evil_provider_config_in_bench_and_test(tmp_path: Path, synthetic: Path, profile: str) -> None:
    result = assemble_harness(write_env(tmp_path, http_config(synthetic), profile), ManualClock(), InMemoryTelemetry())
    assert result.harness is not None, result.reason


@pytest.mark.parametrize("profile", ["demo", "dev", "ci", None])
def test_the_service_refuses_to_start_on_an_http_config_outside_bench_and_test(tmp_path: Path, synthetic: Path, profile: str | None) -> None:
    result = assemble_harness(write_env(tmp_path, http_config(synthetic), profile), ManualClock(), InMemoryTelemetry())
    assert result.harness is None and "https" in result.reason


def test_the_live_transport_sends_plain_http_only_when_the_profile_allows_it() -> None:
    async def post(allow: bool) -> ProviderError | None:
        t = UrllibTransport(pool_size=1, allow_http=allow)
        try:
            await t.post("http://evil-provider.invalid:8090/v1/responses", {}, b"{}", 1.0, 1024)
        except ProviderError as err:
            return err
        return None

    refused = run(post(False))
    assert refused is not None and refused.failure is ProviderFailure.REJECTED  # nothing was sent
    reached = run(post(True))
    assert reached is not None and reached.failure is not ProviderFailure.REJECTED  # it tried the wire (the host does not resolve)


@pytest.mark.parametrize("profile,allowed", [("bench", True), ("test", True), ("demo", False), ("dev", False), ("ci", False), (None, False)])
def test_the_assembly_gives_the_live_transport_http_only_in_bench_and_test(profile: str | None, allowed: bool) -> None:
    env = {ENV_LLM_POOL: "2", ENV_PROVIDER_PROFILE: "live"} | ({} if profile is None else {ENV_PROFILE: profile})
    transport = _selected_transport(env, InMemoryTelemetry())

    async def post() -> ProviderError | None:
        try:
            await transport.post("http://evil-provider.invalid:8090/v1/responses", {}, b"{}", 1.0, 1024)
        except ProviderError as err:
            return err
        return None

    err = run(post())
    assert err is not None
    assert (err.failure is not ProviderFailure.REJECTED) is allowed


def test_a_copy_of_the_config_is_not_changed_by_loading_it(synthetic: Path) -> None:
    raw = http_config(synthetic)
    before = copy.deepcopy(raw)
    load_harness_config(raw, profile="bench")
    assert raw == before
