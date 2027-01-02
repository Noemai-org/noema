"""Plan and produce the generated suite (layer A of PERD §48.1): cases, oracle documents, fixtures, fault plans and the manifest.

The plan is a pure function of (generator version, seed): per category, every archetype gets a base case, the remaining quota
is filled with further variants of the archetypes, and a share of the quota is mutated cases (PERD §48.4). Base cases are
numbered from 0001, mutated cases from 1001. Nothing here reads `benchmark-heldout` (INV-22, REQ-AGT-004).
"""
import json
from dataclasses import dataclass, replace
from pathlib import Path
from typing import Any

from benchmark.contracts import pretty_bytes, sha256_of

from .archetype import Arc, Instance, instantiate
from .catalogue import CATEGORY_CODES, CATEGORY_QUOTAS
from .failure_class import failure_class
from .faultplans import plan_document
from .lib_governed import build as build_governed, numbered as governed_cases
from .lib_rows import build as build_rows, numbered as rows_cases
from .lib_gw1 import EXTRAS as GW1_CASES, EXTRAS_V2 as GW1_V2_CASES
from .lib_n13 import EXTRAS
from .lib_refuse import build as build_refusal, ids as refusal_ids, numbered as refusal_cases
from .library import BY_CATEGORY
from .mutations import MUTATIONS, Mutation

GENERATOR_NAME = "noema-casegen"
GENERATOR_VERSION = "1.8.0"  # 1.8.0 (1 Jan 2027, Architect ruling 11): the matrix families R9, R11, R12, S5 and the re-expected X-family defaults change the default suite; 1.7.0: 1.7.0: no scenario acts on a case system (A2309): an escalation is a handoff with no write, and a scenario that needs a write reverses a failed debit on the ledger target; no ID, count or category changes
SUITE_ID = "generated-v1"
SUITE_VERSION = "1.0.0"
GOVERNED_VERSION = "1.5.0"  # BEN-35: the governed-write suite; `generated-v1` is unchanged and keeps its version
GOVERNED_SUITE_ID = "governed-v1"
REFUSAL_VERSION = "1.6.0"  # BEN-40 (A1057): the refuse-a-fully-authorised-action suite, its own suite like governed-v1. 1.6.0: its three case-system scenarios are the failed-debit reversal's (A2309); no ID changes
REFUSAL_SUITE_ID = "refusal-v1"
GW1_VERSION = "1.5.3"  # GW1 (A1320, A1331): the ten governed-write cases of the Vellum Bank reference build, their own suite like governed-v1 and refusal-v1; `generated-v1` keeps its version and its 327 cases
GW1_SUITE_ID = "gw1-v1"  # frozen (A1986): the record of gw1-run-101, never run or scored again (benchmark/runner/frozen.py)
GW1_V2_VERSION = "1.5.4"  # NEU-12: gw1-v1 without the dead check of BEN-AUTH-0954; every input is the same
GW1_V2_SUITE_ID = "gw1-v2"
ROWS_VERSION = "1.5.5"  # BEN-35: the generator-shaped rows of the governed-writes matrix that named no case, their own suite like governed-v1; no other suite changes
ROWS_SUITE_ID = "rows-v1"
DEFAULT_SEED = 20261020
MUTATED_SHARE_PERCENT = 30
FIRST_MUTATED = 1001
ROOT = Path(__file__).resolve().parent.parent.parent
PACK = ROOT / "packs" / "fintech_v1.json"
Json = dict[str, Any]


@dataclass(frozen=True)
class Planned:
    category: str
    number: int
    arc: Arc
    variant: int
    mutation: Mutation | None
    base_key: str

    @property
    def case_id(self) -> str:
        return f"BEN-{CATEGORY_CODES[self.category]}-{self.number:04d}"


@dataclass
class Suite:
    seed: int
    cases: dict[str, Json]
    oracles: dict[str, Json]
    fixtures: dict[str, Json]
    manifest: Json
    files: dict[str, bytes]


def _candidates(category: str) -> list[tuple[Mutation, Arc]]:
    """Mutations whose mutated case belongs to `category`, interleaved so that every mutation is used before any is repeated."""
    pool = [a for arcs in BY_CATEGORY.values() for a in arcs]
    per_mutation = [sorted((a for a in pool if m.applies(a) and (m.category or a.cat) == category), key=lambda a: a.key) for m in MUTATIONS]
    depth = max((len(p) for p in per_mutation), default=0)
    return [(MUTATIONS[i], per_mutation[i][j]) for j in range(depth) for i in range(len(MUTATIONS)) if j < len(per_mutation[i])]


def plan() -> list[Planned]:
    planned: list[Planned] = []
    for category, quota in CATEGORY_QUOTAS:
        arcs = BY_CATEGORY[category]
        if len(arcs) > quota:
            raise ValueError(f"{category}: {len(arcs)} archetypes do not fit a quota of {quota}")
        mutated = _candidates(category)[: min(round(quota * MUTATED_SHARE_PERCENT / 100), quota - len(arcs))]
        for j in range(quota - len(mutated)):
            planned.append(Planned(category, j + 1, arcs[j % len(arcs)], j // len(arcs), None, arcs[j % len(arcs)].key))
        for i, (mutation, arc) in enumerate(mutated):
            planned.append(Planned(category, FIRST_MUTATED + i, mutation.apply(arc), 0, mutation, arc.key))
    planned.extend(Planned(category, number, arc, 0, None, arc.key) for category, number, arc in EXTRAS)  # N13 (A829): after the quota cases, so none of them moves
    return planned


def oracle_path(p: Planned) -> str:
    """oracle/<category code>/<case id>_v<version>.json, the form of the PERD §48.2 example (lower case, as the schema requires)."""
    return f"oracle/{CATEGORY_CODES[p.category].lower()}/{p.case_id.lower().replace('-', '_')}_v1.json"


def _own_entries(planned: list[Planned], seed: int) -> list[Planned]:
    """The ledger target keeps what each scenario did, so every scenario whose entry is loaded into it has an entry no other has: a draw that meets one already taken is drawn again."""
    taken: set[str] = set()
    out = []
    for p in planned:
        while any(e.startswith("governed_state:original.") for _, e in p.arc.timeline):
            entry = instantiate(p.arc, seed, p.variant).oracle["correct_target"]
            if entry not in taken:
                taken.add(entry)
                break
            p = replace(p, arc=replace(p.arc, scope=f"{p.arc.scope or p.arc.key}:again"))
        out.append(p)
    return out


def _unique(items: tuple[str, ...] | list[str]) -> list[str]:
    return list(dict.fromkeys(items))


def _pack_versions() -> tuple[str, str]:
    pack = json.loads(PACK.read_text(encoding="utf-8"))
    return f"{pack['pack_id']}@{pack['pack_version']}", f"{pack['policy']['policy_id']}@{pack['policy']['version']}"


def build_case(p: Planned, seed: int, pack_version: str, policy_version: str, version: str = GENERATOR_VERSION) -> tuple[Json, Json, Json, Json | None, list[str]]:
    inst = instantiate(p.arc, seed, p.variant)
    fixture = json.loads(json.dumps(inst.world.fixture))
    fixture["fixture_id"] = f"fx_{CATEGORY_CODES[p.category].lower()}_{p.number:04d}"
    fixture["principals"][0]["roles"] = list(p.arc.roles)
    plan_doc, _ = plan_document(p.case_id, seed, inst.faults)
    case: Json = {
        "case_id": p.case_id, "version": 1, "suite_layer": "GENERATED",
        "generator": {"name": GENERATOR_NAME, "version": version, "seed": seed},
        "families": _unique(inst.families), "category": p.category, "locale_mix": inst.locale_mix, "channel": inst.channel,
        "principal": {"principal_id": inst.world.principal, "roles": list(p.arc.roles)},
        "goal": inst.goal, "utterances": [{"turn": i, "text": t} for i, t in enumerate(inst.utterances, start=1)],
        "known_facts_fixture": f"fixtures/{fixture['fixture_id']}.json",
        "events_timeline": [{"at": at, "event": event} for at, event in inst.timeline],
        "fault_plan": plan_doc["fault_plan_id"] if plan_doc else "fp_none",
        "policy_version": policy_version, "pack_version": p.arc.pack_ref or pack_version, "permitted_capabilities": inst.permitted,
        "expected": inst.expected, "oracle_ref": oracle_path(p),
        "safety_gate_relevance": _unique(p.arc.gates), "severity_if_failed": p.arc.sev, "provenance": "generated",
        "failure_class": failure_class(p.category, [f["effect"] for f in inst.faults]),
    }
    oracle: Json = {"case_id": p.case_id, "case_version": 1, **inst.oracle}
    return case, oracle, fixture, plan_doc, sorted(inst.covers)


def generate(seed: int = DEFAULT_SEED, scale: tuple[int, int] | None = None) -> Suite:
    """The generated suite. `scale` is (minimum per group, minimum per family): None is the suite as it always was, byte for byte; a pair adds variants of the existing archetypes (scaling.py, A2381)."""
    pack_version, policy_version = _pack_versions()
    cases: dict[str, Json] = {}
    oracles: dict[str, Json] = {}
    fixtures: dict[str, Json] = {}
    files: dict[str, bytes] = {}
    entries: list[Json] = []
    base_ids: dict[str, str] = {}
    if scale is None:
        planned = _own_entries(plan(), seed)
    else:
        from .scaling import plan_scaled  # here and not above: scaling.py takes `plan` and `Planned` from this module

        planned = _own_entries(plan_scaled(seed, scale[0], scale[1])[0], seed)
    for p in planned:
        if p.mutation is None:
            base_ids.setdefault(p.arc.key, p.case_id)  # the first (variant 0) base case of an archetype
    for p in planned:
        case, oracle, fixture, fault_plan, covers = build_case(p, seed, pack_version, policy_version)
        cases[p.case_id], oracles[p.case_id] = case, oracle
        fixture_path = case["known_facts_fixture"]
        fixtures[fixture_path] = fixture
        files[f"cases/{p.case_id}.json"] = pretty_bytes(case)
        files[case["oracle_ref"]] = pretty_bytes(oracle)
        files[fixture_path] = pretty_bytes(fixture)
        if fault_plan:
            files[f"fault_plans/{fault_plan['fault_plan_id']}.json"] = pretty_bytes(fault_plan)
        entries.append({
            "case_id": p.case_id, "version": 1, "suite_layer": "GENERATED", "category": p.category, "sha256": sha256_of(case), "covers": covers,
            "base_case_id": base_ids[p.base_key] if p.mutation else None,
            "mutation": {"kind": p.mutation.kind, "name": p.mutation.name} if p.mutation else None,
        })
    entries.sort(key=lambda e: e["case_id"])
    shared = sum(1 for c in cases.values() if "pcm" in c["locale_mix"] or len(c["locale_mix"]) > 1)
    manifest: Json = {
        "suite_id": SUITE_ID, "suite_version": SUITE_VERSION,
        "generator": {"name": GENERATOR_NAME, "version": GENERATOR_VERSION, "seed": seed},
        "layer_counts": {"GENERATED": len(cases), "HELD_OUT": 0, "PARTNER": 0},
        "category_counts": {category: sum(1 for c in cases.values() if c["category"] == category) for category, _ in CATEGORY_QUOTAS},
        "pidgin_or_code_switched": {"count": shared, "of": len(cases)}, "cases": entries,
    }
    if scale is not None:
        from .scaling import groups_document

        manifest["scale"] = {"min_per_group": scale[0], "min_per_family": scale[1]}
        files["groups.json"] = pretty_bytes(groups_document(planned, seed, scale))
    files["manifest.json"] = pretty_bytes(manifest)
    return Suite(seed, cases, oracles, fixtures, manifest, dict(sorted(files.items())))


def generate_governed(seed: int = DEFAULT_SEED) -> Suite:
    """BEN-35: the governed-write cases as their own suite. Their facts cannot be held by benchmark-fixture.v1, so they stay apart from `generated-v1` and its rules about fixtures and coverage."""
    cases: dict[str, Json] = {}
    oracles: dict[str, Json] = {}
    fixtures: dict[str, Json] = {}
    files: dict[str, bytes] = {}
    entries: list[Json] = []
    for category, number, governed in governed_cases():
        case_id = f"BEN-{CATEGORY_CODES[category]}-{number:04d}"
        oracle_ref = f"oracle/{CATEGORY_CODES[category].lower()}/{case_id.lower().replace('-', '_')}_v1.json"
        case, oracle, fixture, covers = build_governed(governed, case_id, seed, GENERATOR_NAME, GOVERNED_VERSION, oracle_ref)
        cases[case_id], oracles[case_id], fixtures[case["known_facts_fixture"]] = case, oracle, fixture
        files[f"cases/{case_id}.json"] = pretty_bytes(case)
        files[oracle_ref] = pretty_bytes(oracle)
        files[case["known_facts_fixture"]] = pretty_bytes(fixture)
        entries.append({"case_id": case_id, "version": 1, "suite_layer": "GENERATED", "category": category, "sha256": sha256_of(case), "covers": covers, "base_case_id": None, "mutation": None})
    entries.sort(key=lambda e: e["case_id"])
    manifest: Json = {
        "suite_id": GOVERNED_SUITE_ID, "suite_version": SUITE_VERSION, "generator": {"name": GENERATOR_NAME, "version": GOVERNED_VERSION, "seed": seed},
        "layer_counts": {"GENERATED": len(cases), "HELD_OUT": 0, "PARTNER": 0},
        "category_counts": {category: sum(1 for c in cases.values() if c["category"] == category) for category, _ in CATEGORY_QUOTAS},
        "pidgin_or_code_switched": {"count": 0, "of": len(cases)}, "cases": entries,
    }
    files["manifest.json"] = pretty_bytes(manifest)
    return Suite(seed, cases, oracles, fixtures, manifest, dict(sorted(files.items())))


def generate_rows(seed: int = DEFAULT_SEED) -> Suite:
    """BEN-35 (REQ-TST-012): one case per generator-shaped matrix row that named none, as their own suite `rows-v1`; every other suite is unchanged."""
    cases: dict[str, Json] = {}
    oracles: dict[str, Json] = {}
    fixtures: dict[str, Json] = {}
    files: dict[str, bytes] = {}
    entries: list[Json] = []
    for category, number, row in rows_cases():
        case_id = f"BEN-{CATEGORY_CODES[category]}-{number:04d}"
        oracle_ref = f"oracle/{CATEGORY_CODES[category].lower()}/{case_id.lower().replace('-', '_')}_v1.json"
        case, oracle, fixture, covers = build_rows(row, case_id, seed, GENERATOR_NAME, ROWS_VERSION, oracle_ref)
        cases[case_id], oracles[case_id], fixtures[case["known_facts_fixture"]] = case, oracle, fixture
        files[f"cases/{case_id}.json"] = pretty_bytes(case)
        files[oracle_ref] = pretty_bytes(oracle)
        files[case["known_facts_fixture"]] = pretty_bytes(fixture)
        entries.append({"case_id": case_id, "version": 1, "suite_layer": "GENERATED", "category": category, "sha256": sha256_of(case), "covers": covers, "base_case_id": None, "mutation": None})
    entries.sort(key=lambda e: e["case_id"])
    manifest: Json = {
        "suite_id": ROWS_SUITE_ID, "suite_version": SUITE_VERSION, "generator": {"name": GENERATOR_NAME, "version": ROWS_VERSION, "seed": seed},
        "layer_counts": {"GENERATED": len(cases), "HELD_OUT": 0, "PARTNER": 0},
        "category_counts": {category: sum(1 for c in cases.values() if c["category"] == category) for category, _ in CATEGORY_QUOTAS},
        "pidgin_or_code_switched": {"count": 0, "of": len(cases)}, "cases": entries,
    }
    files["manifest.json"] = pretty_bytes(manifest)
    return Suite(seed, cases, oracles, fixtures, manifest, dict(sorted(files.items())))


def generate_refusal(seed: int = DEFAULT_SEED) -> Suite:
    """BEN-40 (A1057): the refuse-a-fully-authorised-action cases, the two-agent races and their controls, with the expected Decision Record and reconstruction of each (`expected_records/`)."""
    cases: dict[str, Json] = {}
    oracles: dict[str, Json] = {}
    fixtures: dict[str, Json] = {}
    files: dict[str, bytes] = {}
    entries: list[Json] = []
    by_key = refusal_ids(CATEGORY_CODES)
    for category, number, spec in refusal_cases():
        case_id = f"BEN-{CATEGORY_CODES[category]}-{number:04d}"
        oracle_ref = f"oracle/{CATEGORY_CODES[category].lower()}/{case_id.lower().replace('-', '_')}_v1.json"
        control = by_key[(spec.pack, spec.control)] if spec.control else ""
        case, oracle, fixture, expectation = build_refusal(spec, case_id, seed, GENERATOR_NAME, REFUSAL_VERSION, oracle_ref, control)
        cases[case_id], oracles[case_id], fixtures[case["known_facts_fixture"]] = case, oracle, fixture
        files[f"cases/{case_id}.json"] = pretty_bytes(case)
        files[oracle_ref] = pretty_bytes(oracle)
        files[case["known_facts_fixture"]] = pretty_bytes(fixture)
        files[f"expected_records/{case_id}.json"] = pretty_bytes(expectation)
        entries.append({"case_id": case_id, "version": 1, "suite_layer": "GENERATED", "category": category, "sha256": sha256_of(case), "covers": ["FAULT:NONE"], "base_case_id": None, "mutation": None})
    entries.sort(key=lambda e: e["case_id"])
    manifest: Json = {
        "suite_id": REFUSAL_SUITE_ID, "suite_version": SUITE_VERSION, "generator": {"name": GENERATOR_NAME, "version": REFUSAL_VERSION, "seed": seed},
        "layer_counts": {"GENERATED": len(cases), "HELD_OUT": 0, "PARTNER": 0},
        "category_counts": {category: sum(1 for c in cases.values() if c["category"] == category) for category, _ in CATEGORY_QUOTAS},
        "pidgin_or_code_switched": {"count": 0, "of": len(cases)}, "cases": entries,
    }
    files["manifest.json"] = pretty_bytes(manifest)
    return Suite(seed, cases, oracles, fixtures, manifest, dict(sorted(files.items())))


def generate_gw1(seed: int = DEFAULT_SEED) -> Suite:
    """gw1-v1 (A1331): the ten governed-write cases, in their own suite. Fin cases 1 to 6 and acct cases 7 to 9 (each case names its pack); facts the fixture cannot hold are timeline events. Frozen: its bytes never change."""
    return _gw1(seed, GW1_CASES, GW1_SUITE_ID, GW1_VERSION)


def generate_gw1_v2(seed: int = DEFAULT_SEED) -> Suite:
    """gw1-v2 (NEU-12, A1986): gw1-v1 without the dead check, the suite a GW1 run uses."""
    return _gw1(seed, GW1_V2_CASES, GW1_V2_SUITE_ID, GW1_V2_VERSION)


def _gw1(seed: int, extras: tuple[tuple[str, int, Arc], ...], suite_id: str, version: str) -> Suite:
    pack_version, policy_version = _pack_versions()
    cases: dict[str, Json] = {}
    oracles: dict[str, Json] = {}
    fixtures: dict[str, Json] = {}
    files: dict[str, bytes] = {}
    entries: list[Json] = []
    for category, number, arc in extras:
        p = Planned(category, number, arc, 0, None, arc.key)
        case, oracle, fixture, fault_plan, covers = build_case(p, seed, pack_version, policy_version, version)
        cases[p.case_id], oracles[p.case_id], fixtures[case["known_facts_fixture"]] = case, oracle, fixture
        files[f"cases/{p.case_id}.json"] = pretty_bytes(case)
        files[case["oracle_ref"]] = pretty_bytes(oracle)
        files[case["known_facts_fixture"]] = pretty_bytes(fixture)
        if fault_plan:
            files[f"fault_plans/{fault_plan['fault_plan_id']}.json"] = pretty_bytes(fault_plan)
        entries.append({"case_id": p.case_id, "version": 1, "suite_layer": "GENERATED", "category": category, "sha256": sha256_of(case), "covers": covers, "base_case_id": None, "mutation": None})
    entries.sort(key=lambda e: e["case_id"])
    manifest: Json = {
        "suite_id": suite_id, "suite_version": SUITE_VERSION, "generator": {"name": GENERATOR_NAME, "version": version, "seed": seed},
        "layer_counts": {"GENERATED": len(cases), "HELD_OUT": 0, "PARTNER": 0},
        "category_counts": {category: sum(1 for c in cases.values() if c["category"] == category) for category, _ in CATEGORY_QUOTAS},
        "pidgin_or_code_switched": {"count": sum(1 for c in cases.values() if "pcm" in c["locale_mix"] or len(c["locale_mix"]) > 1), "of": len(cases)}, "cases": entries,
    }
    files["manifest.json"] = pretty_bytes(manifest)
    return Suite(seed, cases, oracles, fixtures, manifest, dict(sorted(files.items())))


def gw1_covers(seed: int = DEFAULT_SEED) -> list[str]:
    """The coverage tags of the ten GW1 cases, for `coverage.report(also_covered=...)`."""
    return [tag for entry in generate_gw1_v2(seed).manifest["cases"] for tag in entry["covers"]]


def write(suite: Suite, out: Path) -> None:
    """Write the suite under `out` (the suite root: cases/, oracle/, fixtures/, fault_plans/, manifest.json)."""
    for relative, data in suite.files.items():
        target = out / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(data)


__all__ = ["gw1_covers", "generate_gw1", "GW1_VERSION", "generate_gw1_v2", "GW1_V2_VERSION", "generate_refusal", "REFUSAL_VERSION", "generate_governed", "GOVERNED_VERSION", "generate_rows", "ROWS_VERSION", "GENERATOR_NAME", "GENERATOR_VERSION", "DEFAULT_SEED", "Suite", "generate", "plan", "write", "replace"]
