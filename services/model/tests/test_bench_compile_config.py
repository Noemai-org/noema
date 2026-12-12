"""The bench stack's compile configuration (A1243, interim, bench profile only; AGENT-16; REQ-INT-001; SYNTHETIC): the file the bench model mounts builds the compile service, and its numbers are the ones A1243 gives.

The mounted paths are the container's; the test maps them to the repository and to synthetic files. Without the file the compile route answers 503 and no recording is ever read (the G1 stack check of run 48973961962)."""

import json
from pathlib import Path
from typing import Any

from noema_model.understanding.compiler.wiring import build_compile_service
from tests.support_pipeline import G_A, GOOD_MENTIONS, ScriptedModel, harness_for
from tests.test_compile_wiring import MTLS, FakeEvidence

ROOT = Path(__file__).resolve().parents[3]
CONFIG = ROOT / "deploy" / "compose" / "bench-model-compile.json"


def test_the_bench_compile_config_is_the_one_a1243_gives_and_builds_the_service(tmp_path: Path) -> None:
    doc: dict[str, Any] = json.loads(CONFIG.read_text(encoding="utf-8"))
    assert (doc["timeout_s"], doc["max_proposal_bytes"], doc["max_request_bytes"]) == (2.5, 65536, 65536)
    assert (doc["evidence"]["timeout_ms"], doc["evidence"]["max_response_bytes"]) == (1500, 65536)
    assert doc["evidence"]["endpoint"].startswith("https://")
    for name in ("client.crt", "client.key", "ca.crt"):
        (tmp_path / name).write_text("synthetic", encoding="utf-8")
    doc["pack_file"] = str(ROOT / "packs" / "fintech_v1.json")
    doc["lexicon_dir"] = str(ROOT / "packs" / "fintech" / "lexicons")
    doc["evidence_tls"] = {"cert_file": str(tmp_path / "client.crt"), "key_file": str(tmp_path / "client.key"), "ca_file": str(tmp_path / "ca.crt")}
    path = tmp_path / "compile.json"
    path.write_text(json.dumps(doc), encoding="utf-8")
    harness, _ = harness_for(ScriptedModel(answers=dict(G_A), mentions=GOOD_MENTIONS))
    service = build_compile_service({"NOEMA_MODEL_COMPILE_CONFIG": str(path), "NOEMA_MODEL_EVIDENCE_POOL_SIZE": "8", **MTLS}, harness, transport=FakeEvidence())
    assert service is not None


def test_the_bench_model_names_the_file_and_the_pool_and_mounts_the_pack() -> None:
    text = (ROOT / "deploy" / "compose" / "bench-model.yml").read_text(encoding="utf-8")
    assert 'NOEMA_MODEL_COMPILE_CONFIG: /run/compile/compile.json' in text
    assert 'NOEMA_MODEL_EVIDENCE_POOL_SIZE: "8"' in text
    assert "bench-model-compile.json" in text and "target: /run/pack" in text
