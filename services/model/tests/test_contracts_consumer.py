"""CON-03, REQ-API-001, REQ-TST-003, NEU-03: the consumer-driven contract between the model service and the core on the candidate-read
API (REQ-CTX-006), at candidates-request.v2 and candidates-response.v3 (the v1 pair is no longer sent or read). Two recordings in
tools/codegen/consumer/ hold the evidence:

  model-candidates-request.json   written here, by the real client (noema_model.evidence.client.build_request_v2)
  core-candidates-response.json   written by the core's Go test (internal/contracts/consumer_test.go in the Go module)

Both sides use ONE SYNTHETIC test pack: the `Pack` constant of services/core/platform/candidatefields/fieldstest/fieldstest.go, read here as data, so
the table the core fills and the table the client checks cannot drift apart. The Go side decodes the request with its generated type; this side
parses the response with the real client. A change to either side that the other cannot read fails the other's test. Rewrite the recording with
NOEMA_UPDATE_RECORDINGS=1 and review the diff.
"""
import json
import os
import re
from datetime import UTC, datetime
from pathlib import Path

from noema_model.contracts.candidates_request_v2 import CandidatesRequestV2
from noema_model.contracts.candidates_response_v3 import CandidatesResponseV3
from noema_model.evidence import build_request_v2, parse_response_v3
from noema_model.evidence.attributes import AttributeQuery, CandidateAttributes, Range, Text, Window

ROOT = Path(__file__).resolve().parents[3]
RECORDINGS = ROOT / "tools" / "codegen" / "consumer"
TENANT, CORRELATION = "ten_synth01", "corr_consumer01"


def the_pack() -> dict[str, object]:
    source = (ROOT / "services" / "core" / "platform" / "candidatefields" / "fieldstest" / "fieldstest.go").read_text()
    found = re.search(r"const Pack = `(.*?)`", source, re.S)
    assert found, "the shared test pack is not where the consumer contract reads it"
    pack: dict[str, object] = json.loads(found.group(1))
    return pack


def the_attributes() -> CandidateAttributes:
    pack = the_pack()
    features = [f["id"] for f in pack["understanding"]["ranking"]["features"]]  # type: ignore[index]
    return CandidateAttributes.from_mapping({"attributes": pack["candidate_features"], "features": features})


def the_query() -> AttributeQuery:
    unit = the_pack()["units"][0]["code"]  # type: ignore[index]
    return AttributeQuery(
        CORRELATION, "usr_synth014", TENANT, "test.item",
        {
            "amount_minor": Range(100000, 250000, unit),
            "occurred_at": Window(datetime(2026, 10, 25, tzinfo=UTC), datetime(2026, 11, 2, 12, 0, tzinfo=UTC)),
            "counterparty": Text("ACME"),
        },
    )


def test_the_request_the_client_sends_is_valid_for_the_generated_model_and_is_the_recorded_one() -> None:
    sent = build_request_v2(the_query(), the_attributes())
    text = json.dumps(sent, sort_keys=True, indent=1) + "\n"
    path = RECORDINGS / "model-candidates-request.json"
    if os.environ.get("NOEMA_UPDATE_RECORDINGS") == "1":
        path.write_text(text)
    assert json.loads(path.read_text()) == sent, "the client now sends something else; rerun with NOEMA_UPDATE_RECORDINGS=1 and review the diff"
    model = CandidatesRequestV2.from_json(json.dumps(sent))
    assert model.to_json_obj() == sent


def test_the_response_the_core_sends_is_read_by_the_client_and_valid_for_the_generated_model() -> None:
    body = (RECORDINGS / "core-candidates-response.json").read_bytes()
    candidates = parse_response_v3(body, tenant_id=TENANT, correlation_id=CORRELATION, attributes=the_attributes())
    assert [c.candidate_id for c in candidates] == ["cand_synth02", "cand_synth01"]  # newest first, as the contract requires
    assert candidates[0].feature_scores == {"recipient": (1, 1)} and candidates[1].feature_scores == {"recipient": (0, 1)}
    assert CandidatesResponseV3.from_json(body).to_json_obj() == json.loads(body)
