"""UND-08 (A790; REQ-INT-002, PUS-04; INV-02, INV-29; AGENT-13): the compile response carries the failovers of its own turn. `{intent_object, canonical_input}` gains an optional member
`failovers`, a list of `{from_provider, to_provider, reason}` with the reason one of the Record's PROVIDER_ERROR, TIMEOUT or REFUSED_REPLY; it is present only when a provider failed over
and holds ids and codes only (no text, no request, no reply). It is data for the core's log: nothing in the answer depends on it (INV-02). All data is SYNTHETIC."""

import json
from collections.abc import Mapping
from typing import Any

from fastapi.testclient import TestClient

from noema_model.harness import AttemptOutcome, AttemptRecord, CallRecord, Harness
from noema_model.main import create_app
from noema_model.platform.telemetry import InMemoryTelemetry
from noema_model.providers.llm.base import ProviderError, ProviderFailure
from noema_model.understanding.compiler import CompileService, ProviderUnavailable
from noema_model.understanding.compiler.compiler import PipelineCompiler
from noema_model.understanding.compiler.failovers import MAX_FAILOVERS, collecting, note
from noema_model.harness.config import load_harness_config
from tests.support import MASKING, ManualClock, ScriptedProvider, raw_config, run
from tests.support_pipeline import FakeSource, full_routes
from tests.test_compile_compiler import CANONICAL, CONFIG, LEXICON, Minter, Packs, g_a
from tests.test_compile_route import CANONICAL as ROUTE_CANONICAL
from tests.test_compile_route import PACK_REF, ROUTE, Compiler, proposal

ROUTE_BODY = {"canonical_input": ROUTE_CANONICAL, "pack_ref": PACK_REF}


def attempt(provider: str, outcome: AttemptOutcome) -> AttemptRecord:
    return AttemptRecord(provider=provider, model_version="m1", model_version_reported=None, outcome=outcome, latency_ms=1, tokens_in=None, tokens_out=None, rate=None, cost_micro=None, kind="llm")


def call(*attempts: AttemptRecord) -> CallRecord:
    return CallRecord(route="decide", template_id="t", template_version=1, template_digest="d", input_digest="i", truncated_fields=(), attempts=attempts, provider=attempts[-1].provider,
                      model_version="m1", latency_ms=1, tokens_in=0, tokens_out=0, cost_micro=None, cost_currency=None, cost_rate_as_of=None, cost_complete=True)


def noted(*calls: CallRecord) -> list[dict[str, str]]:
    with collecting() as found:
        note(calls)
    return found


def test_each_kind_of_failure_gives_one_of_the_three_reasons_of_the_record() -> None:
    cases = {
        AttemptOutcome.TIMEOUT: "TIMEOUT", AttemptOutcome.RATE_LIMITED: "PROVIDER_ERROR", AttemptOutcome.UNAVAILABLE: "PROVIDER_ERROR", AttemptOutcome.REJECTED: "PROVIDER_ERROR",
        AttemptOutcome.MALFORMED: "PROVIDER_ERROR", AttemptOutcome.VERSION_MISMATCH: "PROVIDER_ERROR", AttemptOutcome.BREAKER_OPEN: "PROVIDER_ERROR", AttemptOutcome.UNSUPPORTED: "PROVIDER_ERROR",
        AttemptOutcome.OUTPUT_MISMATCH: "REFUSED_REPLY", AttemptOutcome.OUTPUT_TRUNCATED: "REFUSED_REPLY", AttemptOutcome.OUTPUT_REFUSED: "REFUSED_REPLY",
    }
    for outcome, reason in cases.items():
        assert noted(call(attempt("alpha", outcome), attempt("beta", AttemptOutcome.OK))) == [{"from_provider": "alpha", "to_provider": "beta", "reason": reason}], outcome


def test_a_call_that_needed_no_failover_adds_nothing_and_a_call_outside_a_collection_is_ignored() -> None:
    assert noted(call(attempt("alpha", AttemptOutcome.OK))) == []
    note([call(attempt("alpha", AttemptOutcome.TIMEOUT), attempt("beta", AttemptOutcome.OK))])  # nobody collecting: nothing happens, nothing is raised


def test_the_failovers_of_every_call_are_kept_in_order_and_are_bounded() -> None:
    two = call(attempt("alpha", AttemptOutcome.TIMEOUT), attempt("beta", AttemptOutcome.UNAVAILABLE), attempt("gamma", AttemptOutcome.OK))
    assert [f["from_provider"] for f in noted(two, call(attempt("beta", AttemptOutcome.TIMEOUT), attempt("alpha", AttemptOutcome.OK)))] == ["alpha", "beta", "beta"]
    many = [call(attempt("alpha", AttemptOutcome.TIMEOUT), attempt("beta", AttemptOutcome.OK))] * (MAX_FAILOVERS + 5)
    assert len(noted(*many)) == MAX_FAILOVERS


def test_two_collections_do_not_see_each_others_failovers() -> None:
    with collecting() as first:
        note([call(attempt("alpha", AttemptOutcome.TIMEOUT), attempt("beta", AttemptOutcome.OK))])
        with collecting() as second:
            note([call(attempt("beta", AttemptOutcome.TIMEOUT), attempt("alpha", AttemptOutcome.OK))])
        note([call(attempt("gamma", AttemptOutcome.TIMEOUT), attempt("alpha", AttemptOutcome.OK))])  # after the inner one: back to the outer collection
    assert [f["from_provider"] for f in first] == ["alpha", "gamma"] and [f["from_provider"] for f in second] == ["beta"]


class FailingOverCompiler(Compiler):
    """The route's collaborator, which notes a failover as the real compiler does after its pipeline."""

    async def compile(self, canonical_input: Mapping[str, Any], pack_ref: str, open_intent: Mapping[str, Any] | None) -> bytes:
        note([call(attempt("alpha", AttemptOutcome.TIMEOUT), attempt("beta", AttemptOutcome.OK))])
        return await super().compile(canonical_input, pack_ref, open_intent)


def _client(compiler: Compiler) -> TestClient:
    from tests.test_compile_route import Packs as RoutePacks
    service = CompileService(compiler=compiler, packs=RoutePacks(), max_proposal_bytes=65536, timeout_s=5.0, max_request_bytes=65536)
    return TestClient(create_app(check=lambda: (True, "ok"), compile_service=service), raise_server_exceptions=False)


def test_the_answer_carries_the_failovers_of_its_turn_and_nothing_else_changes() -> None:
    reply = json.dumps(proposal()).encode()
    plain = _client(Compiler(reply=reply)).post(ROUTE, json=ROUTE_BODY)
    over = _client(FailingOverCompiler(reply=reply)).post(ROUTE, json=ROUTE_BODY)
    assert plain.status_code == over.status_code == 200
    assert set(plain.json()) == {"intent_object", "canonical_input"}  # no failover: the member is absent, the answer is as before
    assert over.json()["failovers"] == [{"from_provider": "alpha", "to_provider": "beta", "reason": "TIMEOUT"}]
    assert {k: v for k, v in over.json().items() if k != "failovers"} == plain.json()


def test_the_real_compiler_notes_the_failover_of_a_dead_first_provider() -> None:
    routes = {n: {"default": ["alpha", "beta"], "by_locale": {}} for n in full_routes()}
    dead = ScriptedProvider("alpha", [ProviderError(ProviderFailure.UNAVAILABLE, 503)])
    harness = Harness(load_harness_config(raw_config(providers=("alpha", "beta"), routes=routes)), {"alpha": dead, "beta": g_a(name="beta", version="model-beta-2026-01-01")}, ManualClock(), InMemoryTelemetry(), masking=MASKING)
    compiler = PipelineCompiler({"fin@1.0.0": CONFIG}, LEXICON, harness, FakeSource(), Minter())
    service = CompileService(compiler, Packs(), max_proposal_bytes=65536, timeout_s=30.0, max_request_bytes=65536)
    with collecting() as found:
        run(service.run(CANONICAL, "fin@1.0.0", None))
    assert found and all(f == {"from_provider": "alpha", "to_provider": "beta", "reason": "PROVIDER_ERROR"} for f in found)



# --- the all-providers-down answer (A798): the PROVIDER_UNAVAILABLE envelope carries the optional `failovers` too --------------------------------------------------------------------


class DownCompiler(FailingOverCompiler):
    """The route's collaborator when every provider failed: it notes the failover it saw and then raises, as the real compiler does."""

    async def compile(self, canonical_input: Mapping[str, Any], pack_ref: str, open_intent: Mapping[str, Any] | None) -> bytes:
        note([call(attempt("alpha", AttemptOutcome.UNAVAILABLE), attempt("beta", AttemptOutcome.TIMEOUT))])
        raise ProviderUnavailable


def test_the_all_down_envelope_carries_the_failovers_the_turn_saw() -> None:
    r = _client(DownCompiler()).post(ROUTE, json=ROUTE_BODY)
    assert r.status_code == 502
    body = r.json()
    assert body["error"]["code"] == "PROVIDER_UNAVAILABLE" and body["error"]["retryable"] is True
    assert body["failovers"] == [{"from_provider": "alpha", "to_provider": "beta", "reason": "PROVIDER_ERROR"}]
    assert set(body) == {"error", "failovers"}


def test_an_all_down_envelope_with_no_failover_has_no_member_and_other_errors_never_carry_one() -> None:
    plain = _client(Compiler(error=ProviderUnavailable())).post(ROUTE, json=ROUTE_BODY)
    assert plain.status_code == 502 and set(plain.json()) == {"error"}
    invalid = _client(Compiler(reply=b"{}")).post(ROUTE, json={"pack_ref": PACK_REF})  # a request the route refuses
    assert invalid.status_code == 422 and set(invalid.json()) == {"error"}


def test_the_real_compiler_with_every_provider_dead_answers_502_with_the_failovers() -> None:
    routes = {n: {"default": ["alpha", "beta"], "by_locale": {}} for n in full_routes()}
    dead_a = ScriptedProvider("alpha", [ProviderError(ProviderFailure.UNAVAILABLE, 503)])
    dead_b = ScriptedProvider("beta", [ProviderError(ProviderFailure.TIMEOUT)])
    harness = Harness(load_harness_config(raw_config(providers=("alpha", "beta"), routes=routes)), {"alpha": dead_a, "beta": dead_b}, ManualClock(), InMemoryTelemetry(), masking=MASKING)
    compiler = PipelineCompiler({"fin@1.0.0": CONFIG}, LEXICON, harness, FakeSource(), Minter())
    service = CompileService(compiler, Packs(), max_proposal_bytes=65536, timeout_s=30.0, max_request_bytes=65536)
    r = TestClient(create_app(check=lambda: (True, "ok"), compile_service=service), raise_server_exceptions=False).post(ROUTE, json={"canonical_input": CANONICAL, "pack_ref": "fin@1.0.0"})
    assert r.status_code == 502 and r.json()["error"]["code"] == "PROVIDER_UNAVAILABLE"
    found = r.json().get("failovers", [])
    assert found and all(set(f) == {"from_provider", "to_provider", "reason"} and f["from_provider"] in ("alpha", "beta") for f in found)


# A831 (the Architect, 2 Dec 2026; interim, relayed): the Python side of the compile route enforces what errors.v2 says too: `failovers` only beside PROVIDER_UNAVAILABLE. The one builder of
# the envelope refuses any other code with failovers, instead of sending an envelope the schema, the Go client and the UI parser would all refuse.
import pytest  # noqa: E402

from noema_model.contracts.errors_v2 import ErrorsV2ErrorCode  # noqa: E402
from noema_model.understanding.compiler.route import _envelope  # noqa: E402

ONE_FAILOVER = [{"from_provider": "alpha", "to_provider": "beta", "reason": "TIMEOUT"}]


@pytest.mark.parametrize("code", [c for c in ErrorsV2ErrorCode if c is not ErrorsV2ErrorCode.PROVIDER_UNAVAILABLE], ids=lambda c: c.value)
def test_an_envelope_of_another_code_never_carries_failovers(code: ErrorsV2ErrorCode) -> None:
    with pytest.raises(ValueError, match="PROVIDER_UNAVAILABLE"):
        _envelope(500, code, "m", False, "corr_4c21f9", ONE_FAILOVER)


def test_the_provider_unavailable_envelope_still_carries_them_and_no_failovers_is_no_member() -> None:
    carried = _envelope(502, ErrorsV2ErrorCode.PROVIDER_UNAVAILABLE, "m", True, "corr_4c21f9", ONE_FAILOVER)
    assert json.loads(bytes(carried.body))["failovers"] == ONE_FAILOVER
    for code in ErrorsV2ErrorCode:
        assert "failovers" not in json.loads(bytes(_envelope(500, code, "m", code is ErrorsV2ErrorCode.PROVIDER_UNAVAILABLE, "corr_4c21f9", None).body))
