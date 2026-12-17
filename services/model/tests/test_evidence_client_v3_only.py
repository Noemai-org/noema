"""NEU-03 (ruling A1398; A1385, INV-14, AGENT-04, AGENT-15, TST-08): the model's candidate client has one path, the pack-driven one (candidates-request.v2 and
candidates-response.v3). The v1 path (the contract's own words for amount, currency, direction and last digits, in code) is gone, so a client built without the
pack's ranking and attribute table refuses to read, and the whole module, bar one adapter of the pipeline's own query type, names no attribute of an industry."""

import ast
import inspect
import json
import re
from pathlib import Path

import pytest

from noema_model import evidence
from noema_model.evidence import client as client_module
from noema_model.evidence import EvidenceClient, EvidenceClientConfig
from noema_model.evidence.transport import HttpResponse
from noema_model.understanding.pipeline import CandidateSourceError
from tests.support import run
from tests.support_pipeline import fin_query

CONTRACTS = Path(__file__).resolve().parents[3] / "contracts"
MONEY = json.loads((CONTRACTS / "schemas" / "money.v2.json").read_text())["$defs"]

GONE_FROM_THE_CLIENT = (
    "build_request", "parse_response", "_candidate", "_surface", "_CURRENCY", "_LAST4", "_CANDIDATE_KEYS", "_REQUIRED_CANDIDATE_KEYS",
    "SCHEMA_VERSION", "SURFACE_MAX", "DIRECTIONS", "MAX_MINOR",
)


@pytest.mark.parametrize("name", GONE_FROM_THE_CLIENT)
def test_the_v1_path_is_gone_from_the_client(name: str) -> None:
    """A1398 NEU-03: client.py drops the v1 path; the only request is v2 and the only answer is v3."""
    assert not hasattr(client_module, name)


@pytest.mark.parametrize("name", ["build_request", "parse_response"])
def test_the_v1_calls_are_not_exported(name: str) -> None:
    assert not hasattr(evidence, name) and name not in evidence.__all__


def test_the_integer_bound_is_the_one_money_v2_and_the_v3_answer_hold() -> None:
    assert client_module.MAX_INTEGER == MONEY["MinorAmount"]["maximum"]


class Silent:
    def __init__(self) -> None:
        self.sent: list[bytes] = []

    async def post(self, url: str, headers: object, body: bytes, timeout_s: float, max_bytes: int) -> HttpResponse:
        self.sent.append(body)
        return HttpResponse(200, b"{}")


def test_a_client_without_the_packs_table_reads_nothing() -> None:
    """With no ranking and no attribute table there is nothing to say what a candidate is, so nothing is sent (it was the v1 call, which named the industry in code)."""
    transport = Silent()
    client = EvidenceClient(EvidenceClientConfig("https://core.test", 500, 65536), transport)
    with pytest.raises(CandidateSourceError):
        run(client.fetch(fin_query(resource_kind="x.y")))
    assert transport.sent == []


# The words an industry's candidate is made of. attribute_query adapts the pipeline's own query type (its members are named there), so it is left out of the scan.
BANNED = ("amount", "counterparty", "direction", "recipient", "beneficiary", "account", "last4", "currency", "naira", "NGN", "OUTGOING", "INCOMING", "fin.", "transaction", "party_match")


def _code(node_source: str) -> str:
    stripped = re.sub(r'"""[\s\S]*?"""', "", node_source)
    return re.sub(r"#.*", "", stripped)


def test_the_whole_client_names_no_attribute_currency_or_industry_word() -> None:
    tree = ast.parse(Path(client_module.__file__).read_text())
    lines = Path(client_module.__file__).read_text().splitlines()
    skip = {n.name for n in tree.body if isinstance(n, ast.FunctionDef) and n.name == "attribute_query"}
    kept = []
    for node in tree.body:
        if isinstance(node, ast.FunctionDef) and node.name in skip:
            continue
        kept.append("\n".join(lines[node.lineno - 1:node.end_lineno]))
    text = _code("\n".join(kept))
    for word in BANNED:
        assert word.lower() not in text.lower(), f"client.py names {word!r}"
    assert "attribute_query" in inspect.getsource(client_module)
