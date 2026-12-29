"""The replay and the record of a pair run through the bench stack (BEN-29, A2404; REQ-BEN-004, INV-21). SYNTHETIC.

`bench-stack-suite.yml` runs leg a, a reset and leg b inside the stack, each leg writing `<out>/a` and `<out>/b` (the runner's `run` and `subset`). This script does what `benchmark.suites replay-twice` does after its
legs: replays the two over every case of the leg's own selection, with only the registry-named open exclusions that selection holds left out, and writes the pair's own record, `<out>/replay-twice.json`, with the
same `record()` that command uses. A pair is evidence only when both legs exited 0 or 1 and recorded a reset, the replay is IDENTICAL over every selected case and the report is this pair's. It starts nothing,
reads no oracle and no held-out set, and calls no model.
Usage: python3 -I tools/ci/bench_stack_pair_record.py OUT SUITE RUN_ID CODE_A CODE_B   Exit 0 only for a pair that is evidence."""
import json
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from benchmark.contracts import pretty_bytes  # noqa: E402
from benchmark.suites.g1 import combine  # noqa: E402
from benchmark.suites.replay_twice import EXCLUSIONS, exclusions_in, record, replay_argv  # noqa: E402


def leg(out: Path) -> dict | None:  # type: ignore[type-arg]
    try:
        loaded = json.loads((out / "suite-run.json").read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    return loaded if isinstance(loaded, dict) else None


def main(argv: list[str]) -> int:
    if len(argv) != 5 or not argv[3].lstrip("-").isdigit() or not argv[4].lstrip("-").isdigit():
        print("usage: bench_stack_pair_record.py OUT SUITE RUN_ID CODE_A CODE_B", file=sys.stderr)
        return 2
    out, name, run_id, code_a, code_b = Path(argv[0]), argv[1], argv[2], int(argv[3]), int(argv[4])
    report = None
    replay_code = 2
    if code_a in (0, 1) and code_b in (0, 1):
        registry = json.loads(EXCLUSIONS.read_text(encoding="utf-8"))["exclusions"]
        cut = exclusions_in(out / "a" / "subset", registry, out / "open_exclusions.subset.json")
        replay_code = subprocess.run(replay_argv(str(out / "a" / "subset"), out / "a" / "run", out / "b" / "run", out / "replay", cut), check=False).returncode
        replay_json = out / "replay" / "replay.json"
        if replay_json.is_file():
            report = json.loads(replay_json.read_text(encoding="utf-8"))
        if report is not None and [report["first"]["run_id"], report["second"]["run_id"]] != [f"{run_id}-a", f"{run_id}-b"]:
            report = None  # a report of another pair is not this pair's
    code = combine([code_a, code_b], replay_code)
    legs = [leg(out / "a"), leg(out / "b")]
    reset_done = all(item is not None and item.get("reset_done") is True for item in legs)
    counts = {item["selected"] for item in legs if item is not None and isinstance(item.get("selected"), int)}
    digests = {item.get("selection_digest") for item in legs if item is not None}
    selected = counts.pop() if len(counts) == 1 and len(digests) == 1 and all(item is not None for item in legs) else None
    result = record(name, run_id, code, report, reset_done=reset_done, selected=selected)
    out.mkdir(parents=True, exist_ok=True)
    (out / "replay-twice.json").write_bytes(pretty_bytes(result))
    print(result["headline"])
    return 0 if result["is_evidence"] else (code or 1)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
