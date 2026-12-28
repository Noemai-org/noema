"""A replay harness holds no provider credential (A1232, A1233; INV-29; REQ-INT-002; SYNTHETIC): the bench stack builds the frozen luna harness configuration, whose provider names `credential_env`, with no provider key anywhere in
the stack, because a replay transport opens no connection and sends nothing. Without this the compile service of the bench could not start (run 48976406567: the model exited at its start). A live transport still refuses a missing key."""

import json
from pathlib import Path

import pytest

from noema_model.harness import assemble_harness
from noema_model.main import build_telemetry
from noema_model.platform.clock import SystemClock

ROOT = Path(__file__).resolve().parents[3]
BENCH = {
    "NOEMA_MODEL_HARNESS_CONFIG": str(ROOT / "benchmark" / "decisions" / "harness-gpt-6-luna.json"),
    "NOEMA_MODEL_MASKING_LIMITS_FILE": str(ROOT / "packs" / "fintech" / "limits" / "masking_limits.json"),
    "NOEMA_MODEL_PROVIDER_PROFILE": "replay",
    "NOEMA_MODEL_REPLAY_FIXTURES_DIR": str(ROOT / "services" / "model" / "tests" / "fixtures" / "replay" / "g1-compile"),
    "NOEMA_PROFILE": "bench",
    "NOEMA_MODEL_LLM_POOL_SIZE": "16",
}


def test_the_bench_replay_harness_builds_with_no_provider_credential() -> None:
    assert "credential_env" in json.dumps(json.loads(Path(BENCH["NOEMA_MODEL_HARNESS_CONFIG"]).read_text(encoding="utf-8")))  # the frozen file is the one that names an environment variable
    assembly = assemble_harness(BENCH, SystemClock(), build_telemetry())
    assert assembly.harness is not None, assembly.reason


def test_a_live_harness_still_refuses_a_missing_credential(tmp_path: Path) -> None:
    live = {k: v for k, v in BENCH.items() if k not in ("NOEMA_MODEL_REPLAY_FIXTURES_DIR",)} | {"NOEMA_MODEL_PROVIDER_PROFILE": "live", "NOEMA_PROFILE": "ci"}
    assembly = assemble_harness(live, SystemClock(), build_telemetry())
    assert assembly.harness is None
