"""A1453 (REQ-INT-002, REQ-TST-004, REQ-BEN-002; INV-21, AGENT-12; SYNTHETIC): the G1 stack's replay serves every request the compile route makes.

The G1 stack's model answers from the recordings of `services/model/tests/fixtures/replay/g1-compile` by the SHA-256 of the request bytes, and a request with no recording is PROVIDER_UNAVAILABLE for the
intent (run 50165584490: five of five cases INTENT_REJECTED_AT_GATE). The bytes depend on the pack file the bench model's compile configuration names: the intent options of the first request list every
`intent_nodes` entry of that file (understanding/pipeline/catalogue.py, NodeCatalogue.from_pack). Here the five G1 cases run through the real compile pipeline on that pack file, over the real replay
transport and the committed recordings; a request with no recording fails the test, and a recording is never read for any other purpose. The GW1 stack mounts its own compile configuration."""

import json
import sys
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).resolve().parents[3]))

from noema_model.providers.llm.replay import ReplayMiss, ReplayTransport  # noqa: E402
from benchmark.compile_acceptance import __main__ as cli  # type: ignore[import-not-found,unused-ignore]  # noqa: E402
from benchmark.compile_acceptance import build  # type: ignore[import-not-found,unused-ignore]  # noqa: E402

ROOT = Path(__file__).resolve().parents[3]
G1_RECORDINGS = ROOT / "services" / "model" / "tests" / "fixtures" / "replay" / "g1-compile"
GW1_RECORDINGS = ROOT / "services" / "model" / "tests" / "fixtures" / "replay" / "gw1-compile"
GW1_FIN4_RECORDINGS = ROOT / "services" / "model" / "tests" / "fixtures" / "replay" / "gw1-fin-4"  # A1611
GW1_INPUTS = ROOT / "benchmark" / "replay" / "gw1_inputs.json"
G1_CONFIG = ROOT / "deploy" / "compose" / "bench-model-compile.json"
GW1_CONFIG = ROOT / "deploy" / "compose" / "bench-gw1-model-compile.json"
MOUNT = "/run/pack/"  # bench-model.yml binds ../../packs here


def pack_of(config: Path) -> Path:
    doc: dict[str, Any] = json.loads(config.read_text(encoding="utf-8"))
    named = str(doc["pack_file"])
    assert named.startswith(MOUNT), named
    return ROOT / "packs" / named[len(MOUNT):]


def intent_ids(pack: Path) -> list[str]:
    return [n["node_id"] for n in json.loads(pack.read_text(encoding="utf-8"))["intent_nodes"]]


class Counting:
    """The real replay transport, which also keeps what it was asked and what it refused."""

    def __init__(self, directory: Path, *more: Path) -> None:
        self._inner = ReplayTransport(directory, *more)
        self.misses: list[str] = []
        self.served = 0

    async def post(self, url: str, headers: Any, body: bytes, timeout_s: float, max_bytes: int) -> Any:
        try:
            reply = await self._inner.post(url, headers, body, timeout_s, max_bytes)
        except ReplayMiss as miss:
            self.misses.append(miss.code if hasattr(miss, "code") else str(miss))
            raise
        self.served += 1
        return reply


def test_every_request_of_the_five_g1_cases_has_a_recording_on_the_stacks_compile_pack(tmp_path: Path, monkeypatch: Any) -> None:
    pack = pack_of(G1_CONFIG)
    assert pack.is_file()
    ref = next(iter(build.PACKS))  # the first of the acceptance runner's packs, the one every G1 recording names
    monkeypatch.setitem(build.PACKS, ref, (pack, *build.PACKS[ref][1:]))
    transport = Counting(G1_RECORDINGS)
    argv = ["--g1", "--pack-ref", ref, "--provider", "openai", "--hard-stop-usd", "5", "--prior-spent-micros", "326693", "--out", str(tmp_path / "out"), "--run-id", "g1-replay-check"]
    code = cli.main(argv, {"OPENAI_API_KEY": "synthetic-not-a-key"},
                    lambda dry, env, guard, recorder, args: build.build_backend(False, env, guard, recorder, args, inner=transport))
    assert (transport.misses, code) == ([], 0)
    assert transport.served == 40  # the recordings hold 40 calls: the five cases' eight steps each


def test_the_g1_compile_pack_offers_the_intents_the_recordings_were_made_with() -> None:
    assert len(intent_ids(pack_of(G1_CONFIG))) == 2


def test_the_gw1_stack_mounts_its_own_compile_configuration_on_the_whole_pack() -> None:
    text = (ROOT / "deploy" / "compose" / "bench-gw1.yml").read_text(encoding="utf-8")
    code = "\n".join(line for line in text.splitlines() if not line.lstrip().startswith("#"))
    assert "source: ./bench-gw1-model-compile.json\n        target: /run/compile/compile.json\n        read_only: true" in code
    assert pack_of(GW1_CONFIG) == ROOT / "packs" / "fintech_v1.json"
    assert len(intent_ids(pack_of(GW1_CONFIG))) == 5


def test_every_request_of_the_ten_gw1_cases_has_a_recording_on_the_gw1_stacks_compile_pack(tmp_path: Path, monkeypatch: Any) -> None:
    """A1462: the ten cases through the real compile pipeline, on the GW1 stack's own compile configuration, over the real replay transport and the committed gw1-compile recordings. The three acct cases
    run here on the whole pack too: their requests are the ones the fixtures hold (kept once, A1461), the acct pack's own recordings being a different run."""
    pack = pack_of(GW1_CONFIG)
    ref = next(iter(build.PACKS))
    monkeypatch.setitem(build.PACKS, ref, (pack, *build.PACKS[ref][1:]))
    transport = Counting(GW1_RECORDINGS, GW1_FIN4_RECORDINGS)
    argv = ["--g1", "--record-only-inputs", str(GW1_INPUTS), "--pack-ref", ref, "--provider", "openai", "--hard-stop-usd", "5", "--prior-spent-micros", "326693", "--out", str(tmp_path / "out"),
            "--run-id", "gw1-replay-check"]
    code = cli.main(argv, {"OPENAI_API_KEY": "synthetic-not-a-key"},
                    lambda dry, env, guard, recorder, args: build.build_backend(False, env, guard, recorder, args, inner=transport))
    assert (transport.misses, code) == ([], 0)
    assert transport.served == 45  # 45 requests, 43 recordings: three cases share one request
