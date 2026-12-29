"""Build an UNSIGNED release record from files, or check a record. `python -m benchmark.release build --versions V --scorecard S --replay R` prints the record; `check RECORD` exits
0 only when it is a release by `check_release` with a verifier; this command gives it none, so it always exits 3 for a record it was handed (a signature can only be accepted by a
caller that holds a verifier). It writes nothing and holds no key."""
import json
import sys
from pathlib import Path
from typing import Any

from benchmark.release.record import build, check_release


def _load(path: str) -> dict[str, Any]:
    with Path(path).open(encoding="utf-8") as handle:
        loaded: dict[str, Any] = json.load(handle)
    return loaded


def main(argv: list[str]) -> int:
    if len(argv) == 7 and argv[0] == "build" and argv[1] == "--versions" and argv[3] == "--scorecard" and argv[5] == "--replay":
        try:
            record = build(_load(argv[2]), _load(argv[4]), _load(argv[6]))
        except (OSError, ValueError) as error:
            print(f"refused: {type(error).__name__}", file=sys.stderr)
            return 2
        print(json.dumps(record, sort_keys=True, indent=2))
        return 0
    if len(argv) == 2 and argv[0] == "check":
        try:
            reasons = check_release(_load(argv[1]), verifier=None)
        except (OSError, ValueError) as error:
            print(f"refused: {type(error).__name__}", file=sys.stderr)
            return 2
        for reason in reasons:
            print(f"NOT A RELEASE: {reason}")
        return 3
    print("usage: build --versions V --scorecard S --replay R | check RECORD", file=sys.stderr)
    return 2


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
