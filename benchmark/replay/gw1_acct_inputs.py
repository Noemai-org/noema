"""`benchmark/replay/gw1_acct_inputs.json` (A1362, A1403): the inputs of the three GW1 cases that run with the acct pack (suite `gw1-v1`, seed 20261020), for one recorded compile run made with that pack
(`pack_ref` `acct@1.0.0`, suite `gw1-acct` of `bench-live-compile`). Built exactly like `gw1_inputs.json` (the same builder, the same shape: inputs only, no expectation, no oracle reference, INV-22), over the
three cases alone, so the first pack's recordings in `gw1-compile` are not asked for again and are never re-recorded.

`python -m benchmark.replay.gw1_acct_inputs --write` regenerates the file; `--check` fails when the committed file is not equal to a fresh export. The fixture of canonical inputs beside it,
`gw1_acct_canonical_inputs.json`, is written by the core's Go generator with the acct pack's own file:

    cd services/core && go test -count=1 -run '^TestWriteG1Fixture$' ./orchestrator/portadapters/interpreter/ -args -g1-inputs <repo>/benchmark/replay/gw1_acct_inputs.json \\
        -g1-fixture <repo>/benchmark/replay/gw1_acct_canonical_inputs.json -g1-pack <repo>/packs/acct_v1.json -g1-pack-ref acct@1.0.0

SYNTHETIC."""
import argparse
import sys
from pathlib import Path

from benchmark.generator.generate import DEFAULT_SEED, generate_gw1
from benchmark.replay.gw1_inputs import build as build_inputs
from benchmark.replay.gw1_inputs import canonical

SEED = DEFAULT_SEED
CASES = ("BEN-AUTH-0952", "BEN-AUTH-0953", "BEN-POL-0951")
PATH = Path(__file__).resolve().parent / "gw1_acct_inputs.json"


def build(suite):  # type: ignore[no-untyped-def]
    return build_inputs(suite, CASES)


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="python -m benchmark.replay.gw1_acct_inputs", description=__doc__)
    mode = p.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    args = p.parse_args(argv)
    fresh = canonical(build(generate_gw1(SEED))) + b"\n"
    if args.write:
        PATH.write_bytes(fresh)
        sys.stdout.write(f"wrote {PATH.name}\n")
        return 0
    if not PATH.is_file() or PATH.read_bytes() != fresh:
        sys.stdout.write(f"{PATH.name} is not equal to a fresh export (run --write and commit it)\n")
        return 1
    sys.stdout.write(f"{PATH.name} equals a fresh export\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
