"""UND-16: the acceptance run's pool, at its configured size, covers the pipeline's concurrent fan-out (REQ-INT-002, REQ-TST-010; INV-16, INV-02).

Run 44521380842 refused the fifth of the five calls the pipeline starts together (the quiet injection screen) because the pool held four workers; the screen was silently empty. Here the real
pipeline and the real harness run against a scripted model (SYNTHETIC), each call holding a worker of the real `BoundedBlockingPool` for a moment as a blocking HTTP call would, and the pool
refuses as `UrllibTransport` does (`ProviderError(UNAVAILABLE, local=True)`). No socket, no key."""

import asyncio
import sys
import threading
from datetime import UTC, datetime
from pathlib import Path
from types import SimpleNamespace
from typing import Any

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[3]))

from noema_model.harness import AttemptOutcome  # noqa: E402
from noema_model.platform.blocking import BoundedBlockingPool, PoolSaturated  # noqa: E402
from noema_model.providers.llm.base import ProviderError, ProviderFailure, ProviderRequest, ProviderResponse  # noqa: E402
from noema_model.understanding.pipeline import Outcome, run_pipeline  # noqa: E402
from noema_model.understanding.pipeline.types import PipelineResult  # noqa: E402
from benchmark.bakeoff.budget import BudgetGuard  # type: ignore[import-not-found,unused-ignore]  # noqa: E402
from benchmark.compile_acceptance.build import POOL_SIZE, build_backend  # type: ignore[import-not-found,unused-ignore]  # noqa: E402
from benchmark.compile_acceptance.recording import Recorder  # type: ignore[import-not-found,unused-ignore]  # noqa: E402
from tests.support import run  # noqa: E402
from tests.support_pipeline import G_A, GOOD_MENTIONS, FakeSource, ScriptedModel, candidate, harness_for, make_input, no_errors, normaliser, pipeline_config  # noqa: E402


STAGES = (1, 5, 1)  # the calls each stage of the pipeline starts together: the node classification, the fan-out of the run's finding, the candidates' screening
GATE_GUARD_S = 10.0  # only a guard against a hung test (the pipeline changed shape): a stage's gate opens by count, never by time
LATE_START_S = 0.1  # a start later than the old 50 ms hold: it forces the old control to fail, and the gate to hold the workers until the late call arrives
LATE_CALL_TIMEOUT_MS = 5_000  # the harness call timeout of the late-start runs: far above LATE_START_S, so a loaded runner cannot cancel the late call before it reaches the pool (a test value, no product setting)


class PooledModel:
    """The scripted model behind a real bounded pool. A call that gets a worker holds it until every call of its stage has either taken a worker or been refused (a gate that opens by count, not by
    time), so the pool's refusals depend only on its size, never on how late the host starts a call. A full pool refuses at once, as the real transport does."""

    name = "alpha"

    def __init__(self, pool: BoundedBlockingPool) -> None:
        self._inner, self._pool = ScriptedModel(answers=G_A, mentions=GOOD_MENTIONS), pool
        self._lock, self.in_flight, self.most_in_flight, self.refused = threading.Lock(), 0, 0, 0
        self._outcomes = 0
        self._gates = [threading.Event() for _ in STAGES]
        self._seen = [0 for _ in STAGES]

    def _register(self) -> threading.Event | None:
        """Count one call's outcome (a worker taken, or a refusal) against its stage; the stage's gate opens with its last call. A call beyond the known shape belongs to no stage."""
        index = self._outcomes
        self._outcomes += 1
        for stage, size in enumerate(STAGES):
            if index < size:
                break
            index -= size
        else:
            return None
        self._seen[stage] += 1
        if self._seen[stage] >= STAGES[stage]:
            self._gates[stage].set()
        return self._gates[stage]

    def _hold(self) -> None:
        with self._lock:
            self.in_flight += 1
            self.most_in_flight = max(self.most_in_flight, self.in_flight)
            gate = self._register()
        if gate is not None:
            assert gate.wait(GATE_GUARD_S), "the stage never completed"
        with self._lock:
            self.in_flight -= 1

    async def complete(self, request: ProviderRequest) -> ProviderResponse:
        try:
            await self._pool.run(self._hold)
        except PoolSaturated:
            with self._lock:
                self.refused += 1
                self._register()
            raise ProviderError(ProviderFailure.UNAVAILABLE, local=True) from None
        return await self._inner.complete(request)


class LatePool:
    """A host that is slow to start one call (a loaded CI runner): the `nth` call to reach the pool (here the last of the fan-out, after the node classification) is held back by `stall_s` before it asks for a worker. This is how the run's flake is forced on purpose."""

    def __init__(self, pool: BoundedBlockingPool, *, nth: int, stall_s: float) -> None:
        self._pool, self._nth, self._stall_s, self._arrivals = pool, nth, stall_s, 0

    async def run(self, call: Any) -> Any:
        self._arrivals += 1
        if self._arrivals == self._nth:
            await asyncio.sleep(self._stall_s)
        return await self._pool.run(call)


def pipeline_at(workers: int, *, late_fifth_s: float = 0.0) -> tuple[PooledModel, PipelineResult]:
    pool = BoundedBlockingPool(workers, name="test-llm")
    model = PooledModel(LatePool(pool, nth=1 + STAGES[1], stall_s=late_fifth_s) if late_fifth_s else pool)  # type: ignore[arg-type]
    harness, _ = harness_for(model, timeout_ms=LATE_CALL_TIMEOUT_MS if late_fifth_s else None)  # type: ignore[arg-type]
    try:
        result = run(run_pipeline(make_input(), pipeline_config(), harness, FakeSource((candidate("a"),)), normaliser, no_errors))
    finally:
        pool.close()
    return model, result


def test_at_the_acceptance_pool_size_no_call_of_the_fan_out_is_refused() -> None:
    """The size the acceptance run uses: five calls in flight at once, none refused, the screen answered."""
    model, result = pipeline_at(POOL_SIZE)
    assert model.most_in_flight == 5 and model.refused == 0
    assert result.outcome is Outcome.PROPOSED and "utterance" in result.injection_signals
    assert all(c.attempts[0].outcome is AttemptOutcome.OK for c in result.calls)


def test_at_the_old_size_of_four_the_fifth_call_is_refused_and_the_screen_is_silently_empty() -> None:
    """The control: the run's finding reproduced, so the test above can fail for the right reason."""
    model, result = pipeline_at(4)
    assert model.refused >= 1 and model.most_in_flight == 4
    refused = [c for c in result.calls if c.attempts[0].outcome is AttemptOutcome.UNAVAILABLE]
    assert len(refused) >= 1
    assert "utterance" not in result.injection_signals


def test_the_control_refuses_the_fifth_call_however_late_the_host_starts_it() -> None:
    """The flake (noema#1182, job 145733084658: `assert (0 >= 1)`): the control held a worker for 50 ms of real time, so a fifth call that reached the pool after the first four had
    finished found a free worker and was not refused. The hold must last until all five calls have reached the pool, so a late start changes nothing (REQ-TST-010; AGENT-12: no timing in a fault)."""
    model, result = pipeline_at(4, late_fifth_s=LATE_START_S)
    assert model.refused == 1 and model.most_in_flight == 4
    assert "utterance" not in result.injection_signals


def test_the_acceptance_size_still_holds_all_five_however_late_the_host_starts_the_fifth() -> None:
    model, result = pipeline_at(POOL_SIZE, late_fifth_s=LATE_START_S)
    assert model.most_in_flight == 5 and model.refused == 0
    assert "utterance" in result.injection_signals


def test_the_live_backend_builds_its_transport_with_the_acceptance_pool_size(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    """The size the run uses is the size the wire transport is built with (nothing sends: the transport is a recorder of its own arguments)."""
    from noema_model.providers.llm import transport as wire

    built: list[dict[str, Any]] = []

    class Capture:
        def __init__(self, **kwargs: Any) -> None:
            built.append(kwargs)

    monkeypatch.setattr(wire, "UrllibTransport", Capture)
    rec = Recorder(tmp_path / "out", run_id="r1", provider="openai", model_id="gpt-6-luna", now=lambda: datetime(2026, 11, 19, tzinfo=UTC))
    args = SimpleNamespace(harness_config="benchmark/decisions/harness-gpt-6-luna.json", pack_ref="fin@1.0.0")
    build_backend(False, {"OPENAI_API_KEY": "sk-synthetic-canary-9f3a-not-a-key"}, BudgetGuard(limit_micros=1), rec, args)
    assert built == [{"pool_size": POOL_SIZE}]
