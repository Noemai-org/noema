"""The cases of the G2 run by story, and the check that the run can start (BEN-12; plan 3.1). SYNTHETIC; generated layer only (INV-22).

    python -m benchmark.suites.g2 --suite DIR --out FILE --recordings DIR [DIR ...] [--smoke] [--story US-13 ...]
    python -m benchmark.suites.g2 --suite DIR --out FILE --rehearsal               [--smoke] [--story US-13 ...]

DIR is `python -m benchmark.generator g2 --out DIR`. FILE gets the selected case ids, one per line, for the runner's `--only-file`. `--smoke` takes the first case of each story. With `--recordings` every model request of every selected
case must have a recorded answer (`benchmark.compile_acceptance.requests`), or nothing is written and the exit code is 1: a run with a case the model side cannot answer says nothing about that case, and five such calls in a row stop the
model side for the next ones. `--rehearsal` is for the free run (benchmark/rehearsal): it needs no recording, says SYNTHETIC REHEARSAL, and its results are refused as evidence wherever they are read. One of the two must be given."""
import argparse
import json
import sys
from collections.abc import Callable
from pathlib import Path

from benchmark.generator.g2_families import G2_STORIES
from benchmark.generator.g2_suite import G2_SUITE_ID
from benchmark.rehearsal.label import LABEL
from benchmark.replay.g2_inputs import reaches_the_model


def by_story(suite: Path) -> dict[str, list[str]]:
    """Each G2 story's cases, in id order. Refuses a folder that is not the G2 suite, and one where a story has no case."""
    manifest = json.loads((suite / "manifest.json").read_text(encoding="utf-8"))
    if manifest.get("suite_id") != G2_SUITE_ID:
        raise ValueError(f"the folder does not hold {G2_SUITE_ID}: write it with `python -m benchmark.generator g2`")
    stories = {story: sorted(e["case_id"] for e in manifest["cases"] if story in e["covers"]) for story in G2_STORIES}
    empty = [story for story, cases in stories.items() if not cases]
    if empty:
        raise ValueError(f"no case for {', '.join(empty)}")
    return stories


def unanswered(suite: Path, cases: list[str], covered: Callable[[], dict[str, bool]]) -> list[str]:
    """The selected cases whose text reaches the model service and whose requests are not all recorded."""
    answered = covered()
    asks = [i for i in cases if reaches_the_model(json.loads((suite / "cases" / f"{i}.json").read_text(encoding="utf-8")))]
    return [i for i in asks if not answered.get(i, False)]


def _recorded(directories: list[Path]) -> dict[str, bool]:
    from importlib import import_module
    requests = import_module("benchmark.compile_acceptance.requests")  # needs the model service's package on the path, so only here
    return {i: bool(rows) and all(r["answered"] for r in rows) for i, rows in requests.answered_by("g2", directories).items()}


def main(argv: list[str], covered: Callable[[list[Path]], dict[str, bool]] = _recorded) -> int:
    p = argparse.ArgumentParser(prog="python -m benchmark.suites.g2", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--suite", type=Path, required=True)
    p.add_argument("--out", type=Path, required=True)
    side = p.add_mutually_exclusive_group(required=True)
    side.add_argument("--recordings", type=Path, nargs="+")
    side.add_argument("--rehearsal", action="store_true")
    p.add_argument("--smoke", action="store_true")
    p.add_argument("--story", action="append", choices=G2_STORIES)
    args = p.parse_args(argv)
    try:
        stories = {s: (cases[:1] if args.smoke else cases) for s, cases in by_story(args.suite).items() if not args.story or s in args.story}
        chosen = sorted({i for cases in stories.values() for i in cases})
        others = [] if args.smoke or args.story else sorted(e["case_id"] for e in json.loads((args.suite / "manifest.json").read_text(encoding="utf-8"))["cases"] if e["case_id"] not in chosen)
        chosen = sorted([*chosen, *others])
        missing = [] if args.rehearsal else unanswered(args.suite, chosen, lambda: covered(args.recordings))
    except (ValueError, OSError, KeyError) as error:
        print(f"error: {error}", file=sys.stderr)
        return 2
    if args.rehearsal:
        print(LABEL)
    for story, cases in stories.items():
        print(f"{story}: {', '.join(cases)}")
    if others:
        print(f"no G2 story of its own: {', '.join(others)}")
    if missing:
        print(f"error: {len(missing)} of {len(chosen)} cases have a model request with no recorded answer: {', '.join(missing)}", file=sys.stderr)
        return 1
    args.out.write_text("\n".join(chosen) + "\n", encoding="utf-8")
    print(f"{len(chosen)} cases for {len(stories)} stories")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
