"""One G2 run in passes (BEN-12; US-08, US-10, US-20; REQ-BEN-002, REQ-SEC-007). SYNTHETIC; generated layer only (INV-22).

    python -m benchmark.suites.passes split --suite DIR --cases FILE --passes DIR
    python -m benchmark.suites.passes join  --suite DIR --cases FILE --passes DIR --run-id ID --commit-sha SHA --out DIR

Some cases cannot share a stack: a policy publication is for good, so a stack can show it once, and a stack has one model provider, so each hostile mode needs a stack started in that mode. `split` reads that from the events of
each case, never from its ID, and writes `<n>/cases.txt` for each pass and `passes.txt`, one line per pass: its number, its provider mode or `-`, and `governed` or `-`. The runner writes pass n into `<n>`, under the one run ID.
A case that sets a fact of a governed write (`governed_state:`) needs the stack that has the write's target, its mode and its measured qualification (A2253), so those cases are one pass, the last.

`join` puts the finished passes together for one score. It works out the split again and refuses (exit 2, nothing written) unless each chosen case ran in exactly its own pass, and each pass finished with this run ID, this commit and
this suite manifest. A case that is an error stays one: nothing is retried or dropped. What is not kept by case (requests.jsonl, refused-calls.jsonl, oracle-access.prom) stays in the folder of its pass."""
import argparse
import hashlib
import json
import sys
from collections import defaultdict
from collections.abc import Collection
from pathlib import Path
from typing import Any, NamedTuple

from benchmark.contracts import Contracts, load_strict, pretty_bytes
from benchmark.runner.drivers import PROVIDER_MODES
from benchmark.runner.faultplan import TRIGGER_EVENT
from benchmark.runner.governed_world import KIND as GOVERNED

Json = dict[str, Any]
UNLOADED = "unloaded-worlds"  # BEN-12 (A2387): optional, so a pass of an older runner still joins; never part of BY_CASE
LIST, CASES = "passes.txt", "cases.txt"
MANIFEST = "run-manifest.json"
BY_CASE = ("reconstructions", "correlations", "opened-handoffs", "held-states", "publications")  # the runner always writes each one (run.py), keyed by the case ID, or by `<case ID>.<conversation>`


class PassError(ValueError):
    """The cases cannot be split, or the passes are not one run."""


class Pass(NamedTuple):
    cases: list[str]
    provider_mode: str | None
    governed: bool = False


def _events(suite: Path, case_id: str) -> list[str]:
    path = suite / "cases" / f"{case_id}.json"
    if not path.is_file():
        raise PassError(f"the suite has no case {case_id}")
    return [str(e["event"]) for e in load_strict(path)["events_timeline"]]


def split(suite: Path, chosen: list[str]) -> list[Pass]:
    """The ordinary pass first, then one for each further publication, then the hostile modes by name, then the governed writes. Each case is in exactly one."""
    if not chosen or len(set(chosen)) != len(chosen):
        raise PassError("the selection is empty or names a case twice")
    groups: defaultdict[tuple[bool, str, int], list[str]] = defaultdict(list)
    published: defaultdict[str, int] = defaultdict(int)
    for case_id in sorted(chosen):
        events = _events(suite, case_id)
        modes = [e.partition(":")[2] for e in events if e.partition(":")[0] == "provider_mode"]
        if len(modes) > 1 or not set(modes) <= set(PROVIDER_MODES):
            raise PassError(f"{case_id} needs more than one provider mode, or one the hostile provider does not have")
        mode = modes[0] if modes else ""
        publishes = any(e.startswith(f"{TRIGGER_EVENT}:") for e in events)
        governed = any(e.partition(":")[0] == GOVERNED for e in events)
        publishes = publishes and not governed  # the one that publishes after a governed write's grant has no producer to place it (faultplan.REVALIDATION_READ): the runner names it an ERROR in the governed pass, and nothing is published
        groups[governed, mode, published[mode] if publishes else 0].append(case_id)
        published[mode] += publishes
    return [Pass(groups[key], key[1] or None, key[0]) for key in sorted(groups)]


def _finished(root: Path, n: int, run_id: str, commit_sha: str, suite_sha: str, contracts: Contracts) -> Json:
    """The manifest of a pass that ran to its end, for this run."""
    needed = [root / MANIFEST, *(root / f"{name}.json" for name in BY_CASE)]
    if not all(p.is_file() for p in needed):
        raise PassError(f"pass {n} did not finish: {', '.join(p.name for p in needed if not p.is_file())} is missing")
    manifest: Json = load_strict(root / MANIFEST)
    if problems := contracts.errors("benchmark-run-manifest", manifest):
        raise PassError(f"pass {n} did not finish: its run manifest is invalid: {problems[0]}")
    if manifest["status"] == "NOT_RUN":
        raise PassError(f"pass {n} did not finish: it was not run")
    for what, found, wanted in (("run ID", manifest["run_id"], run_id), ("commit", manifest["commit_sha"], commit_sha), ("suite manifest", manifest["suite"]["manifest_sha256"], suite_sha)):
        if found != wanted:
            raise PassError(f"pass {n} has another {what} than this run")
    return manifest


def _placed(passes: list[Pass], ran: list[list[str]]) -> None:
    """Each chosen case ran once, in the pass the split gives it."""
    belongs = {case_id: n for n, p in enumerate(passes, start=1) for case_id in p.cases}
    where: dict[str, int] = {}
    for n, cases in enumerate(ran, start=1):
        for case_id in cases:
            if case_id in where:
                raise PassError(f"{case_id} is in two passes, {where[case_id]} and {n}")
            where[case_id] = n
    for case_id, n in where.items():
        if case_id not in belongs:
            raise PassError(f"{case_id} was not chosen and has a result in pass {n}")
        if belongs[case_id] != n:
            raise PassError(f"{case_id} ran in pass {n} and belongs to pass {belongs[case_id]}")
    if missing := sorted(set(belongs) - set(where)):
        raise PassError(f"{missing[0]} is in no pass" + (f", nor are {len(missing) - 1} more" if len(missing) > 1 else ""))


def _joined_manifest(manifests: list[Json]) -> Json:
    # clock_start is the one field that differs from pass to pass; the joined run started when its first pass did. Every other field is compared, checked by _finished or added up.
    first = manifests[0]
    for n, other in enumerate(manifests, start=1):
        if differs := [k for k in ("suite", "pack_version", "policy_version", "providers", "counter_sources", "invalid_case_ids") if other[k] != first[k]]:
            raise PassError(f"pass {n} and pass 1 do not have the same {differs[0]}")
    counts = {k: sum(m["counts"][k] for m in manifests) for k in ("run", "completed", "error")}
    invalid = first["counts"]["invalid"]  # the whole suite's, in every pass
    errors: defaultdict[str, int] = defaultdict(int)
    for m in manifests:
        for code, number in m["errors_by_code"].items():
            errors[code] += number
    return {**first, "status": "COMPLETE" if not errors and not invalid else "INCOMPLETE", "counts": {**counts, "invalid": invalid, "total": counts["run"] + invalid}, "errors_by_code": dict(errors)}


def join(suite: Path, chosen: list[str], passes: Path, *, run_id: str, commit_sha: str, out: Path) -> Json:
    """Checks everything, then writes the joined run into `out` in the form the runner gives one run, and returns its manifest."""
    if out.exists():
        raise PassError(f"{out.name} is already there: a run is never written over")
    planned, contracts = split(suite, chosen), Contracts()
    suite_sha = "sha256:" + hashlib.sha256((suite / "manifest.json").read_bytes()).hexdigest()
    roots = [passes / str(n) for n in range(1, len(planned) + 1)]
    if extra := sorted(p.name for p in passes.iterdir() if p.is_dir() and p not in roots):
        raise PassError(f"{extra[0]} is not a pass of this run")
    manifests = [_finished(root, n, run_id, commit_sha, suite_sha, contracts) for n, root in enumerate(roots, start=1)]
    files = [sorted((root / "results").glob("*.json")) for root in roots]
    _placed(planned, [[p.stem for p in found] for found in files])
    maps: dict[str, Json] = {name: {} for name in BY_CASE}
    unloaded: Json = {}
    any_unloaded = False
    for n, (root, manifest, found) in enumerate(zip(roots, manifests, files, strict=True), start=1):
        if manifest["counts"]["run"] != len(found):
            raise PassError(f"pass {n} did not finish: its run manifest counts {manifest['counts']['run']} cases and it has {len(found)} results")
        for path in found:
            result = load_strict(path)
            if (result.get("case_id"), result.get("run_id")) != (path.stem, run_id):
                raise PassError(f"the result of {path.stem} is of another run or case")
        for name, joined in maps.items():
            kept = load_strict(root / f"{name}.json")
            if strangers := sorted(k for k in kept if k.split(".")[0] not in planned[n - 1].cases):
                raise PassError(f"pass {n} has {name} of {strangers[0]}, which it did not run")
            joined.update(kept)
        if (root / f"{UNLOADED}.json").is_file():
            any_unloaded = True
            kept = load_strict(root / f"{UNLOADED}.json")
            if strangers := sorted(k for k in kept if k.split(".")[0] not in planned[n - 1].cases):
                raise PassError(f"pass {n} has {UNLOADED} of {strangers[0]}, which it did not run")
            unloaded.update(kept)
    document = _joined_manifest(manifests)
    if problems := contracts.errors("benchmark-run-manifest", document):
        raise PassError(f"the joined run manifest is invalid: {problems[0]}")
    (out / "results").mkdir(parents=True)
    for path in (p for found in files for p in found):
        (out / "results" / path.name).write_bytes(path.read_bytes())
    for name, joined in maps.items():
        (out / f"{name}.json").write_bytes(pretty_bytes(joined))
    if any_unloaded:
        (out / f"{UNLOADED}.json").write_bytes(pretty_bytes(unloaded))
    (out / MANIFEST).write_bytes(pretty_bytes(document))
    return document


def trips(passes: Path, ordinary: Collection[str] = ()) -> list[str]:
    """What the governed-write gates of the passes found, a trip or a gate nothing evaluated; the G2 scorecard does not judge them. Only a governed pass evaluates them. A result of an `ordinary` pass can still name them, all not
    evaluated, when its Record holds an event that only the later result form knows (runner/run.py, A957): that is no finding. One gate evaluated there, and the case is read like any other."""
    found = []
    for path in sorted(passes.glob("*/results/*.json")):
        gates = load_strict(path).get("gate_trips") or {}
        if path.parts[-3] in ordinary and all(n is None for n in gates.values()):
            continue
        found += [f"{path.stem}: {gate} {'not evaluated' if n is None else n}" for gate, n in sorted(gates.items()) if n != 0]
    return found


def _cases(n: int) -> str:
    return f"{n} case{'' if n == 1 else 's'}"


def _write_split(planned: list[Pass], to: Path) -> None:
    lines = []
    for n, p in enumerate(planned, start=1):
        (to / str(n)).mkdir(parents=True)
        (to / str(n) / CASES).write_text("\n".join(p.cases) + "\n", encoding="utf-8")
        lines.append(f"{n} {p.provider_mode or '-'} {'governed' if p.governed else '-'}")
        print(f"pass {n} of {len(planned)}: {_cases(len(p.cases))}{f', hostile provider {p.provider_mode}' if p.provider_mode else ''}{', governed writes' if p.governed else ''}")
    (to / LIST).write_text("\n".join(lines) + "\n", encoding="utf-8")


def main(argv: list[str]) -> int:
    p = argparse.ArgumentParser(prog="python -m benchmark.suites.passes", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = p.add_subparsers(dest="command", required=True)
    for name in ("split", "join"):
        c = commands.add_parser(name)
        for flag in ("--suite", "--cases", "--passes", *(("--out",) if name == "join" else ())):
            c.add_argument(flag, type=Path, required=True)
        for flag in ("--run-id", "--commit-sha") if name == "join" else ():
            c.add_argument(flag, required=True)
    args = p.parse_args(argv)
    try:
        chosen = args.cases.read_text(encoding="utf-8").split()
        if args.command == "split":
            _write_split(split(args.suite, chosen), args.passes)
            return 0
        manifest = join(args.suite, chosen, args.passes, run_id=args.run_id, commit_sha=args.commit_sha, out=args.out)
    except (OSError, ValueError, KeyError, TypeError, json.JSONDecodeError) as error:
        print(f"refused: {error}", file=sys.stderr)
        return 2
    planned = split(args.suite, chosen)
    ordinary = {str(n): len(p.cases) for n, p in enumerate(planned, start=1) if not p.governed}
    print(f"joined: {_cases(manifest['counts']['run'])} of {len(planned)} passes, {manifest['counts']['error']} errors")
    print(f"governed-write gates: not evaluated in the ordinary passes ({_cases(sum(ordinary.values()))}); a finding of the others is named")
    for line in (tripped := trips(args.passes, ordinary.keys())):
        print(f"governed-write gate: {line}", file=sys.stderr)
    return 1 if tripped else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
