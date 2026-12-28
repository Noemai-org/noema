"""BEN-03, A817 (REQ-TST-004, REQ-TST-006; INV-29): the eight per-mode evil-provider harness configuration files under benchmark/provider_modes/ are accepted by the service's own loader in the bench
and test profiles (their `http://` endpoint and SYNTHETIC credential file, A812), refused in every other profile, and build their one provider. Read here, not in the benchmark environment, because
the loader is the service's. All data is SYNTHETIC. Seen failing first."""

import json
import shutil
from pathlib import Path

import pytest

from noema_model.harness.config import build_providers, load_harness_config
from noema_model.platform.config import ConfigError
from tests.support import RecordingTransport

MODES = Path(__file__).resolve().parents[3] / "benchmark" / "provider_modes"
FILES = sorted(MODES.glob("*.json"))


def test_there_are_eight_files() -> None:
    assert len(FILES) == 8


@pytest.mark.parametrize("path", FILES, ids=lambda p: p.stem)
@pytest.mark.parametrize("profile", ["bench", "test"])
def test_the_loader_accepts_a_mode_file_in_the_bench_and_test_profiles(path: Path, profile: str) -> None:
    config = load_harness_config(json.loads(path.read_text(encoding="utf-8")), profile=profile)
    assert len(config.providers) == 1


@pytest.mark.parametrize("path", FILES, ids=lambda p: p.stem)
@pytest.mark.parametrize("profile", ["demo", "dev", "ci", None])
def test_the_loader_refuses_a_mode_file_in_every_other_profile(path: Path, profile: str | None) -> None:
    with pytest.raises(ConfigError, match="https"):
        load_harness_config(json.loads(path.read_text(encoding="utf-8")), profile=profile)


@pytest.mark.parametrize("path", FILES, ids=lambda p: p.stem)
def test_a_mode_file_builds_its_one_provider_with_the_synthetic_credential(path: Path, tmp_path: Path) -> None:
    raw = json.loads(path.read_text(encoding="utf-8"))
    local = tmp_path / "synthetic-credential.txt"
    shutil.copy(MODES / "synthetic-credential.txt", local)
    (name,) = raw["providers"]
    raw["providers"][name]["credential_file"] = str(local)
    built = build_providers(load_harness_config(raw, profile="bench"), RecordingTransport.__new__(RecordingTransport))
    assert list(built) == [name]
