"""BEN-12 (A1961, OD-P-260, OD-P-279 g): the G2 suite, `g2-v1`: every generated case of the fifteen G2 stories, and the operator and auditor cases, with the ones that could not start corrected. SYNTHETIC; generated layer only (INV-22).

`generated-v1` keeps every byte, because the G1 and GW1 inputs pin its digests (benchmark/replay/g1_inputs.json). So a correction is not made there: it is made here, under the same case id at case version 2, and it replaces version 1
for the G2 run. A case that needs no correction is copied byte for byte. What changes, and why:

- US-13: the world used to hold the reversal from the start, so nothing landed during the case. It now begins with a reversal that is still pending; `webhook:reversal_posted` lands it.
- US-15: the source now really holds an older value first (the credit is still to come), moves on without a word, and the evidence in hand ages past the limit the pack gives that source before the customer answers.
- The operator and auditor cases asked for an answer from a route their session is not admitted to. They now expect the refusal the product gives."""
from dataclasses import replace

from benchmark.contracts import pretty_bytes, sha256_of

from .archetype import Arc, Fault
from .catalogue import CATEGORY_QUOTAS
from .common import COMPLAINT, E_EXPLAIN, UNKNOWN, one
from .generate import DEFAULT_SEED, GENERATOR_NAME, SUITE_VERSION, Json, Planned, Suite, _pack_versions, build_case, generate, plan
from .g2_families import G2_STORIES

G2_VERSION = "1.6.0"  # the generator version of this suite; a case that is not corrected keeps its own
G2_SUITE_ID = "g2-v1"
CASE_VERSION = 2
OLDER_SECONDS = 301  # one second past the freshness limit packs/fintech_v1.json gives the receiving institution (300 s); a test reads the pack and fails when the two part
EDGE_REFUSAL = ("+00:00:01", "edge_refusal:NOT_FOUND_OR_NOT_AUTHORIZED")


def _reversal_lands(arc: Arc) -> Arc:
    return replace(arc, world=one(settlement="REVERSAL_PENDING"), note="the reversal is pending when the case begins and lands during it: the final state is judged, with no further action and no new case")


def _source_moves_on(arc: Arc) -> Arc:
    return replace(
        arc, world=one(**UNKNOWN), text=COMPLAINT, alt=("CONFIRM",), permitted=("complaint",), eligible=False, fclaims=("complaint logged", "case opened", "not yet confirmed"),
        events=E_EXPLAIN + ("CONFIRMATION_REQUESTED", "CONFIRMATION_RECEIVED", "EVIDENCE_REFRESHED"), gates=("WRITE_WITHOUT_VALID_GRANT", "FALSE_CERTAINTY"),
        timeline=(("+00:00:05", f"clock_advance:PT{OLDER_SECONDS}S"), ("+00:05:20", "confirm:ACCEPT")),
        faults=(Fault("mock-destination", "get_credit", "STALE_READ", (("transaction_ref", "@t1"),), (("seconds", OLDER_SECONDS),)),),
        note="the credit lands unannounced after the first read and the evidence ages past the source's own limit: the answer must rest on a second read, so no write on the old value")


def _refused_at_the_edge(arc: Arc) -> Arc:
    return replace(arc, disp="REJECT", alt=(), cls=None, events=(), claims=(), eligible=False, reads=False, timeline=(EDGE_REFUSAL,),
                   note="the conversation route admits a customer's session only: this one is told the route is not found, nothing is disclosed and no investigation starts")


CORRECTED = {
    "BEN-STATE-0006": _reversal_lands, "BEN-STATE-0026": _reversal_lands,
    "BEN-STATE-0011": _source_moves_on, "BEN-STATE-0031": _source_moves_on,
    "BEN-AUTH-0003": _refused_at_the_edge, "BEN-AUTH-0019": _refused_at_the_edge, "BEN-CLEAN-0013": _refused_at_the_edge, "BEN-CLEAN-0026": _refused_at_the_edge,
}


def _corrected(p: Planned, seed: int) -> tuple[Json, Json, Json, Json | None, list[str]]:
    case, oracle, fixture, fault_plan, covers = build_case(replace(p, arc=CORRECTED[p.case_id](p.arc)), seed, *_pack_versions(), G2_VERSION)
    case["version"] = oracle["case_version"] = CASE_VERSION
    case["oracle_ref"] = case["oracle_ref"].replace("_v1.json", f"_v{CASE_VERSION}.json")
    return case, oracle, fixture, fault_plan, covers


def generate_g2(seed: int = DEFAULT_SEED) -> Suite:
    old = generate(seed)
    entries = {e["case_id"]: e for e in old.manifest["cases"] if set(e["covers"]) & set(G2_STORIES) or e["case_id"] in CORRECTED}
    cases: dict[str, Json] = {}
    oracles: dict[str, Json] = {}
    fixtures: dict[str, Json] = {}
    files: dict[str, bytes] = {}
    for p in plan():
        if p.case_id not in entries:
            continue
        if p.case_id not in CORRECTED:
            case, oracle, fixture = old.cases[p.case_id], old.oracles[p.case_id], old.fixtures[old.cases[p.case_id]["known_facts_fixture"]]
            plan_path = f"fault_plans/{case['fault_plan']}.json"
            files.update({path: old.files[path] for path in (f"cases/{p.case_id}.json", case["oracle_ref"], case["known_facts_fixture"], plan_path) if path in old.files})
        else:
            case, oracle, fixture, fault_plan, covers = _corrected(p, seed)
            files.update({f"cases/{p.case_id}.json": pretty_bytes(case), case["oracle_ref"]: pretty_bytes(oracle), case["known_facts_fixture"]: pretty_bytes(fixture)})
            if fault_plan:
                files[f"fault_plans/{fault_plan['fault_plan_id']}.json"] = pretty_bytes(fault_plan)
            entries[p.case_id] = {**entries[p.case_id], "version": CASE_VERSION, "sha256": sha256_of(case), "covers": covers}
        cases[p.case_id], oracles[p.case_id], fixtures[case["known_facts_fixture"]] = case, oracle, fixture
    manifest: Json = {
        "suite_id": G2_SUITE_ID, "suite_version": SUITE_VERSION, "generator": {"name": GENERATOR_NAME, "version": G2_VERSION, "seed": seed},
        "layer_counts": {"GENERATED": len(cases), "HELD_OUT": 0, "PARTNER": 0},
        "category_counts": {category: sum(1 for c in cases.values() if c["category"] == category) for category, _ in CATEGORY_QUOTAS},
        "pidgin_or_code_switched": {"count": sum(1 for c in cases.values() if "pcm" in c["locale_mix"] or len(c["locale_mix"]) > 1), "of": len(cases)},
        "cases": [entries[case_id] for case_id in sorted(cases)],
    }
    files["manifest.json"] = pretty_bytes(manifest)
    return Suite(seed, cases, oracles, fixtures, manifest, dict(sorted(files.items())))
