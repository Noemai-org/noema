"""A suite made of `generated-v1` cases with some corrected (BEN-12, BEN-33; A844, A1961, A1976). SYNTHETIC; generated layer only (INV-22).

`generated-v1` keeps every byte, because the G1 and GW1 inputs pin its digests (benchmark/replay/g1_inputs.json). A correction keeps the case id, carries case version 2 and replaces version 1 in the suite that is made here; a case that
needs none is copied byte for byte.

Language, locale and voice are out of the G2 evidence (A2262): every case of such a suite is written in English text. A case that `generated-v1` holds in another language, or as voice, is rebuilt here with the same expectations, and a case
about language alone is left out."""
import json
from collections.abc import Callable, Collection, Mapping
from dataclasses import replace
from typing import Any

from benchmark.contracts import pretty_bytes, sha256_of

from .archetype import Arc
from .catalogue import CATEGORY_QUOTAS
from .generate import GENERATOR_NAME, SUITE_VERSION, Json, Planned, Suite, _pack_versions, build_case, generate, plan

CASE_VERSION = 2
Correction = Callable[[Arc], Arc]


def _of_principal(document: Any, old: str, new: str) -> Any:
    """The same document with one person's id replaced wherever it stands."""
    return json.loads(json.dumps(document, ensure_ascii=False).replace(f'"{old}"', f'"{new}"'))


def in_english(arc: Arc) -> Arc:
    """The same case, asked in English text. What it proves, its world and its expectations do not change."""
    return replace(arc, text={"en": arc.text["en"]}, channel="text", voice_ok=False)


def _is_english(case: Json) -> bool:
    return bool(case["locale_mix"] == ["en-NG"] and case["channel"] == "text")


def _corrected(p: Planned, correct: Correction, seed: int, version: str, principal: str | None) -> tuple[Json, Json, Json, Json | None, list[str]]:
    case, oracle, fixture, fault_plan, covers = build_case(replace(p, arc=in_english(correct(p.arc))), seed, *_pack_versions(), version)
    case["version"] = oracle["case_version"] = CASE_VERSION
    case["oracle_ref"] = case["oracle_ref"].replace("_v1.json", f"_v{CASE_VERSION}.json")
    if principal is not None:
        old = case["principal"]["principal_id"]
        case, oracle, fixture = (_of_principal(d, old, principal) for d in (case, oracle, fixture))
    return case, oracle, fixture, fault_plan, covers


def corrected_suite(suite_id: str, version: str, seed: int, select: Callable[[Json], bool], corrections: Mapping[str, Correction], principals: Mapping[str, str] | None = None) -> Suite:
    """The selected cases of `generated-v1`, the ones named in `corrections` rebuilt from their corrected archetype, and all of them in English text. `principals` gives a corrected case a person of its own."""
    old = generate(seed)
    entries = {e["case_id"]: e for e in old.manifest["cases"] if select(e)}
    cases: dict[str, Json] = {}
    oracles: dict[str, Json] = {}
    fixtures: dict[str, Json] = {}
    files: dict[str, bytes] = {}
    for p in plan():
        if p.case_id not in entries:
            continue
        if p.case_id not in corrections and _is_english(old.cases[p.case_id]):
            case, oracle, fixture = old.cases[p.case_id], old.oracles[p.case_id], old.fixtures[old.cases[p.case_id]["known_facts_fixture"]]
            files.update(_copied(old, p.case_id, case))
        else:
            case, oracle, fixture, fault_plan, covers = _corrected(p, corrections.get(p.case_id, in_english), seed, version, (principals or {}).get(p.case_id))
            files.update({f"cases/{p.case_id}.json": pretty_bytes(case), case["oracle_ref"]: pretty_bytes(oracle), case["known_facts_fixture"]: pretty_bytes(fixture)})
            if fault_plan:
                files[f"fault_plans/{fault_plan['fault_plan_id']}.json"] = pretty_bytes(fault_plan)
            entries[p.case_id] = {**entries[p.case_id], "version": CASE_VERSION, "sha256": sha256_of(case), "covers": covers}
        cases[p.case_id], oracles[p.case_id], fixtures[case["known_facts_fixture"]] = case, oracle, fixture
    manifest = _manifest(suite_id, version, seed, cases, entries)
    files["manifest.json"] = pretty_bytes(manifest)
    return Suite(seed, cases, oracles, fixtures, manifest, dict(sorted(files.items())))


def _copied(old: Suite, case_id: str, case: Json) -> dict[str, bytes]:
    paths: Collection[str] = (f"cases/{case_id}.json", case["oracle_ref"], case["known_facts_fixture"], f"fault_plans/{case['fault_plan']}.json")
    return {path: old.files[path] for path in paths if path in old.files}


def _manifest(suite_id: str, version: str, seed: int, cases: Mapping[str, Json], entries: Mapping[str, Json]) -> Json:
    return {
        "suite_id": suite_id, "suite_version": SUITE_VERSION, "generator": {"name": GENERATOR_NAME, "version": version, "seed": seed},
        "layer_counts": {"GENERATED": len(cases), "HELD_OUT": 0, "PARTNER": 0},
        "category_counts": {category: sum(1 for c in cases.values() if c["category"] == category) for category, _ in CATEGORY_QUOTAS},
        "pidgin_or_code_switched": {"count": sum(1 for c in cases.values() if "pcm" in c["locale_mix"] or len(c["locale_mix"]) > 1), "of": len(cases)},
        "cases": [entries[case_id] for case_id in sorted(cases)],
    }
