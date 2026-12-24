"""A1184 (A1171; PCK-07): a pack may match a party by the exact value only, and may carry no lexicon when it has nothing a lexicon reads. SYNTHETIC. REQ-INT-002; INV-14, AGENT-04, AGENT-16."""

from pathlib import Path
from typing import Any

import pytest

from noema_model.platform.config import ConfigError
from noema_model.understanding.compiler.lexicon import load_pack_lexicons
from noema_model.understanding.resolution.matcher import PartyMatcher

MARK = "[synthetic seed]"


def exact_only(**extra: Any) -> dict[str, Any]:
    return {"matcher_id": "zz.matcher", "version": "1.0.0", "mark": MARK, "tiers": {"mark": MARK, "exact": "1"}, **extra}


def pack(*slot_types: str, refs: tuple[str, ...] = ()) -> dict[str, Any]:
    slots = [{"name": f"s{i}", "type": t} for i, t in enumerate(slot_types)]
    return {"pack_id": "zz", "intent_nodes": [{"node_id": "zz.thing.change", "slots": slots, "lexicon_refs": list(refs)}]}


def test_an_exact_only_matcher_matches_the_same_value_and_nothing_near_it() -> None:
    matcher = PartyMatcher(exact_only())
    assert matcher.score("ada1@example.invalid", "Ada1@Example.invalid", phonetic=True) == 1
    for near in ("ada2@example.invalid", "ada@example.invalid", "ada1@example.invalid.x", "a"):
        assert matcher.score("ada1@example.invalid", near, phonetic=True) == 0, near
    assert matcher.score("0801 000 0001", "0801 000 0002", phonetic=False) == 0
    assert matcher.score(None, "x", phonetic=False) == 0


@pytest.mark.parametrize("extra", [{"nicknames": []}, {"variants": []}, {"fold": {"mark": MARK, "map": {}}}, {"phonetic": {}}])
def test_a_matcher_with_part_of_the_other_tiers_data_is_still_refused(extra: dict[str, Any]) -> None:
    with pytest.raises(ConfigError):
        PartyMatcher(exact_only(**extra))


def test_a_pack_with_no_lexicon_ref_and_nothing_to_read_loads_a_lexicon_that_reads_nothing(tmp_path: Path) -> None:
    lexicon = load_pack_lexicons(pack("Resource", "Reference"), tmp_path)
    assert not lexicon.currency_words and not lexicon.times and not lexicon.multipliers
    assert lexicon.amount_pattern.fullmatch("20000") is None


@pytest.mark.parametrize("slot_type", ["Quantity", "TimeRef"])
def test_a_pack_whose_slots_need_a_lexicon_is_refused_without_one(tmp_path: Path, slot_type: str) -> None:
    with pytest.raises(ConfigError):
        load_pack_lexicons(pack(slot_type), tmp_path)


def test_a_ref_with_no_file_is_still_refused(tmp_path: Path) -> None:
    with pytest.raises(ConfigError):
        load_pack_lexicons(pack("Reference", refs=("zz.lex.en",)), tmp_path)
