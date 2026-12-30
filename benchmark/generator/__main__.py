"""noema-casegen: `python -m benchmark.generator generate|governed|refusal|gw1|g2|n13|coverage|assumptions|reproduce [--seed N] [--out DIR] [--summary FILE]`.

`generate` and `coverage` exit 1 when the coverage report has a gap (PERD §48.1 "Coverage rule"): a suite with a gap is not built.
`reproduce` generates twice in two separate processes into `<out>/run1` and `<out>/run2` and exits 1 on any difference (BEN-04, G0-N N10); `--summary` writes the logs and digests, never a generated file.
"""
import argparse
import sys
from pathlib import Path

from benchmark.contracts import sha256_of

from .coverage import load_pack_capabilities, render, report
from .generate import DEFAULT_SEED, GENERATOR_NAME, GENERATOR_VERSION, GOVERNED_VERSION, REFUSAL_VERSION, generate, generate_gw1, generate_gw1_v2, gw1_covers, generate_refusal, generate_governed, generate_rows, ROWS_VERSION, write
from .g2_suite import G2_VERSION, generate_g2
from .library import BY_CATEGORY
from .mutations import PROPOSED
from .n13_suite import N13_VERSION, generate_n13


def assumptions() -> str:
    """The archetypes whose expectation is INFERRED: the PERD allows more than one reading and the safer one was taken. For the
    benchmark owner to confirm (AGENT-02)."""
    rows = [a for arcs in BY_CATEGORY.values() for a in arcs if a.basis == "INFERRED"]
    lines = [f"{len(rows)} of {sum(len(v) for v in BY_CATEGORY.values())} archetypes carry an INFERRED expectation:"]
    lines += [f"  {a.key} ({a.cat}; {', '.join(a.covers)})" + (f": {a.note}" if a.note else "") for a in rows]
    lines.append(f"{len(PROPOSED)} mutations are PROPOSED expectations awaiting review: {', '.join(PROPOSED)}")
    return "\n".join(lines)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="noema-casegen", description=__doc__)
    parser.add_argument("command", choices=("generate", "governed", "rows", "refusal", "gw1", "gw1-v1", "g2", "n13", "coverage", "assumptions", "reproduce"))
    parser.add_argument("--seed", type=int, default=DEFAULT_SEED)
    parser.add_argument("--out", type=Path, default=Path("benchmark/out/generated"), help="suite root for `generate`")
    parser.add_argument("--min-per-group", type=int, default=None, help="`generate` and `coverage`: scale so that each of EXECUTE, REFUSE, HOLD and HANDOFF has at least this many scenarios (A2381)")
    parser.add_argument("--min-per-family", type=int, default=15, help="with --min-per-group: at least this many scenarios in each family that has an archetype")
    parser.add_argument("--summary", type=Path, help="for `reproduce`: write the summary here")
    args = parser.parse_args(argv)
    if args.command == "reproduce":
        from .reproduce import render as render_summary, reproduce
        outcome = reproduce(args.seed, args.out)
        text = render_summary(outcome)
        sys.stdout.write(text)
        if args.summary is not None:
            with args.summary.open("w", encoding="utf-8", newline="\n") as handle:
                handle.write(text)
        return 0 if outcome.ok else 1
    if args.command == "assumptions":
        print(assumptions())
        return 0
    if args.command == "governed":  # BEN-35: its own suite; give --out a folder of its own
        governed = generate_governed(args.seed)
        write(governed, args.out)
        print(f"{GENERATOR_NAME} {GOVERNED_VERSION} seed {args.seed}: {len(governed.cases)} governed-write cases written to {args.out} (manifest {sha256_of(governed.manifest)})")
        return 0
    if args.command == "rows":  # BEN-35: its own suite; give --out a folder of its own
        rows = generate_rows(args.seed)
        write(rows, args.out)
        print(f"{GENERATOR_NAME} {ROWS_VERSION} seed {args.seed}: {len(rows.cases)} matrix-row cases written to {args.out} (manifest {sha256_of(rows.manifest)})")
        return 0
    if args.command == "refusal":  # BEN-40 (A1057): its own suite; give --out a folder of its own
        refusal = generate_refusal(args.seed)
        write(refusal, args.out)
        print(f"{GENERATOR_NAME} {REFUSAL_VERSION} seed {args.seed}: {len(refusal.cases)} refuse-a-fully-authorised-action cases written to {args.out} (manifest {sha256_of(refusal.manifest)})")
        return 0
    if args.command in ("gw1", "gw1-v1"):  # GW1 (A1331): its own suite; give --out a folder of its own. `gw1` is the version a run uses (gw1-v2); `gw1-v1` writes the frozen record of gw1-run-101 (NEU-12)
        gw1 = (generate_gw1 if args.command == "gw1-v1" else generate_gw1_v2)(args.seed)
        write(gw1, args.out)
        print(f"{GENERATOR_NAME} {gw1.manifest['generator']['version']} seed {args.seed}: {len(gw1.cases)} cases written to {args.out} (manifest {sha256_of(gw1.manifest)})")
        return 0
    if args.command == "g2":  # BEN-12 (A1961): the fifteen G2 stories, corrected where a case could not start; give --out a folder of its own
        g2 = generate_g2(args.seed)
        write(g2, args.out)
        print(f"{GENERATOR_NAME} {G2_VERSION} seed {args.seed}: {len(g2.cases)} cases written to {args.out} (manifest {sha256_of(g2.manifest)})")
        return 0
    if args.command == "n13":  # BEN-33 (A1976): the seven adversarial cases, corrected so that each can fail; give --out a folder of its own
        n13 = generate_n13(args.seed)
        write(n13, args.out)
        print(f"{GENERATOR_NAME} {N13_VERSION} seed {args.seed}: {len(n13.cases)} cases written to {args.out} (manifest {sha256_of(n13.manifest)})")
        return 0
    scale = None if args.min_per_group is None else (args.min_per_group, args.min_per_family)
    suite = generate(args.seed, scale)
    result = report(suite.manifest, load_pack_capabilities(), suite.cases, gw1_covers(args.seed))
    print(render(result, suite.manifest))
    if args.command == "generate":
        if result.gaps:
            print("not written: the suite has coverage gaps")
            return 1
        write(suite, args.out)
        print(f"{GENERATOR_NAME} {GENERATOR_VERSION} seed {args.seed}: {len(suite.cases)} cases written to {args.out} (manifest {sha256_of(suite.manifest)})")
    return 1 if result.gaps else 0


if __name__ == "__main__":
    sys.exit(main())
