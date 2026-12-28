"""Cases per pack and per neutral failure class: `python -m benchmark.generator.class_table [--seed N]`.

The pack is read from the case (`pack_version`, the part before `@`). A case with no pack, or no class, is counted under `unassigned`, never dropped (A1056). SYNTHETIC.
"""
import argparse
import sys
from collections import Counter
from collections.abc import Iterable, Mapping
from typing import Any

from .failure_class import CLASSES
from .generate import DEFAULT_SEED, generate

PACK_UNASSIGNED = "unassigned"
Cell = tuple[str, str]


def pack_of(case: Mapping[str, Any]) -> str:
    version = case.get("pack_version")
    return version.partition("@")[0] if isinstance(version, str) and version.partition("@")[0] else PACK_UNASSIGNED


def table(cases: Iterable[Mapping[str, Any]]) -> Counter[Cell]:
    counts: Counter[Cell] = Counter()
    for case in cases:
        cls = case.get("failure_class")
        counts[(pack_of(case), cls if cls in CLASSES else PACK_UNASSIGNED)] += 1
    return counts


def render(counts: Mapping[Cell, int]) -> str:
    packs = sorted({p for p, _ in counts}, key=lambda p: (p == PACK_UNASSIGNED, p))
    columns = [*CLASSES, PACK_UNASSIGNED]
    out = ["| pack | " + " | ".join(columns) + " | total |", "|---|" + "---|" * (len(columns) + 1)]
    for pack in packs:
        row = [counts.get((pack, c), 0) for c in columns]
        out.append(f"| {pack} | " + " | ".join(map(str, row)) + f" | {sum(row)} |")
    column_totals = [sum(n for (_, c), n in counts.items() if c == col) for col in columns]
    out.append("| all | " + " | ".join(map(str, column_totals)) + f" | {sum(column_totals)} |")
    out.append(f"\ntotal {sum(counts.values())} cases; a case with no pack or no class is under `{PACK_UNASSIGNED}`.")
    return "\n".join(out)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="class_table", description=__doc__)
    parser.add_argument("--seed", type=int, default=DEFAULT_SEED)
    args = parser.parse_args(argv)
    print(render(table(generate(args.seed).cases.values())))
    return 0


if __name__ == "__main__":
    sys.exit(main())
