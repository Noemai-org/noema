"""AMB-03 (REQ-AMB-004; INV-02, INV-29, AGENT-15): a pack that binds the other party's last four digits (`PARTY_CONTAINER_SUFFIX`) and says how a set without them reads
(`display_template_fallback`) sends every provider the same bytes and gives the same proposal, whether or not the core's rows carry the value. All data is SYNTHETIC.
"""

import copy
from dataclasses import replace
from typing import Any

from noema_model.understanding.compiler.compiler import PipelineCompiler
from noema_model.understanding.compiler.packconfig import load_pipeline_config
from tests.support_pipeline import OUT_OF_SCOPE, PACK, ROOT, FakeSource, ScriptedModel, harness_for
from tests.test_compile_compiler import LEXICON, Minter, compile_bytes, g_a, row

FIELD, VALUE = "zzlast4", "3334"


def _bound(pack: dict[str, Any]) -> dict[str, Any]:
    out = copy.deepcopy(pack)
    changed = 0
    for node in out["intent_nodes"]:
        if "disambiguation" in node:
            node["disambiguation"]["display_template_fallback"] = node["disambiguation"]["display_template"]
            node["disambiguation"]["display_template"] = "to {attr:%s}" % FIELD
            changed += 1
    assert changed > 1  # every node that asks about candidates carries it
    out["candidate_features"].append({"key": FIELD, "value_type": "STRING", "source_role": "PARTY_CONTAINER_SUFFIX"})
    return out


def _compiled(pack: dict[str, Any], extra: dict[str, str | int | bool] | None = None) -> tuple[ScriptedModel, bytes]:
    config = load_pipeline_config(pack, ROOT / "packs", out_of_scope_node=OUT_OF_SCOPE)
    model = g_a()
    rows = tuple(replace(r, fields={**r.fields, **(extra or {})}) for r in (row("a"), row("b")))
    compiler = PipelineCompiler({"fin@1.0.0": config}, LEXICON, harness_for(model)[0], FakeSource(rows), Minter())
    return model, compile_bytes(compiler)


def test_the_binding_and_the_value_change_no_request_byte_and_no_proposal() -> None:
    before, proposal = _compiled(PACK)
    after, same = _compiled(_bound(PACK))
    assert before.requests and after.requests == before.requests and same == proposal
    stated, still = _compiled(_bound(PACK), {FIELD: VALUE})
    assert stated.requests == before.requests and still == proposal
    assert not any(word in repr(request) for request in stated.requests for word in (FIELD, VALUE))
