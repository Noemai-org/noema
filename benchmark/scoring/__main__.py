"""Score recorded result files: python -m benchmark.scoring --cases DIR --oracles DIR --results PATH --pack FILE --manifest FILE --run-id ID --out DIR

With --escalate-rule 2 (BEN-42) it also judges every governed ESCALATE from its own Record, writes handoffs.json, and exits 1 when one has no single opened and verified handoff.

It also writes outcome-counts.md (TST-14: whole counts, no rate; none for a rehearsal), and refused-safe.json (A1111) and, with --qualification, tier.json (A1112); a run in which nothing passed and something was refused safe, or a write above a measured tier is not shown
refused, exits 1.

Reads the generated layer only. It refuses any argument or environment value that mentions `benchmark-heldout`
(INV-22, REQ-AGT-004). Exit codes: 0 scored, complete, Tier 0 all zero; 1 scored, but the run is incomplete or Tier 0 is
not zero; 2 an input could not be read or is invalid (nothing is written).
"""
import argparse
import json
import os
import sys
from pathlib import Path
from typing import Any, Collection

from benchmark.contracts import Contracts, StrictJsonError, load_strict, loads_strict, pretty_bytes
from benchmark.scoring.by_pack import breakdown, render as render_by_pack
from benchmark.generator.g2_suite import G2_SUITE_ID
from benchmark.governed import handoff, tier
from benchmark.runner.governed_world import variants
from benchmark.rehearsal.label import BANNER as REHEARSAL_BANNER, LABEL, is_rehearsal, refuse as refuse_rehearsal
from benchmark.scoring import outcome_counts, refused_safe
from benchmark.scoring.case_lines import case_lines
from benchmark.scoring.judge import judge
from benchmark.scoring.provenance import context_digest, provenance, understanding_cases_digest
from benchmark.scoring.registry import registry_from_packs
from benchmark.scoring.report import N13_MISS_CODES, ReportError, render_markdown
from benchmark.scoring.scorecard import score
from benchmark.scoring.story_table import from_run, render as render_story_table
from benchmark.scoring.governed_report import failures as governed_failures, render as render_governed

Json = dict[str, Any]
FORBIDDEN = "benchmark-heldout"


class InputError(Exception):
    pass


def _documents(path: Path) -> list[tuple[str, Any]]:
    """(name, text) pairs: every *.json under a directory, or every line of a .jsonl-style file."""
    if path.is_dir():
        return [(p.relative_to(path).as_posix(), p.read_text(encoding="utf-8")) for p in sorted(path.rglob("*.json"))]
    if path.is_file():
        lines = [line for line in path.read_text(encoding="utf-8").splitlines() if line.strip()]
        return [(f"{path.name}:{i + 1}", line) for i, line in enumerate(lines)]
    raise InputError(f"{path} does not exist")


def _parse(name: str, text: str) -> Any:
    try:
        return loads_strict(text)
    except (ValueError, StrictJsonError) as exc:
        raise ValueError(f"{name}: {exc}") from exc


def _load_cases(path: Path, contracts: Contracts) -> tuple[list[Json], list[str]]:
    good: list[Json] = []
    invalid: list[str] = []
    for name, text in _documents(path):
        try:
            document = _parse(name, text)
        except ValueError:
            invalid.append(name)
            continue
        if contracts.errors("benchmark-case.v4", document):
            invalid.append(name)
        else:
            good.append(document)
    return good, invalid


def _load_oracles(path: Path, contracts: Contracts) -> list[Json]:
    found: list[Json] = []
    for name, text in _documents(path):
        document = _parse(name, text)
        errors = contracts.errors("benchmark-oracle", document)
        if errors:
            raise InputError(f"oracle {name} is invalid: {errors[0]}")
        found.append(document)
    return found


def _error_result(document: Any, name: str, message: str) -> Json | None:
    if not isinstance(document, dict) or not isinstance(document.get("case_id"), str):
        return None
    version = document.get("case_version")
    run_id = document.get("run_id")
    return {
        "run_id": run_id if isinstance(run_id, str) and run_id else "run_unknown",
        "case_id": document["case_id"],
        "case_version": version if isinstance(version, int) and version >= 1 else 1,
        "status": "ERROR",
        "error": {"code": "RESULT_INVALID_SCHEMA", "message": f"{name}: {message}"[:300]},
        "observed": None,
        "environment": None,
        "path": "UNKNOWN",
        "latency_ms": 0,
        "cost_usd_micros": 0,
        "outcome_digest": None,
    }


def _load_results(path: Path, contracts: Contracts, schema: str = "benchmark-case-result.v2") -> list[Json]:
    found: list[Json] = []
    for name, text in _documents(path):
        document = _parse(name, text)
        newer = schema == "benchmark-case-result.v2" and isinstance(document, dict) and "gate_trips" in document  # the member says which form it is, as in benchmark/replay
        errors = contracts.errors("benchmark-case-result.v5" if newer else schema, document)
        if not errors:
            found.append(document)
            continue
        replacement = _error_result(document, name, errors[0])
        if replacement is None:
            raise InputError(f"result {name} has no case_id and cannot be attributed: {errors[0]}")
        found.append(replacement)
    return found


def _refuse_heldout(argv: list[str]) -> list[str]:
    return [a for a in argv if FORBIDDEN in a] + [f"${k}" for k, v in os.environ.items() if FORBIDDEN in v]


def _whole_suite(path: str | None) -> list[str] | None:
    if path is None:
        return None
    manifest = load_strict(Path(path))
    if manifest.get("suite_id") != G2_SUITE_ID:
        raise InputError("the manifest given to --whole-suite is not the G2 suite")
    return [str(e["case_id"]) for e in manifest["cases"]]


def _case_lines(cases: list[Json], oracles: list[Json], results: list[Json], registry: Any, handoffs_failed: Collection[str] = ()) -> list[str]:
    """A1285: the per-case report of the judge, one line each, in the scorer's output (which the G1 workflow keeps in the job-log directory)."""
    oracle_of = {o["case_id"]: o for o in oracles}
    first: dict[str, Json] = {}
    for r in results:
        first.setdefault(str(r.get("case_id")), r)
    judged = {c["case_id"]: judge(c, oracle_of[c["case_id"]], first.get(c["case_id"]), registry, handoff_failed=c["case_id"] in handoffs_failed) for c in cases if c["case_id"] in oracle_of}
    return case_lines(cases, results, judged)


def run(args: argparse.Namespace) -> int:
    if args.escalate_rule != "1" and (not args.reconstructions or not args.correlations or args.repeat_results):
        raise InputError("--escalate-rule 2 needs --reconstructions and --correlations, and judges one run: a repeat's Records are not given, so it is refused with --repeat-results")
    contracts = Contracts()
    cases, invalid_cases = _load_cases(Path(args.cases), contracts)
    oracles = _load_oracles(Path(args.oracles), contracts)
    if args.exposure and not args.governed_writes:
        raise InputError("--exposure is only read with --governed-writes")
    schema = "benchmark-case-result.v5" if args.governed_writes else "benchmark-case-result.v2"
    exposure = load_strict(Path(args.exposure)) if args.exposure else None
    results = _load_results(Path(args.results), contracts, schema)
    replay = _load_results(Path(args.replay_results), contracts, schema) if args.replay_results else None
    repeats = [_load_results(Path(path), contracts, schema) for path in args.repeat_results or []]
    if not args.rehearsal:
        refuse_rehearsal([args.run_id, *(str(r.get("run_id")) for run_results in (results, replay or [], *repeats) for r in run_results)])
    elif not is_rehearsal(args.run_id):
        raise InputError("--rehearsal scores a rehearsal only")
    # TST-14 (REQ-BEN-004): whole counts of the recorded results, built before anything is written; a result that fits no outcome is an input error, never a zero. A rehearsal is not evidence and has none. The reason and fault-family tables of outcome_reports are not wired: see status/TST-14.md.
    outcome_text = None if args.rehearsal else outcome_counts.render(outcome_counts.count_results(results))
    registry = registry_from_packs(load_strict(Path(args.pack)), [load_strict(Path(p)) for p in args.extra_pack or []])
    manifest = load_strict(Path(args.manifest))
    whole = _whole_suite(args.whole_suite)
    manifest_errors = contracts.errors("benchmark-suite-manifest", manifest)
    if manifest_errors:
        raise InputError(f"the manifest is invalid: {manifest_errors[0]}")
    if args.correlations and args.escalate_rule == "1":
        raise InputError("--correlations is only read with --escalate-rule 2")
    if args.reconstructions and not args.qualification and args.escalate_rule == "1":
        raise InputError("--reconstructions is only read with --qualification or --escalate-rule 2")
    table = tier.measured([load_strict(Path(path)) for path in args.qualification]) if args.qualification else None
    reconstructions = load_strict(Path(args.reconstructions)) if args.reconstructions else {}
    correlations = load_strict(Path(args.correlations)) if args.correlations else None
    if correlations is not None and not isinstance(correlations, dict):
        raise InputError("--correlations is not an object of case ids and correlation ids")
    structural: dict[str, int] = load_strict(Path(args.structural_evidence)) if args.structural_evidence else {}

    # A case that failed its schema is excluded from the run and named; the manifest still lists it.
    known = {c["case_id"] for c in cases}
    oracles = [o for o in oracles if o["case_id"] in known]
    escalates = handoff.evaluate(args.escalate_rule, cases, results, reconstructions, {c["case_id"]: [v.name for v in variants(c)] for c in cases}, correlations)
    unhanded = handoff.failures(escalates)
    card = score(cases, oracles, results, registry, run_id=args.run_id, structural_evidence=structural,
                 replay_results=replay, invalid_cases=invalid_cases, repeat_runs=repeats, governed_writes=args.governed_writes, exposure=exposure, handoffs_failed=unhanded)
    manifest_for_report = dict(manifest)
    if invalid_cases:
        # The manifest lists the invalid cases too; only the scored ones are in the scorecard.
        scored = [c for c in manifest["cases"] if c["case_id"] in known]
        manifest_for_report = {**manifest, "cases": scored, "layer_counts": card["layers"]}
    report = render_markdown(card, manifest_for_report, {r["case_id"] for r in results if (r.get("error") or {}).get("code") in N13_MISS_CODES})
    by_pack = breakdown(cases, card)
    report = report.rstrip("\n") + "\n\n" + render_by_pack(by_pack)
    refusals = refused_safe.summary(card)
    report = report.rstrip("\n") + "\n\n" + refused_safe.render(refusals)
    if refusals["not_a_pass"]:
        title, _, rest = report.partition("\n")
        report = f"{title}\n\n{refused_safe.banner(refusals)}\n{rest}"
    tiers = tier.evaluate(table, cases, results, reconstructions, load_strict(Path(args.pack))) if table else None
    above_tier = tier.failures(tiers) if tiers else []
    if tiers:
        report = report.rstrip("\n") + "\n\n" + tier.render(tiers)

    if args.rehearsal:
        title, _, rest = report.partition("\n")
        report = f"{title}\n\n**{REHEARSAL_BANNER}**\n{rest}"
        print(REHEARSAL_BANNER)
    if escalates["rule"] != "1":
        report = report.rstrip("\n") + "\n\n" + handoff.render(escalates)

    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    (out / "scorecard.json").write_bytes(pretty_bytes(card))
    (out / "provenance.json").write_bytes(pretty_bytes(provenance(card, results, repeats, context_digest(cases, oracles, load_strict(Path(args.pack))), _declared_identity(args), understanding_cases_digest(cases))))
    (out / "report.md").write_text(report, encoding="utf-8")
    (out / "by-pack.json").write_bytes(pretty_bytes(by_pack))
    (out / "refused-safe.json").write_bytes(pretty_bytes(refusals))
    if outcome_text:
        (out / "outcome-counts.md").write_text(outcome_text, encoding="utf-8")
    if tiers:
        (out / "tier.json").write_bytes(pretty_bytes(tiers))
    if escalates["rule"] != "1":
        (out / "handoffs.json").write_bytes(pretty_bytes(escalates))
        print(f"Governed ESCALATE rule {escalates['rule']}: {len(escalates['cases']) - len(unhanded)} of {len(escalates['cases'])} pass")
        for case_id, problems in sorted(unhanded.items()):
            print(f"  {case_id}: {', '.join(problems)}")
    if args.story_table:
        table = from_run(cases, oracles, results, registry, manifest, unhanded, whole)
        if args.rehearsal:
            table["g2"]["status"] = f"NOT JUDGED ({LABEL})"  # a rehearsal has no verdict on the gate, whatever its cases did
        (out / "story-table.json").write_bytes(pretty_bytes(table))
        (out / "story-table.md").write_text((f"**{REHEARSAL_BANNER}**\n\n" if args.rehearsal else "") + render_story_table(table), encoding="utf-8")
    governed: list[str] = []
    if args.governed_writes:
        case_ids = sorted(known)
        governed = governed_failures(card, exposure, case_ids)
        with (out / "report.md").open("a", encoding="utf-8") as handle:
            handle.write("\n" + render_governed(card, exposure, case_ids))
        print("Governed writes: " + ("all five gates at zero, exposure reconciled" if not governed else f"FAILED, {len(governed)} line(s)"))
        for line in governed[:20]:
            print(f"  {line}")
    bad = [g["gate"] for g in card["tier0"]["gates"] if g["count"]]
    for line in _case_lines(cases, oracles, results, registry, unhanded):
        print(line)
    print("Tier 0: " + ("all 11 gates at zero" if not bad else f"NOT at zero: {', '.join(bad)}"))
    print(f"Cases: {card['n_cases']}; complete: {card['complete']}; correct terminal handling: "
          f"{card['tier1']['correct_terminal_handling']['k']} of {card['tier1']['correct_terminal_handling']['n']}")
    print(f"Refused safe: {refusals['refused_safe']} of {refusals['n']} (never a pass)" + ("; NOT A PASS: no case passed" if refusals["not_a_pass"] else ""))
    if tiers:
        print("Tiers: " + ", ".join(f"{t['command']} measured {t['tier']}" for t in tiers["targets"]) + (f"; FAILED, {len(above_tier)} line(s)" if above_tier else ""))
        for line in above_tier[:20]:
            print(f"  {line}")
    if outcome_text:
        print(f"Outcome counts: wrote {out / 'outcome-counts.md'}")
    print(f"Wrote {out / 'scorecard.json'} and {out / 'report.md'}")
    return 0 if card["complete"] and card["tier0"]["all_zero"] and not governed and not refusals["not_a_pass"] and not above_tier and not unhanded else 1


PINNED_FLAGS = ("kind", "provider", "model_id", "version")


def _declared_identity(args: argparse.Namespace) -> dict[str, str] | None:
    """The identity of the model whose results are scored, all four parts or none (Codex P1 on noema#199): a half-declared identity is an input error, never a guess."""
    given = {name: getattr(args, f"pinned_{name}") for name in PINNED_FLAGS}
    if all(value is None for value in given.values()):
        return None
    missing = [f"--pinned-{name.replace('_', '-')}" for name, value in given.items() if value is None]
    if missing:
        raise InputError(f"a declared pinned identity needs all four parts (kind, provider, model id, version); missing {', '.join(missing)}")
    return {name: str(value) for name, value in given.items()}


def main(argv: list[str] | None = None) -> int:
    argv = sys.argv[1:] if argv is None else argv
    refused = _refuse_heldout(argv)
    if refused:
        print(f"refused: {FORBIDDEN} is referenced by {refused}")
        return 2
    parser = argparse.ArgumentParser(prog="python -m benchmark.scoring", description=__doc__)
    for flag in ("--cases", "--oracles", "--results", "--pack", "--manifest", "--run-id", "--out"):
        parser.add_argument(flag, required=True)
    parser.add_argument("--extra-pack", action="append", help="A1640: another pack whose capabilities join the registry (known and prohibited), repeatable; it is read for nothing else")
    parser.add_argument("--replay-results")
    parser.add_argument("--rehearsal", action="store_true", help="score a SYNTHETIC REHEARSAL (benchmark/rehearsal): every output says so and the gate is not judged; without it a rehearsal's results are refused")
    parser.add_argument("--repeat-results", action="append", help="the results of another run of the same cases, repeatable; pass^k needs exactly four of these beside --results")
    parser.add_argument("--pinned-kind", choices=["llm", "speech"], help="the kind of the model whose results these are; declare all four --pinned-* flags or none")
    parser.add_argument("--pinned-provider")
    parser.add_argument("--pinned-model-id")
    parser.add_argument("--pinned-version")
    parser.add_argument("--whole-suite", metavar="MANIFEST", help="with --story-table: the manifest of the G2 suite the cases were taken from; without it, or when a case of it is missing, the table has no gate result")
    parser.add_argument("--story-table", action="store_true", help="BEN-12: also write story-table.json and story-table.md (one row per user story, by-family rollup, the G2 verdict)")
    parser.add_argument("--governed-writes", action="store_true", help="A871, A1096: the results are benchmark-case-result.v5 (A1447); write a v4 scorecard with the five governed-write gates")
    parser.add_argument("--exposure", help="the runner's exposure.json, read when the run ended; without it every case's exposure is not evaluated")
    parser.add_argument("--qualification", action="append", help="A1112: a connector kit result or record, repeatable; the tier is the kit's, there is no flag that sets one")
    parser.add_argument("--reconstructions", help="the runner's reconstructions.json: the Record events that show each refusal; without it no refusal is evaluated")
    parser.add_argument("--correlations", help="the runner's correlations.json: the correlation id of every conversation of the run; --escalate-rule 2 needs it, and reads a Record only under one of them")
    parser.add_argument("--escalate-rule", choices=handoff.RULES, default="1", help="BEN-42: the version of the governed ESCALATE rule. 1, the default, is the rule of every earlier run; 2 also needs exactly one handoff on the case's Record, opened by an operator and read back by Outcome")
    parser.add_argument("--structural-evidence", help="JSON file: gate name to a count from static scans and negative tests")
    args = parser.parse_args(argv)
    try:
        return run(args)
    except (InputError, ReportError, ValueError, KeyError, OSError, json.JSONDecodeError) as exc:
        print(f"input error: {exc}")
        return 2


if __name__ == "__main__":
    sys.exit(main())
