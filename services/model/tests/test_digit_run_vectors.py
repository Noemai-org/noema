"""A259, A279/A270, A308 (REQ-SEC-003, AGENT-13): the redactor and the assembler give the verdict of the one shared vector file, `contracts/fixtures/digit_run_vectors.json`, which the Record guard (the source of
truth for the digit run) and the UI scan read as well. A string is refused when the redactor changes it (a run of more than four digits is masked). All data is SYNTHETIC."""

import json
from pathlib import Path
from typing import Any

import pytest

from noema_model.platform.masking import MaskingLimits
from noema_model.platform.redaction import Redactor
from noema_model.understanding.compiler.assemble import _surface

FILE = Path(__file__).resolve().parents[3] / "contracts" / "fixtures" / "digit_run_vectors.json"
R = Redactor.from_limits(MaskingLimits(4))


def _vectors() -> list[dict[str, Any]]:
    document = json.loads(FILE.read_text(encoding="utf-8"))
    vectors: list[dict[str, Any]] = document["vectors"]
    return vectors


VECTORS = _vectors()


def _redactor_verdict(vector: dict[str, Any]) -> bool:
    """A1564: a vector whose amount is a token of the carve-out says, under `after_a1564`, what the redactors give; every other vector keeps `refused`."""
    after: dict[str, Any] = vector.get("after_a1564", {})
    return bool(after.get("redactor", vector["refused"]))


def test_the_shared_vectors_are_named_once_and_say_something() -> None:
    assert len(VECTORS) >= 100
    names = [v["name"] for v in VECTORS]
    assert len(names) == len(set(names))
    assert all(v["name"] and v["proves"] and v["group"] for v in VECTORS)
    groups = {v["group"] for v in VECTORS}
    assert {"length", "separator_joins", "ends_a_run", "separators_in_a_row", "scripts", "comma", "money_accepted", "money_plain", "money_refused"} <= groups


@pytest.mark.parametrize("vector", VECTORS, ids=[v["name"] for v in VECTORS])
def test_the_redactor_gives_the_verdict_of_every_shared_vector(vector: dict[str, Any]) -> None:
    text: str = vector["input"]
    assert (R.mask_account_numbers(text) != text) is _redactor_verdict(vector), vector["proves"]


@pytest.mark.parametrize("vector", VECTORS, ids=[v["name"] for v in VECTORS])
def test_redact_of_a_string_value_gives_the_same_verdict(vector: dict[str, Any]) -> None:
    text: str = vector["input"]
    assert (R.redact(text) != text) is _redactor_verdict(vector), vector["proves"]


@pytest.mark.parametrize("vector", [v for v in VECTORS if v["input"]], ids=[v["name"] for v in VECTORS if v["input"]])
def test_assemble_keeps_a_surface_form_by_the_verdict_of_every_shared_vector(vector: dict[str, Any]) -> None:
    """A308: the assembler withholds a model's surface form that holds a run of more than four digits, and a whole money string is not one. The empty string is no surface form at all and is
    skipped; every vector is shorter than the lexicon's bound."""
    text: str = vector["input"]
    assert (_surface(text, text) is None) is _redactor_verdict(vector), vector["proves"]


def _carve_out() -> list[dict[str, Any]]:
    block: dict[str, Any] = json.loads(FILE.read_text(encoding="utf-8"))["carve_out"]
    vectors: list[dict[str, Any]] = block["vectors"]
    return vectors


CARVE_OUT = _carve_out()


def test_the_carve_out_vectors_are_named_once_and_name_both_sides() -> None:  # A1564
    names = [v["name"] for v in CARVE_OUT]
    assert len(names) == len(set(names)) and all(v["proves"] and v["group"] for v in CARVE_OUT)
    assert {v["group"] for v in CARVE_OUT} == {"carve_out_accepted", "carve_out_refused"}
    assert any(v["input"].startswith("1234567890") for v in CARVE_OUT) and any("1 000 000.01" in v["input"] for v in CARVE_OUT)


@pytest.mark.parametrize("vector", CARVE_OUT, ids=[v["name"] for v in CARVE_OUT])
def test_the_redactor_gives_the_verdict_of_every_carve_out_vector(vector: dict[str, Any]) -> None:  # A1564 (BEN-AUTH-0951)
    text: str = vector["input"]
    assert (R.mask_account_numbers(text) != text) is vector["refused"], vector["proves"]
    assert (R.redact(text) != text) is vector["refused"], vector["proves"]


@pytest.mark.parametrize("vector", CARVE_OUT, ids=[v["name"] for v in CARVE_OUT])
def test_the_assembler_keeps_a_surface_form_by_the_verdict_of_every_carve_out_vector(vector: dict[str, Any]) -> None:  # A1564: a model's quote of the amount is a surface form the text holds
    text: str = vector["input"]
    assert (_surface(text, text) is None) is vector["refused"], vector["proves"]


def test_the_rule_names_no_currency_and_the_shared_vectors_keep_their_count() -> None:  # A1564, INV-14: the exemption is by shape, so its patterns hold no letter
    import re

    import importlib

    digit_runs: Any = importlib.import_module("noema_model.platform.redaction.digit_runs")

    assert re.search("[A-Za-z]", digit_runs._GROUPED_AMOUNT.pattern) is None and re.search("[A-Za-z]", digit_runs._BLOCK.pattern) is None
    assert len(VECTORS) == 188
