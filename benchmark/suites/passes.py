"""The passes of one G2 run (BEN-12). Stub: one pass with every case, and a join that refuses nothing."""
import sys
from pathlib import Path
from typing import Any, NamedTuple

Json = dict[str, Any]


class PassError(ValueError):
    pass


class Pass(NamedTuple):
    cases: list[str]
    provider_mode: str | None


def split(suite: Path, chosen: list[str]) -> list[Pass]:
    return [Pass(sorted(chosen), None)]


def join(suite: Path, chosen: list[str], passes: Path, *, run_id: str, commit_sha: str, out: Path) -> Json:
    return {}


def main(argv: list[str]) -> int:
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
