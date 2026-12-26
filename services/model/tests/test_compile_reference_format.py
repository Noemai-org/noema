"""AMB-01 (US-07; INV-02, INV-29, AGENT-15): how the reference of a resource is written (`resource_kinds.<kind>.reference_format`) is data for the core alone. A pack that gains it sends every provider
the same bytes and gives the same proposal, through the production loader (`load_pipeline_config`) and the whole pipeline. All data is SYNTHETIC.
"""

import copy
from typing import Any

from noema_model.understanding.compiler.compiler import PipelineCompiler
from noema_model.understanding.compiler.packconfig import load_pipeline_config
from tests.support_pipeline import OUT_OF_SCOPE, PACK, ROOT, FakeSource, ScriptedModel, harness_for
from tests.test_compile_compiler import LEXICON, Minter, compile_bytes, g_a, row

PREFIX = "ZZREF-"


def _with_format(pack: dict[str, Any]) -> dict[str, Any]:
    out = copy.deepcopy(pack)
    kinds = {slot["resource_kind"] for node in out["intent_nodes"] for slot in node["slots"] if slot.get("resolution") == "candidate_search"}
    assert kinds
    for kind in kinds:
        out.setdefault("resource_kinds", {}).setdefault(kind, {})["reference_format"] = {"prefix": PREFIX, "min_digits": 1, "max_digits": 12}
    return out


def _compiled(pack: dict[str, Any]) -> tuple[ScriptedModel, bytes]:
    config = load_pipeline_config(pack, ROOT / "packs", out_of_scope_node=OUT_OF_SCOPE)
    model = g_a()
    compiler = PipelineCompiler({"fin@1.0.0": config}, LEXICON, harness_for(model)[0], FakeSource((row("a"), row("b"))), Minter())
    return model, compile_bytes(compiler)


def test_a_reference_format_changes_no_request_byte_and_no_proposal() -> None:
    before, proposal = _compiled(PACK)
    after, same = _compiled(_with_format(PACK))
    assert before.requests and after.requests == before.requests and same == proposal
    assert not any(PREFIX in repr(request) for request in after.requests)
