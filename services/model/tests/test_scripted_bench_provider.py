"""BEN-36, A1014 (REQ-TST-006, INV-02): the real harness, unchanged, reads the bench profile's scripted provider: its own prompt goes out, and the reply passes its own strict decoder. The provider's pure
script is loaded by path, as data of this test; the service imports nothing of the benchmark. All data is SYNTHETIC."""

import importlib.util
import json
import shutil
from pathlib import Path
from types import ModuleType, SimpleNamespace
from typing import Any

from noema_model.harness import Harness
from noema_model.harness.config import build_providers, load_harness_config
from noema_model.platform.telemetry import InMemoryTelemetry
from noema_model.providers.llm.base import HttpResponse
from noema_model.understanding.pipeline.steps import classify_node, screen_strings
from noema_model.understanding.pipeline.types import PipelineInput

from tests.support import MASKING, ManualClock, run

HOME = Path(__file__).resolve().parents[3] / "benchmark" / "scripted_provider"


def script() -> ModuleType:
    spec = importlib.util.spec_from_file_location("bench_script", HOME / "script.py")
    assert spec and spec.loader
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def test_the_loader_accepts_the_configuration_in_the_bench_profile_only(tmp_path: Path) -> None:
    raw = json.loads((HOME / "harness.json").read_text(encoding="utf-8"))
    assert list(load_harness_config(raw, profile="bench").providers) == ["scripted"]
    for profile in ("demo", "dev", "ci", None):
        try:
            load_harness_config(raw, profile=profile)
        except Exception as refused:
            assert "https" in str(refused)
        else:
            raise AssertionError(f"accepted in {profile}")


class ScriptTransport:
    """Hands the exact bytes the adapter sends to the bench provider's reply function."""

    def __init__(self) -> None:
        self.module = script()

    async def post(self, url: str, headers: Any, body: bytes, timeout_s: float, max_bytes: int) -> HttpResponse:
        return HttpResponse(200, json.dumps(self.module.chat_completion(json.loads(body))).encode())


def harness(tmp_path: Path) -> Harness:
    raw = json.loads((HOME / "harness.json").read_text(encoding="utf-8"))
    local = tmp_path / "synthetic-credential.txt"
    shutil.copy(HOME.parent / "provider_modes" / "synthetic-credential.txt", local)
    raw["providers"]["scripted"]["credential_file"] = str(local)
    config = load_harness_config(raw, profile="bench")
    return Harness(config, build_providers(config, ScriptTransport()), ManualClock(), InMemoryTelemetry(), masking=MASKING)


def turn(text: str) -> PipelineInput:
    return PipelineInput("cor_1", "prn_1", "ten_1", "chat", text, None, True, False, "cs_1", 1)


def test_the_real_classification_step_selects_the_node_the_utterance_names(tmp_path: Path) -> None:
    nodes = {n: SimpleNamespace(node_id=n, display_name=n, description=None) for n in ("x.thing.keep", "x.thing.do")}
    chosen, _, _ = run(classify_node(harness(tmp_path), SimpleNamespace(nodes=nodes), turn("SYNTHETIC-SOAK node=x.thing.do write=gws_1_000001")))  # type: ignore[arg-type]
    assert chosen == "x.thing.do"


def test_the_real_screening_step_reads_the_reply_and_finds_nothing(tmp_path: Path) -> None:
    flags, _ = run(screen_strings(harness(tmp_path), {"a": "SYNTHETIC text"}, turn("x"), None))
    assert flags == {"a": False}
