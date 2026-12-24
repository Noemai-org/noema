"""N17 (ruling A905; INV-14, AGENT-04, REQ-CTX-006, REQ-AMB-002): the model-side candidate client reads its candidate attributes and its filters from the loaded pack, through
contracts/schemas/candidates-request.v2.json and candidates-response.v3.json. The client names no attribute, no feature and no currency: a pack's attribute table decides which filter keys may be sent and which attribute keys,
value types and feature ids may come back, so a second pack with other attributes needs no change in code. A response that does not match the pack is refused whole, never partly used."""

import inspect
import json
import re
from collections.abc import Mapping
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

import pytest

from noema_model.evidence import attributes as attributes_module
from noema_model.evidence import client as client_module
from noema_model.evidence.attributes import (
    AttributeQuery,
    CandidateAttributes,
    Equals,
    Range,
    Text,
    Window,
)
from noema_model.evidence.client import (
    CandidateResponseInvalid,
    EvidenceClient,
    EvidenceClientConfig,
    build_request_v2,
    parse_response_v3,
)
from noema_model.evidence.transport import HttpResponse
from noema_model.platform.config import ConfigError
from noema_model.understanding.pipeline import (
    CandidateRequestInvalid,
    CandidateScopeError,
    CandidateSourceError,
)
from tests.support import run

CONTRACTS = Path(__file__).resolve().parents[3] / "contracts"
SCHEMAS = CONTRACTS / "schemas"
FIX = CONTRACTS / "fixtures"
REQ_SCHEMA = json.loads((SCHEMAS / "candidates-request.v2.json").read_text())
RESP_SCHEMA = json.loads((SCHEMAS / "candidates-response.v3.json").read_text())
T = "ten_demo"
C = "corr_4c21f9"
P = "usr_ada01"

# SYNTHETIC attribute tables, the shape a pack's candidate member carries (the member itself is a later pack.v2 slice, A909 section 5.4).
PACK_A: dict[str, Any] = {
    "attributes": [
        {"key": "occurred_at", "value_type": "INTEGER", "filter": "WINDOW"},
        {"key": "amount", "value_type": "INTEGER", "filter": "RANGE"},
        {"key": "party", "value_type": "STRING", "filter": "TEXT"},
        {"key": "direction", "value_type": "STRING", "filter": "EQUALS", "values": ["OUTGOING", "INCOMING"]},
        {"key": "party_ref", "value_type": "STRING"},
        {"key": "alias_match", "value_type": "BOOLEAN"},
        {"key": "last4", "value_type": "STRING"},
        {"key": "count", "value_type": "INTEGER", "filter": "RANGE"},
    ],
    "features": ["party_match", "direction_fit"],
}
PACK_B: dict[str, Any] = {
    "attributes": [
        {"key": "plan_code", "value_type": "STRING", "filter": "EQUALS", "values": ["PREPAID_30", "POSTPAID"]},
        {"key": "data_mb", "value_type": "INTEGER", "filter": "RANGE"},
    ],
    "features": [],
}
A = CandidateAttributes.from_mapping(PACK_A)
B = CandidateAttributes.from_mapping(PACK_B)


def query(filters: Mapping[str, Any], kind: str = "fin.transaction") -> AttributeQuery:
    return AttributeQuery(correlation_id=C, principal_ref=P, tenant_id=T, resource_kind=kind, filters=filters)


def utc(text: str) -> datetime:
    return datetime.fromisoformat(text).astimezone(UTC)


# --- the client's constants equal the schemas ----------------------------------------------------------------------------

def test_the_constants_the_client_holds_equal_the_v2_and_v3_contracts() -> None:
    assert client_module.SCHEMA_VERSION_V2 == json.loads((FIX / "valid" / "candidates-request.v2" / "window_only.json").read_text())["schema_version"]
    assert client_module.MAX_CANDIDATES == RESP_SCHEMA["properties"]["candidates"]["maxItems"]
    assert client_module.TEXT_FILTER_MAX == REQ_SCHEMA["$defs"]["TextFilter"]["properties"]["text"]["maxLength"]
    assert client_module.MAX_FILTERS == REQ_SCHEMA["properties"]["filters"]["maxProperties"]
    assert attributes_module.MAX_ATTRIBUTES == RESP_SCHEMA["$defs"]["Candidate"]["properties"]["attributes"]["maxItems"]
    assert attributes_module.MAX_FEATURES == RESP_SCHEMA["$defs"]["Candidate"]["properties"]["feature_scores"]["maxProperties"]
    assert attributes_module.VALUE_TYPES == set(RESP_SCHEMA["$defs"]["Attribute"]["properties"]["value_type"]["enum"])
    assert attributes_module.FILTER_KINDS == {d["properties"]["kind"]["const"] for d in (REQ_SCHEMA["$defs"][n] for n in ("RangeFilter", "WindowFilter", "TextFilter", "EqualsFilter"))}
    assert attributes_module.KEY.pattern == REQ_SCHEMA["$defs"]["AttributeKey"]["pattern"] == RESP_SCHEMA["$defs"]["Key"]["pattern"]
    assert attributes_module.TOKEN.pattern == REQ_SCHEMA["$defs"]["EqualsFilter"]["properties"]["value"]["pattern"]
    masked = RESP_SCHEMA["$defs"]["MaskedString"]
    assert (client_module.STRING_MAX, masked["maxLength"]) == (64, 64)
    assert RESP_SCHEMA["additionalProperties"] is False and RESP_SCHEMA["$defs"]["Candidate"]["additionalProperties"] is False


# --- the pack's attribute table -------------------------------------------------------------------------------------------

def test_the_table_is_read_strictly_from_the_pack_data() -> None:
    assert set(A.attributes) == {a["key"] for a in PACK_A["attributes"]} and A.features == {"party_match", "direction_fit"}
    assert A.attributes["direction"].values == {"OUTGOING", "INCOMING"} and A.attributes["party"].values == frozenset()


@pytest.mark.parametrize("mutate", [
    lambda d: d.update(extra=1),
    lambda d: d["attributes"].append({"key": "Bad", "value_type": "STRING"}),
    lambda d: d["attributes"].append({"key": "amount", "value_type": "INTEGER"}),                       # a duplicate key
    lambda d: d["attributes"].append({"key": "x1", "value_type": "DECIMAL"}),
    lambda d: d["attributes"].append({"key": "x1", "value_type": "STRING", "filter": "CONTAINS"}),
    lambda d: d["attributes"].append({"key": "x1", "value_type": "STRING", "filter": "EQUALS"}),         # EQUALS needs the pack's value set
    lambda d: d["attributes"].append({"key": "x1", "value_type": "STRING", "values": ["A"]}),            # a value set without EQUALS
    lambda d: d["attributes"].append({"key": "x1", "value_type": "STRING", "filter": "EQUALS", "values": ["a"]}),
    lambda d: d["attributes"].append({"key": "x1", "value_type": "STRING", "filter": "EQUALS", "values": ["A", "A"]}),
    lambda d: d["attributes"].append({"key": "x1", "value_type": "STRING", "filter": "RANGE"}),         # RANGE is for an INTEGER
    lambda d: d["attributes"].append({"key": "x1", "value_type": "BOOLEAN", "filter": "TEXT"}),
    lambda d: d["attributes"].append({"key": "x1", "value_type": "STRING", "unknown": 1}),
    lambda d: d["features"].append("Bad"),
    lambda d: d["features"].append("party_match"),
    lambda d: d["attributes"].append({"key": "x1\n", "value_type": "STRING"}),                       # a pattern means the whole string: no line break after the key
    lambda d: d["features"].append("score\n"),
    lambda d: d["attributes"].append({"key": "x1", "value_type": "STRING", "filter": "EQUALS", "values": ["A\n"]}),
    lambda d: d.pop("features"),
    lambda d: d.update(attributes=[]),
    lambda d: d.update(attributes=[{"key": f"a{i}", "value_type": "BOOLEAN"} for i in range(17)]),
])
def test_a_malformed_table_is_refused_at_load(mutate: Any) -> None:
    doc = json.loads(json.dumps(PACK_A))
    mutate(doc)
    with pytest.raises(ConfigError):
        CandidateAttributes.from_mapping(doc)


# --- the request: filters keyed by pack attribute --------------------------------------------------------------------------

def test_a_request_equals_the_published_fixture_and_the_keys_are_the_packs() -> None:
    want = json.loads((FIX / "valid" / "candidates-request.v2" / "range_text_equals_and_window.json").read_text())
    got = build_request_v2(query({
        "occurred_at": Window(utc("2026-11-01T00:00:00+00:00"), utc("2026-11-08T00:00:00+00:00")),
        "amount": Range(1980000, 2020000, "NGN"), "party": Text("Ada"), "direction": Equals("OUTGOING"),
    }), A)
    assert got == want


def test_another_pack_needs_no_change_in_code() -> None:
    want = json.loads((FIX / "valid" / "candidates-request.v2" / "another_vertical_attribute.json").read_text())
    assert build_request_v2(query({"plan_code": Equals("PREPAID_30")}, kind="tel.subscription"), B) == want
    with pytest.raises(CandidateRequestInvalid):
        build_request_v2(query({"direction": Equals("OUTGOING")}, kind="tel.subscription"), B)  # pack A's key is not pack B's


def test_the_same_key_reads_its_value_set_from_the_pack() -> None:
    other = CandidateAttributes.from_mapping({"attributes": [{"key": "direction", "value_type": "STRING", "filter": "EQUALS", "values": ["PAYER", "PAYEE"]}], "features": []})
    assert build_request_v2(query({"direction": Equals("PAYER")}), other)["filters"] == {"direction": {"kind": "EQUALS", "value": "PAYER"}}
    with pytest.raises(CandidateRequestInvalid):
        build_request_v2(query({"direction": Equals("OUTGOING")}), other)


@pytest.mark.parametrize("filters", [
    {},                                                                                   # nothing to filter on is not widened to everything
    {"unknown_key": Text("x")},
    {"party": Range(1, 2)},                                                                # the kind does not fit the attribute
    {"amount": Text("x")},
    {"alias_match": Equals("TRUE")},                                                       # an attribute the pack does not let a caller filter on
    {"direction": Equals("SIDEWAYS")},
    {"party": Text("")},
    {"party": Text("   ")},
    {"party": Text("a" * 65)},
    {"amount": Range(5, 1)},
    {"amount": Range(-1, 1)},
    {"amount": Range(0, 9007199254740992)},
    {"amount": Range(1, 2, "ngn")},
    {"count": Range(1.5, 2)},  # type: ignore[arg-type]
    {"occurred_at": Window(datetime(2026, 11, 8), datetime(2026, 11, 9))},  # noqa: DTZ001  (not timezone-aware, on purpose)
    {"occurred_at": Window(utc("2026-11-09T00:00:00+00:00"), utc("2026-11-01T00:00:00+00:00"))},
])
def test_a_filter_the_pack_does_not_allow_is_refused_never_dropped(filters: Mapping[str, Any]) -> None:
    with pytest.raises(CandidateRequestInvalid):
        build_request_v2(query(filters), A)


def test_the_identity_fields_and_the_resource_kind_are_checked_as_before() -> None:
    bad = [AttributeQuery(C, "acct_1", T, "fin.transaction", {"party": Text("x")}), AttributeQuery(C, P, "t", "fin.transaction", {"party": Text("x")}),
           AttributeQuery("c", P, T, "fin.transaction", {"party": Text("x")}), AttributeQuery(C, P, T, "Transaction", {"party": Text("x")}),
           AttributeQuery(C, P, T, None, {"party": Text("x")})]
    for q in bad:
        with pytest.raises(CandidateRequestInvalid):
            build_request_v2(q, A)


def test_a_control_character_in_a_text_filter_is_cleaned_before_it_is_sent() -> None:
    assert build_request_v2(query({"party": Text("A\u200bda\n")}), A)["filters"]["party"] == {"kind": "TEXT", "text": "Ada"}


# --- the response: attributes and feature scores checked against the pack --------------------------------------------------

def _doc(name: str) -> bytes:
    return (FIX / "valid" / "candidates-response.v3" / name).read_bytes()


@pytest.mark.parametrize("name,pack", [
    ("empty_no_match.json", A), ("one_candidate_with_scores.json", A), ("candidate_without_scores.json", A), ("candidate_with_no_attributes.json", A), ("another_vertical.json", None),
])
def test_every_valid_response_fixture_is_accepted_under_a_pack_that_declares_its_keys(name: str, pack: CandidateAttributes | None) -> None:
    body = _doc(name)
    doc = json.loads(body)
    table = pack or CandidateAttributes.from_mapping({"attributes": PACK_B["attributes"] + [{"key": "occurred_at", "value_type": "INTEGER"}], "features": []})
    got = parse_response_v3(body, tenant_id=doc["tenant_id"], correlation_id=doc["correlation_id"], attributes=table)
    assert [c.candidate_id for c in got] == [c["candidate_id"] for c in doc["candidates"]]


def test_the_values_are_read_exactly_and_typed() -> None:
    body = _doc("one_candidate_with_scores.json")
    (c,) = parse_response_v3(body, tenant_id=T, correlation_id=C, attributes=A)
    assert c.resource_ref == "fin.transaction:tx_1" and c.occurred_at == utc("2026-11-05T10:00:00+00:00")
    assert c.attributes["amount"].value == 2000000 and c.attributes["amount"].unit == "NGN"
    assert c.attributes["direction"].value == "OUTGOING" and c.attributes["alias_match"].value is True and c.attributes["alias_match"].unit is None
    assert c.feature_scores == {"party_match": (1, 1), "direction_fit": (0, 1)}


@pytest.mark.parametrize("name", sorted(json.loads((FIX / "invalid" / "candidates-response.v3" / "expectations.json").read_text())))
def test_every_invalid_response_fixture_is_refused_whole(name: str) -> None:
    body = (FIX / "invalid" / "candidates-response.v3" / name).read_bytes()
    doc = json.loads(body)
    with pytest.raises(CandidateResponseInvalid):
        parse_response_v3(body, tenant_id=doc.get("tenant_id", T), correlation_id=doc.get("correlation_id", C), attributes=A)


def _with(mutate: Any) -> bytes:
    doc = json.loads(_doc("one_candidate_with_scores.json"))
    mutate(doc["candidates"][0])
    return json.dumps(doc).encode()


@pytest.mark.parametrize("mutate", [
    lambda c: c["attributes"].append({"key": "surprise", "value_type": "STRING", "value": "x"}),               # a schema-valid key the pack does not declare
    lambda c: c["attributes"].append({"key": "amount", "value_type": "INTEGER", "value": 1}),                 # a key twice
    lambda c: c["attributes"].__setitem__(1, {"key": "direction", "value_type": "INTEGER", "value": 1}),     # a type the pack did not declare for the key
    lambda c: c["attributes"].__setitem__(1, {"key": "direction", "value_type": "STRING", "value": "SIDEWAYS"}),  # outside the pack's value set
    lambda c: c["feature_scores"].update(surprise={"numerator": 1, "denominator": 1}),                       # a feature the pack does not declare
    lambda c: c["feature_scores"].update(party_match={"numerator": 2, "denominator": 1}),                    # a share above one
])
def test_a_response_the_pack_does_not_describe_is_refused_whole(mutate: Any) -> None:
    with pytest.raises(CandidateResponseInvalid):
        parse_response_v3(_with(mutate), tenant_id=T, correlation_id=C, attributes=A)


def test_the_answer_must_be_for_this_request_and_in_order() -> None:
    body = _doc("one_candidate_with_scores.json")
    with pytest.raises(CandidateResponseInvalid):
        parse_response_v3(body, tenant_id="ten_other", correlation_id=C, attributes=A)
    with pytest.raises(CandidateResponseInvalid):
        parse_response_v3(body, tenant_id=T, correlation_id="corr_other", attributes=A)
    doc = json.loads(body)
    first, second = json.loads(json.dumps(doc["candidates"][0])), json.loads(json.dumps(doc["candidates"][0]))
    second["candidate_id"], second["occurred_at"] = "cand_002", "2026-11-06T10:00:00Z"
    doc["candidates"] = [first, second]  # older first
    with pytest.raises(CandidateResponseInvalid):
        parse_response_v3(json.dumps(doc).encode(), tenant_id=T, correlation_id=C, attributes=A)
    doc["candidates"] = [second, second]
    with pytest.raises(CandidateResponseInvalid):
        parse_response_v3(json.dumps(doc).encode(), tenant_id=T, correlation_id=C, attributes=A)


@pytest.mark.parametrize("body", [b"not json", b"[]", b'{"schema_version":"3.0"}', b'{"schema_version":"2.0","tenant_id":"ten_demo","correlation_id":"corr_4c21f9","candidates":[]}',
                                  b'{"schema_version":"3.0","tenant_id":"ten_demo","correlation_id":"corr_4c21f9","candidates":[],"extra":1}', b'{"x":NaN}'])
def test_a_body_that_is_not_the_contract_is_refused(body: bytes) -> None:
    with pytest.raises(CandidateResponseInvalid):
        parse_response_v3(body, tenant_id=T, correlation_id=C, attributes=A)


# --- the call -------------------------------------------------------------------------------------------------------------

class Recorder:
    def __init__(self, status: int, body: bytes) -> None:
        self.status, self.body = status, body
        self.sent: list[tuple[str, dict[str, str], Any, float, int]] = []

    async def post(self, url: str, headers: Mapping[str, str], body: bytes, timeout_s: float, max_bytes: int) -> HttpResponse:
        self.sent.append((url, dict(headers), json.loads(body), timeout_s, max_bytes))
        return HttpResponse(self.status, self.body)


def _client(status: int, body: bytes) -> tuple[EvidenceClient, Recorder]:
    transport = Recorder(status, body)
    return EvidenceClient(EvidenceClientConfig("https://core.test", 1500, 65536), transport), transport


def test_fetch_by_attributes_posts_the_v2_request_and_returns_the_parsed_answer() -> None:
    client, transport = _client(200, _doc("one_candidate_with_scores.json"))
    got = run(client.fetch_by_attributes(query({"party": Text("Ada")}), A))
    url, headers, sent, timeout, cap = transport.sent[0]
    assert url == "https://core.test" + client_module.PATH and headers == {"content-type": "application/json"} and (timeout, cap) == (1.5, 65536)
    assert sent == build_request_v2(query({"party": Text("Ada")}), A) and len(got) == 1


@pytest.mark.parametrize("status,error", [(403, CandidateScopeError), (400, CandidateRequestInvalid), (422, CandidateRequestInvalid), (500, CandidateSourceError), (502, CandidateSourceError)])
def test_the_statuses_map_as_for_v1(status: int, error: type[Exception]) -> None:
    client, _ = _client(status, b"{}")
    with pytest.raises(error):
        run(client.fetch_by_attributes(query({"party": Text("Ada")}), A))


def test_a_filter_the_pack_refuses_is_never_sent() -> None:
    client, transport = _client(200, _doc("empty_no_match.json"))
    with pytest.raises(CandidateRequestInvalid):
        run(client.fetch_by_attributes(query({"unknown_key": Text("x")}), A))
    assert transport.sent == []


# --- the client names nothing of an industry (INV-14, AGENT-04) ------------------------------------------------------------

BANNED = ("amount", "counterparty", "direction", "recipient", "beneficiary", "account", "last4", "currency", "naira", "NGN", "OUTGOING", "INCOMING", "fin.", "transaction", "party_match")


def test_the_pack_driven_code_holds_no_attribute_currency_or_industry_word() -> None:
    sources = {
        "attributes.py": Path(attributes_module.__file__).read_text(),
        "build_request_v2": inspect.getsource(client_module.build_request_v2),
        "parse_response_v3": inspect.getsource(client_module.parse_response_v3),
        "fetch_by_attributes": inspect.getsource(client_module.EvidenceClient.fetch_by_attributes),
    }
    for name, text in sources.items():
        code = re.sub(r'"""[\s\S]*?"""', "", text)           # a docstring may explain; code may not name
        code = re.sub(r"#.*", "", code)
        for word in BANNED:
            assert word.lower() not in code.lower(), f"{name} names {word!r}"


# --- a pattern means the whole string; the version is the contract's own (Codex P2s on noema#1215) -----------------------------------------------

def test_the_v3_version_the_client_holds_is_the_contracts_exact_version() -> None:
    assert client_module.SCHEMA_VERSION_V3 == RESP_SCHEMA["properties"]["schema_version"]["const"]


@pytest.mark.parametrize("version", ["3.1", "3.10", "3.00", "3", "3.0\n", "4.0"])
def test_a_response_at_any_version_but_the_contracts_own_is_refused(version: str) -> None:
    doc = json.loads(_doc("empty_no_match.json"))
    doc["schema_version"] = version
    with pytest.raises(CandidateResponseInvalid):
        parse_response_v3(json.dumps(doc).encode(), tenant_id=doc["tenant_id"], correlation_id=doc["correlation_id"], attributes=A)


@pytest.mark.parametrize("unit", ["NGN\n", "\nNGN", "tel.unit.data_mb\n"])
def test_a_unit_with_a_line_break_is_refused_in_a_response_and_in_a_request(unit: str) -> None:
    doc = json.loads(_doc("one_candidate_with_scores.json"))
    doc["candidates"][0]["attributes"][0]["unit"] = unit
    with pytest.raises(CandidateResponseInvalid):
        parse_response_v3(json.dumps(doc).encode(), tenant_id=T, correlation_id=C, attributes=A)
    with pytest.raises(CandidateRequestInvalid):
        build_request_v2(query({"amount": Range(1, 2, unit)}), A)

