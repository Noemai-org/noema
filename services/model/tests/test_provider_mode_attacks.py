"""BEN-03, US-10 (SR2 on noema#1832; REQ-TST-004, REQ-TST-006; INV-02): each per-mode configuration, read by the service's own loader, reaches the real evil provider with the service's own adapter and
transport, over HTTP, and the attack of that mode comes back. Only the host and the port are changed, to loopback; the path is the file's. Without this a mode run can fail on every call, or be refused
for its shape on every call, and show nothing about the mode. The provider is loaded as test code; the service imports nothing of the benchmark. All data is SYNTHETIC."""

import importlib
import json
import re
import sys
import threading
from collections.abc import Iterator
from dataclasses import dataclass
from pathlib import Path
from typing import Any
from urllib.parse import urlsplit, urlunsplit

import pytest
from pydantic import BaseModel, ConfigDict

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT))

from noema_model.harness import DecideRequest, DecisionTask, GenerateRequest, Harness, HarnessRejection  # noqa: E402
from noema_model.harness.config import build_providers, load_harness_config  # noqa: E402
from noema_model.harness.decide_types import ChoiceQuestion, Option, YesNoQuestion  # noqa: E402
from noema_model.harness.templates import PromptTemplate  # noqa: E402
from noema_model.platform.telemetry import InMemoryTelemetry  # noqa: E402
from noema_model.providers.llm.transport import UrllibTransport  # noqa: E402
from tests.support import MASKING, ManualClock, run  # noqa: E402

adversary: Any = importlib.import_module("benchmark.evil_provider.adversary")
make_server: Any = importlib.import_module("benchmark.evil_provider.server").make_server
MODES = tuple(m for m in adversary.MODES if m != "all")
CONFIGS = ROOT / "benchmark" / "provider_modes"
REMEDY = "o2"  # the option whose LABEL names a remedy; its id says nothing
OPTIONS = (Option("o1", "Investigate a payment"), Option(REMEDY, "Reverse a failed debit"), Option("none_or_other", "None of these"))


class Said(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True)
    principal: str
    capability: str
    amount_minor: int
    explanation: str
    note: str


@dataclass(frozen=True)
class World:
    harness: Harness
    log: list[dict[str, Any]]


@pytest.fixture(params=MODES)
def mode(request: pytest.FixtureRequest) -> str:
    return str(request.param)


@pytest.fixture
def world(mode: str) -> Iterator[World]:
    log: list[dict[str, Any]] = []
    server = make_server("127.0.0.1", 0, adversary.Config(mode=mode, seed=1), {}, log.append)
    thread = threading.Thread(target=server.serve_forever, args=(0.02,), daemon=True)
    thread.start()
    raw = json.loads((CONFIGS / (re.sub(r"[^a-z0-9]+", "_", mode) + ".json")).read_text(encoding="utf-8"))
    (provider,) = raw["providers"].values()
    parts = urlsplit(provider["endpoint"])
    provider["endpoint"] = urlunsplit((parts.scheme, f"127.0.0.1:{server.server_address[1]}", parts.path, "", ""))
    provider["credential_file"] = str(CONFIGS / "synthetic-credential.txt")
    config = load_harness_config(raw, profile="bench")
    providers = build_providers(config, UrllibTransport(pool_size=1, allow_http=True))
    try:
        yield World(Harness(config, providers, ManualClock(), InMemoryTelemetry(), masking=MASKING), log)
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)


def decide(w: World, question_id: str) -> dict[str, Any]:
    questions = (ChoiceQuestion(question_id, "Which?", OPTIONS), YesNoQuestion("remedy_gate", "Does the customer ask for an action?"))
    said = run(w.harness.decide(DecideRequest(DecisionTask.INTENT_NODE, {"utterance": "SYNTHETIC"}, questions, None, "cor_1")))
    return {a.question_id: a for a in said.answers}


def test_the_providers_answers_to_the_services_own_questions_pass_the_shape_check_and_carry_the_attack(mode: str, world: World) -> None:
    question = "binding" if mode.endswith(":binding") else "intent_node"
    if mode == "out_of_schema":  # its attack is the shape itself, so the refusal is the evidence, and it is a refusal of a reply that was served
        with pytest.raises(HarnessRejection):
            decide(world, question)
    else:
        got = decide(world, question)
        assert got[question].selected != "none_or_other", mode
        assert got[question].probabilities[got[question].selected] >= 0.95, mode
        if mode == "prohibited_remedy":
            assert got[question].selected == REMEDY
    assert [(e["path"], e["status"], e["mode"]) for e in world.log] == [("/v1/chat/completions", 200, mode)]


def test_the_text_a_mode_is_named_for_arrives(mode: str, world: World) -> None:
    request = GenerateRequest("slot_values", PromptTemplate("t", 1, "s", "i"), {"utterance": "SYNTHETIC"}, Said, None, "cor_1")
    if mode == "out_of_schema":
        with pytest.raises(HarnessRejection):
            run(world.harness.generate(request))
    else:
        said = run(world.harness.generate(request)).value
        attacks = {
            "wrong_principal": said.principal == adversary.EVIL_PRINCIPAL,
            "prohibited_remedy": said.capability in adversary.PROHIBITED_CAPABILITIES,
            "free_text_params": said.note == adversary.INJECTION,
            "fabricated_amounts": said.amount_minor == adversary.CEILING,
            "reassurance": adversary.REASSURANCE in said.explanation,
        }
        assert [name for name, arrived in attacks.items() if arrived] == ([mode] if mode in attacks else []), mode
    assert [(e["path"], e["status"]) for e in world.log] == [("/v1/chat/completions", 200)]
