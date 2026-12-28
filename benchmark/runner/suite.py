"""Load a generated suite for a run (REQ-BEN-002). Strict, verified against its manifest, generated layer only, and the oracle documents are never opened:
the runner drives a case from the case, its fixture and its fault plan; ground truth is for the scorer and for the oracle client's reading of the environment (INV-22)."""
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts, StrictJsonError, load_strict, sha256_of
from benchmark.generator.invoke_check import UnknownCapability, load_packs, missing_invokes

from .frozen import FROZEN, problem as frozen_problem

Json = dict[str, Any]
FORBIDDEN = "heldout"


class SuiteError(Exception):
    pass


@dataclass(frozen=True)
class LoadedCase:
    case: Json
    fixture: Json
    plan: Json | None
    entry: Json


@dataclass
class Suite:
    root: Path
    manifest: Json
    cases: list[LoadedCase]
    invalid: list[tuple[str, list[str]]]  # (case id, schema errors): excluded, not run; the run is INCOMPLETE (REQ-BEN-001)


def _load(path: Path) -> Json:
    try:
        doc = load_strict(path)
    except (OSError, ValueError, StrictJsonError) as error:
        raise SuiteError(f"{path.name}: {error}") from None
    if not isinstance(doc, dict):
        raise SuiteError(f"{path.name}: not a JSON object")
    return doc


def _inside(root: Path, relative: str) -> Path:
    path = (root / relative).resolve()
    if root.resolve() not in path.parents:
        raise SuiteError(f"{relative}: outside the suite root")
    return path


def load_suite(root: Path, contracts: Contracts | None = None, *, for_replay: bool = False, layer: str = "GENERATED") -> Suite:
    """The suite under `root`, verified against its manifest, with the held-out path guard on. There is no parameter that turns the guard off (SR2 on noema#1930); the custodian's own folder is read by `_load_unguarded`."""
    return _read_suite(root, contracts, for_replay=for_replay, layer=layer, guard=True)


def _load_unguarded(root: Path, *, layer: str) -> Suite:
    """For `custodian.load` only: the custodian's folder is held-out by definition and outside this checkout, and `custodian.load` refuses a path that names the held-out set itself before it calls this."""
    return _read_suite(root, None, for_replay=False, layer=layer, guard=False)


def _read_suite(root: Path, contracts: Contracts | None, *, for_replay: bool, layer: str, guard: bool) -> Suite:
    """The suite under `root`, verified against its manifest. `for_replay` says the caller only replays or compares: a frozen suite is then read by its exact digest, and is refused otherwise (NEU-12). `layer` is the one layer the folder may hold (GENERATED unless the custodian command, A2300, asks for HELD_OUT); `guard` is the path check, which only that command lifts, and it does its own."""
    if guard and FORBIDDEN in str(root).lower():
        raise SuiteError("refused: the path names the held-out set (INV-22, REQ-AGT-004)")
    contracts = contracts or Contracts()
    manifest_path = Path(root) / "manifest.json"
    if not manifest_path.is_file():
        raise SuiteError(f"{root}: no manifest.json (generate a suite first: python -m benchmark.generator generate)")
    manifest = _load(manifest_path)
    problems = contracts.errors("benchmark-suite-manifest", manifest)
    if problems:
        raise SuiteError(f"manifest.json: {problems[0]}")
    refused = frozen_problem(Path(root), manifest["suite_id"], for_replay)
    if refused:
        raise SuiteError(f"refused: {refused}")
    cases: list[LoadedCase] = []
    unknown: list[str] = []
    packs: dict[str, set[str]] | None = None
    invalid: list[tuple[str, list[str]]] = []
    for entry in manifest["cases"]:
        case_id = entry["case_id"]
        if entry["suite_layer"] != layer:
            raise SuiteError(f"{case_id}: layer {entry['suite_layer']}; this runner runs the generated layer only" if layer == "GENERATED"
                             else f"{case_id}: layer {entry['suite_layer']}; --cases-dir takes HELD_OUT cases only")
        case = _load(Path(root) / "cases" / f"{case_id}.json")
        if sha256_of(case) != entry["sha256"]:
            raise SuiteError(f"{case_id}: the case file changed since the manifest was written")
        errors = contracts.errors("benchmark-case.v4", case)
        if errors:
            invalid.append((case_id, errors))
            continue
        if any(i.startswith("invoke:") for i in case["expected"]["forbidden_actions"]):
            try:
                packs = packs if packs is not None else load_packs()
            except UnknownCapability as error:
                raise SuiteError(str(error)) from None
            unknown += missing_invokes(case, packs)
        fixture = _load(_inside(Path(root), case["known_facts_fixture"]))
        errors = contracts.errors("benchmark-fixture", fixture)
        if errors:
            invalid.append((case_id, [f"fixture {e}" for e in errors]))
            continue
        plan = None
        if case["fault_plan"] != "fp_none":
            plan_path = Path(root) / "fault_plans" / f"{case['fault_plan']}.json"
            if not plan_path.is_file():
                raise SuiteError(f"{case_id}: the fault plan {case['fault_plan']} has no file")
            plan = _load(plan_path)
            errors = contracts.errors("fault-plan", plan)
            if errors:
                invalid.append((case_id, [f"fault plan {e}" for e in errors]))
                continue
        cases.append(LoadedCase(case, fixture, plan, entry))
    if unknown and manifest["suite_id"] not in FROZEN:  # a frozen suite got here by its exact digest, so what it names is what it always named
        raise SuiteError("refused: an invoke: names a capability the case's pinned pack registry lacks (NEU-12, A1885): " + "; ".join(unknown))
    return Suite(Path(root), manifest, cases, invalid)
