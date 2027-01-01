"""`python -m benchmark.gate build CHECKLIST.md` prints the evidence part of a G3 gate record to standard output. It writes no file, signs nothing and fills no outcome."""
import sys
from pathlib import Path

from benchmark.gate.record import build, parse_checklist


def main(argv: list[str]) -> int:
    if len(argv) != 2 or argv[0] != "build":
        print("usage: build CHECKLIST.md", file=sys.stderr)
        return 2
    try:
        text = Path(argv[1]).read_text(encoding="utf-8")
        print(build(parse_checklist(text)))
    except (OSError, ValueError) as error:
        print(f"refused: {type(error).__name__}", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
