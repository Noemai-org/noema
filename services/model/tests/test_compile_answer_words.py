"""AMB-03 (REQ-AMB-005; INV-02, INV-29, AGENT-15): the filler words of an answer (`disambiguation.answer_words`) are data for the core alone. A pack that gains them sends every provider the same
bytes and gives the same proposal, through the production loader (`load_pipeline_config`) and the whole pipeline. All data is SYNTHETIC.
"""

import copy
from typing import Any

from noema_model.understanding.compiler.compiler import PipelineCompiler
from noema_model.understanding.compiler.packconfig import load_pipeline_config
from tests.support_pipeline import OUT_OF_SCOPE, PACK, ROOT, FakeSource, ScriptedModel, harness_for
from tests.test_compile_compiler import LEXICON, Minter, compile_bytes, g_a, row

WORDS = ["zzfiller", "zzending"]


def _with_words(pack: dict[str, Any]) -> dict[str, Any]:
    out = copy.deepcopy(pack)
    changed = 0
    for node in out["intent_nodes"]:
        if "disambiguation" in node:
            node["disambiguation"]["answer_words"] = WORDS
            changed += 1
    assert changed > 1  # every node that asks about candidates carries them
    return out


def _compiled(pack: dict[str, Any]) -> tuple[ScriptedModel, bytes]:
    config = load_pipeline_config(pack, ROOT / "packs", out_of_scope_node=OUT_OF_SCOPE)
    model = g_a()
    compiler = PipelineCompiler({"fin@1.0.0": config}, LEXICON, harness_for(model)[0], FakeSource((row("a"), row("b"))), Minter())
    return model, compile_bytes(compiler)


def test_filler_words_change_no_request_byte_and_no_proposal() -> None:
    before, proposal = _compiled(PACK)
    after, same = _compiled(_with_words(PACK))
    assert before.requests and after.requests == before.requests and same == proposal
    assert not any(word in repr(request) for request in after.requests for word in WORDS)
