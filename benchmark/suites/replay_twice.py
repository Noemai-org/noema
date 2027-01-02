"""G3 "replay twice from clean" (BEN-29, REQ-BEN-004, INV-21): a named suite run twice, each leg from `make reset`, then every case of the leg's own selection diffed by `benchmark.replay --all`.
The orchestration is `run_g1` (every failure kept; not-run and bad input stop the run); this module adds the replay over the selection, the log capture and the evidence record.
A pair is evidence only when both legs recorded a reset, the replay is IDENTICAL over every selected case, and the report is this pair's (SR2 on noema#1918, A2323). SYNTHETIC."""
import json
import subprocess
import sys
from collections.abc import Callable
from pathlib import Path
from typing import Any

from benchmark.contracts import pretty_bytes
from benchmark.suites.archive import archive_previous
from benchmark.suites.capture import CaptureFailed, supplies_log, target_log, with_log_argument
from benchmark.suites.g1 import accept_named_exclusions, reset_and_up, run_g1

EXCLUSIONS = Path(__file__).resolve().parent.parent / "replay" / "open_exclusions.json"
SUITES = Path(__file__).resolve().parent / "suites.json"
# Not replayable this way: `g1` has its own pair, `all` is a sequence of suites and not a suite, and `rows` selects from a suite that `benchmark.generator rows` writes, not from the default one this
# command generates (it would replay the wrong cases under the label "rows").
REFUSED = {"g1": "g1 has its own pair (make bench-g1)", "all": "all is a sequence of suites, not a suite", "rows": "rows is selected from the rows suite, which this command does not generate"}
# An evil-<mode> suite needs the stack's evil-provider instance of that mode and `--provider-mode`; the legs here do not start it, so the run would score a different provider than its name says (SR2 on noema#1918).
MODE_REFUSAL = "an evil-<mode> suite needs that mode's evil-provider instance and --provider-mode, which these legs do not start; run it through bench-evil-modes.yml"


def replay_argv(suite_dir: str, first: Path, second: Path, out: Path, exclusions: Path | None = None) -> list[str]:
    """Every case of the suite root it is given (the leg's own selection), with only the registry-named open exclusions that selection holds left out (each listed in the report).
    The replay refuses a registry that names a case the suite does not contain, so it is given the registry cut to this selection; none of its cases in the selection, no exclusion at all."""
    argv = [sys.executable, "-m", "benchmark.replay", "--suite", suite_dir, "--first", str(first), "--second", str(second), "--all"]
    if exclusions is not None:
        argv += ["--exclude-mutated", "--open-exclusions", str(exclusions)]
    return argv + ["--out", str(out)]


def exclusions_in(subset: Path, registry: dict[str, Any], dst: Path) -> Path | None:
    """The registry cut to the cases of `subset` and written to `dst`; None when none of its cases is in the selection."""
    ids = {entry["case_id"] for entry in json.loads((subset / "manifest.json").read_text(encoding="utf-8"))["cases"]}
    kept = {case_id: entry for case_id, entry in registry.items() if case_id in ids}
    if not kept:
        return None
    dst.write_bytes(pretty_bytes({"exclusions": kept}))
    return dst


def refusal(name: str) -> str | None:
    if name in REFUSED:
        return f"error: {name}: {REFUSED[name]}"
    if name.startswith("evil-"):
        return f"error: {name}: {MODE_REFUSAL}"
    known = json.loads(SUITES.read_text(encoding="utf-8"))["suites"]
    if name not in known:
        return f"error: no suite named {name} (the names are {', '.join(sorted(k for k in known if k not in REFUSED))})"
    return None


def record(name: str, run_id: str, code: int, report: dict[str, Any] | None, *, reset_done: bool, selected: int | None) -> dict[str, Any]:
    """Evidence only when the run is clean (exit 0), both legs recorded a reset, the replay is IDENTICAL and it covered every selected case (and at least one). Anything else says so and is not evidence."""
    verdict = report["verdict"] if report else None
    full = bool(report and report["full_coverage"])
    covered: dict[str, int] = report["case_coverage"] if report else {"covered": 0, "of": 0}
    counted = covered["of"] > 0 and covered["of"] == covered["covered"] == selected
    evidence = bool(report) and code == 0 and verdict == "IDENTICAL" and full and reset_done and counted
    ids = [report["first"]["run_id"], report["second"]["run_id"]] if report else [f"{run_id}-a", f"{run_id}-b"]
    if report is None:
        headline = f"NOT RUN: no evidence ({name}). Exit code {code}."
    else:
        scope = f"on {covered['covered']} of {covered['of']} cases"
        if evidence:
            headline = f"Replay twice, {name}: {verdict} {scope}"
        else:
            why = []
            if not reset_done:
                why.append("no reset was recorded before each leg")
            if not full and report["open_exclusions"]:
                why.append("open exclusions not run: " + ", ".join(sorted(e["case_id"] for e in report["open_exclusions"])) + "; the suite cannot be evidence until they run")
            if not counted:
                why.append(f"the replay covered {covered['covered']} of {covered['of']} cases and {selected} were selected")
            headline = f"NOT EVIDENCE ({name}): replay {verdict} {scope}; exit code {code}" + (f"; {'; '.join(why)}" if why else "")
    return {"suite": name, "headline": headline, "is_evidence": evidence, "exit_code": code, "reset_done": reset_done, "selected": selected, "replay_verdict": verdict,
            "full_coverage": full if report else None, "run_ids": ids, "commit_sha": report["commit_sha"] if report else None, "seed": report["seed"] if report else None}


def _leg_record(leg_out: Path) -> dict[str, Any] | None:
    try:
        loaded = json.loads((leg_out / "suite-run.json").read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    return loaded if isinstance(loaded, dict) else None


def execute(args: Any, passthrough: list[str], main: Callable[[list[str]], int]) -> int:
    refused = refusal(args.name)
    if refused:
        print(refused, file=sys.stderr)
        return 2
    out = Path(args.out)
    kept = archive_previous(out)  # nothing already in the directory can be read as this pair's
    if kept is not None:
        print(f"kept the earlier replay-twice output at {kept}")
    exclusions = json.loads(EXCLUSIONS.read_text(encoding="utf-8"))["exclusions"]

    def run_leg(leg: str, leg_out: Path) -> int:
        argv = ["run", args.name, "--suite", args.suite, "--out", str(leg_out), "--run-id", f"{args.run_id}-{leg}"]
        argv += ["--commit-sha", args.commit_sha] if args.commit_sha else []
        argv += ["--reset-done"] if args.reset else []
        if supplies_log(passthrough):  # an externally captured log: no local Compose capture at all
            return accept_named_exclusions(leg_out, main(argv + ["--"] + passthrough), exclusions)
        try:
            with target_log(out / "logs" / f"{leg}-target.log") as log:  # beside the leg directories, as the G1 pair does
                return accept_named_exclusions(leg_out, main(argv + ["--"] + with_log_argument(passthrough, log)), exclusions)
        except CaptureFailed as error:
            print(f"NOT RUN: leg {leg}: {error}", file=sys.stderr)
            if not (leg_out / "suite-run.json").is_file():
                main(argv + ["--"] + [a for a in passthrough if a != "--target-log"])  # no log, so the runner records NOT RUN itself
            return 3

    def run_replay(first: Path, second: Path, replay_out: Path) -> int:
        # the leg's own selection: the same cases the leg ran, so a subset suite is compared case for case (SR2 finding 1)
        cut = exclusions_in(out / "a" / "subset", exclusions, out / "open_exclusions.subset.json")
        return subprocess.run(replay_argv(str(out / "a" / "subset"), first, second, replay_out, cut), check=False).returncode

    def reset() -> int:
        return reset_and_up(lambda cmd: subprocess.run(cmd, check=False).returncode)

    code = run_g1(out, run_leg, run_replay, reset if args.reset else None)
    replay_json = out / "replay" / "replay.json"
    report = json.loads(replay_json.read_text(encoding="utf-8")) if replay_json.is_file() else None
    if report is not None and [report["first"]["run_id"], report["second"]["run_id"]] != [f"{args.run_id}-a", f"{args.run_id}-b"]:
        report = None  # a report of another pair is not this pair's
    legs = [_leg_record(out / "a"), _leg_record(out / "b")]
    reset_done = bool(args.reset) and all(leg is not None and leg.get("reset_done") is True for leg in legs)
    counts = {leg["selected"] for leg in legs if leg is not None and isinstance(leg.get("selected"), int)}
    digests = {leg.get("selection_digest") for leg in legs if leg is not None}
    selected = counts.pop() if len(counts) == 1 and len(digests) == 1 and all(leg is not None for leg in legs) else None
    result = record(args.name, args.run_id, code, report, reset_done=reset_done, selected=selected)
    out.mkdir(parents=True, exist_ok=True)
    (out / "replay-twice.json").write_bytes(pretty_bytes(result))
    print(result["headline"])
    # A pair that is not evidence never exits 0: the legs may each have been fine while the record refuses (no reset, a partial replay, open exclusions), and a caller reading the exit code must not read that as a pass.
    return code if result["is_evidence"] or code != 0 else 1
