"""A1462, A1466 (REQ-INT-002, REQ-TST-004, REQ-BEN-002; INV-21, AGENT-12; SYNTHETIC): the compile route of the GW1 stack serves the ten cases from the recordings, each with its own pack.

The stronger form of `test_g1_stack_replay_serves_every_request`: not the acceptance runner's own builder but the model service's `build_compile_service`, from the GW1 stack's own compile
configuration (`deploy/compose/bench-gw1-model-compile.json`, paths mapped from the mount to this tree), over the real replay transport and the committed `gw1-compile` recordings, and the route
itself. Run gw1-run-2 (50282953302) showed what the first form could not: the three acct cases, which the case file gives the pack `acct@1.0.0`, were read by the one pack the service held and
came out as out of scope. Every case is asked with the pack its case names (the start's `pack_ref`, A1361); a request with no recording fails the test."""

import json
import sys
from pathlib import Path
from typing import Any

import pytest
from fastapi.testclient import TestClient

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from noema_model.harness.assemble import assemble_harness  # noqa: E402
from noema_model.main import create_app  # noqa: E402
from noema_model.providers.llm.replay import ReplayMiss, ReplayTransport  # noqa: E402
from noema_model.platform.clock import SystemClock  # noqa: E402
from noema_model.platform.telemetry import NullTelemetry  # noqa: E402
from noema_model.understanding.compiler.wiring import build_compile_service  # noqa: E402
from tests.test_compile_wiring import MTLS, FakeEvidence  # noqa: E402
from tests.test_g1_stack_replay_serves_every_request import GW1_CONFIG, GW1_RECORDINGS, ROOT  # noqa: E402

FIN4_RECORDINGS = ROOT / "services" / "model" / "tests" / "fixtures" / "replay" / "gw1-fin-4"  # A1611: the fin pack's BEN-AUTH-0951 and BEN-AUTH-0954 of the re-record gw1-fin-4, mounted by bench-gw1.yml
ACCT_RECORDINGS = ROOT / "services" / "model" / "tests" / "fixtures" / "replay" / "compile-gh50109646721"  # the acct pack's run, mounted beside the fin pack's by bench-gw1.yml
ROUTE = "/internal/v1/understanding:compile"
HARNESS = ROOT / "benchmark" / "decisions" / "harness-gpt-6-luna.json"
MASKING = ROOT / "packs" / "fintech" / "limits" / "masking_limits.json"
CANONICAL_FILES = (ROOT / "benchmark" / "replay" / "gw1_canonical_inputs.json", ROOT / "benchmark" / "replay" / "gw1_acct_canonical_inputs.json")
ACCT_CASES = {"BEN-AUTH-0952", "BEN-AUTH-0953", "BEN-POL-0951"}


class Counting(ReplayTransport):
    """The real replay transport (the harness takes it for the stack's own, so it needs no key), which also keeps what it refused."""

    def __init__(self, directory: Path, *more: Path) -> None:
        super().__init__(directory, *more)
        self.misses: list[str] = []

    async def post(self, url: str, headers: Any, body: bytes, timeout_s: float, max_bytes: int) -> Any:
        try:
            return await super().post(url, headers, body, timeout_s, max_bytes)
        except ReplayMiss as miss:
            self.misses.append(str(miss))
            raise


def mapped_config(tmp_path: Path) -> Path:
    """The stack's compile configuration with its /run/pack mount mapped to this tree and its listener files made present."""
    doc: dict[str, Any] = json.loads(GW1_CONFIG.read_text(encoding="utf-8"))

    def under(path: str) -> str:
        return str(ROOT / "packs" / path[len("/run/pack/"):])

    doc["pack_file"], doc["lexicon_dir"] = under(doc["pack_file"]), under(doc["lexicon_dir"])
    for extra in doc.get("extra_packs", []):
        extra["pack_file"], extra["lexicon_dir"] = under(extra["pack_file"]), under(extra["lexicon_dir"])
    for name in ("client.crt", "client.key", "ca.crt"):
        (tmp_path / name).write_text("synthetic", encoding="utf-8")
    doc["evidence_tls"] = {"cert_file": str(tmp_path / "client.crt"), "key_file": str(tmp_path / "client.key"), "ca_file": str(tmp_path / "ca.crt")}
    path = tmp_path / "compile.json"
    path.write_text(json.dumps(doc), encoding="utf-8")
    return path


@pytest.fixture(scope="module")
def route(tmp_path_factory: pytest.TempPathFactory) -> tuple[TestClient, Counting]:
    tmp = tmp_path_factory.mktemp("gw1-route")
    transport = Counting(GW1_RECORDINGS, ACCT_RECORDINGS, FIN4_RECORDINGS)
    environ = {"NOEMA_MODEL_HARNESS_CONFIG": str(HARNESS), "NOEMA_MODEL_MASKING_LIMITS_FILE": str(MASKING), "NOEMA_PROFILE": "bench", "NOEMA_MODEL_COMPILE_CONFIG": str(mapped_config(tmp)),
               "NOEMA_MODEL_EVIDENCE_POOL_SIZE": "4", **MTLS}
    assembly = assemble_harness(environ, SystemClock(), NullTelemetry(), transport)
    assert assembly.harness is not None, assembly.reason
    service = build_compile_service(environ, assembly.harness, transport=FakeEvidence(rows=0))  # the recordings were made over no candidate rows (record-only inputs carry none)
    return TestClient(create_app(environ={}, compile_service=service)), transport


def cases() -> list[tuple[str, dict[str, Any], str]]:
    out: list[tuple[str, dict[str, Any], str]] = []
    for file in CANONICAL_FILES:
        doc = json.loads(file.read_text(encoding="utf-8"))
        out.extend((c["case_id"], c["canonical_input"], doc["pack_ref"]) for c in doc["cases"] if (doc["pack_ref"] == "acct@1.0.0") == (c["case_id"] in ACCT_CASES))  # the fin file also lists the three acct cases (their fin request is the one the old runs made); each case is asked once, with the pack it names
    return out


def test_the_ten_cases_are_the_fixtures_ten() -> None:
    assert len(cases()) == 10 and {c for c, _, _ in cases() if _ == "acct@1.0.0"} == ACCT_CASES


@pytest.mark.parametrize("case_id,canonical,pack_ref", cases(), ids=[c for c, _, _ in cases()])
def test_each_case_compiles_with_its_own_pack_from_the_recordings(route: tuple[TestClient, Counting], case_id: str, canonical: dict[str, Any], pack_ref: str) -> None:
    client, transport = route
    before = len(transport.misses)
    answer = client.post(ROUTE, json={"canonical_input": canonical, "pack_ref": pack_ref})
    assert (answer.status_code, transport.misses[before:]) == (200, []), answer.text[:300]
    node = answer.json()["intent_object"]["intent_node"]
    assert not node.endswith(".meta.out_of_scope"), f"{case_id} was read as out of scope by {pack_ref}"
    assert node.split(".", 1)[0] == pack_ref.split("@", 1)[0]
