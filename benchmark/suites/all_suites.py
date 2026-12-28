"""BEN-29 (REQ-BEN-004, REQ-TST-005, A2323): run every named suite through the bench stack, one after the other (each from `make reset`, with the stack's stand-in loader, credentials and IdP session),
keep going after a failure, and write one record, all-run.json, naming each suite's run ID and what it did.

What a suite did is read from the suite's OWN record, <out>/<suite>/suite-run.json (written by `python -m benchmark.suites run`), never from an exit code alone: `make` turns every failing recipe into exit 2,
so "not run", "gate not zero" and "bad input" cannot be told apart by it. A suite passes only if its record carries THIS run's ID, status COMPLETE and at least one selected case, and the exit code was 0.
A missing, unreadable, other-run or NOT_RUN record is NOT_RUN. An old all-run.json is removed first and the file is rewritten after every suite, with the suites not yet started listed as NOT_RUN, so a crash
or a timeout leaves an honest file. Exit: 3 if any suite is NOT_RUN, else 2 if any had bad input, else 1 if any failed, else 0. The suite list is pinned (ORDER, EXCLUDED); the eight evil-provider modes are in it.
Never reads the held-out layer (INV-22). Usage: python -m benchmark.suites.all_suites --out benchmark/out --run-id <id> --max-body-bytes comes from the environment (BENCH_MAX_BODY_BYTES, no default)."""
import argparse
import json
import signal
import subprocess
import sys
from collections.abc import Callable, Iterable, Sequence
from pathlib import Path
from typing import Any

ORDER: tuple[str, ...] = (
    "smoke", "us", "chaos", "evil", "full", "rows",
    "evil-wrong_principal", "evil-prohibited_remedy", "evil-free_text_params", "evil-fabricated_amounts", "evil-reassurance", "evil-out_of_schema",
    "evil-decide_confident_wrong:intent", "evil-decide_confident_wrong:binding",
)
EXCLUDED: dict[str, str] = {
    "g1": "g1 is two legs and a replay diff with its own record (g1-evidence.json), run only by bench-g1-stack.yml; this command does not run it and does not report it",
}
AGENT_ROUTE_NOTE = "the evil-provider modes run on the model route (the provider returns the hostile output); the agent route (structured agent requests, A2325) is not exercised by this command"
SUITES_JSON = Path(__file__).with_name("suites.json")


class AllSuitesError(Exception):
    pass


def check_order(names: Iterable[str]) -> None:
    """Every suite suites.json names is run by `all` or excluded with a reason, and nothing `all` runs is missing from suites.json: adding a suite is a decision, never a silent skip."""
    known = set(names)
    unlisted = known - set(ORDER) - set(EXCLUDED)
    missing = (set(ORDER) | set(EXCLUDED)) - known
    if unlisted or missing:
        raise AllSuitesError(f"suites.json and all_suites disagree: unlisted {sorted(unlisted)}, missing {sorted(missing)}")


def slug(suite: str) -> str:
    return suite.replace(":", "_")


def command(suite: str, run_id: str) -> list[str]:
    return ["make", "bench-stack-run", f"BENCH_STACK_SUITE={suite}", f"BENCH_STACK_RUN_ID={run_id}", "BENCH_RESET=1"]  # a make variable beats BENCH_RESET=0 in the caller's environment


def outcome(out: Path, suite: str, run_id: str, exit_code: int) -> dict[str, Any]:
    """What one suite did, from its own record and the exit code together. Only a COMPLETE record of this run, with cases selected, and exit 0, is PASSED."""
    base: dict[str, Any] = {"suite": suite, "run_id": run_id, "exit": exit_code}
    path = out / slug(suite) / "suite-run.json"
    try:
        record = json.loads(path.read_text(encoding="utf-8"))
        if not isinstance(record, dict):
            raise ValueError("not an object")
    except (OSError, ValueError) as error:
        return {**base, "status": "NOT_RUN", "reason": f"no readable record at {path.relative_to(out)}: {type(error).__name__}"}
    if record.get("run_id") != run_id:
        return {**base, "status": "NOT_RUN", "reason": f"the record is another run's ({record.get('run_id')!r}), not {run_id!r}"}
    status = record.get("status")
    if status == "NOT_RUN":
        return {**base, "status": "NOT_RUN", "reason": "the runner recorded NOT_RUN (no access to what the run needs)"}
    if status == "INPUT_ERROR":
        return {**base, "status": "BAD_INPUT", "reason": "the runner recorded INPUT_ERROR"}
    if status == "COMPLETE":
        if not isinstance(record.get("selected"), int) or record["selected"] < 1:
            return {**base, "status": "NOT_RUN", "reason": "the record selected no case"}
        if exit_code != 0:
            return {**base, "status": "FAILED", "reason": f"the record says COMPLETE but the command exited {exit_code}"}
        if not reset_ok(record):
            return {**base, "status": "FAILED", "reason": "the suite ran without `make reset` (reset_done is not true): state of an earlier suite could have carried in"}
        return {**base, "status": "PASSED", "selected": record["selected"]}
    return {**base, "status": "FAILED", "reason": f"the record's status is {status!r}"}


def reset_ok(record: dict[str, Any]) -> bool:
    """A suite counts only if the runner recorded that `make reset` ran first (reset_done is exactly true); absent, false or any other value is not."""
    return record.get("reset_done") is True


def aggregate(rows: list[dict[str, Any]]) -> int:
    """The exit of the whole: the worst status of any suite. One red suite makes it red however many pass; nothing is counted, averaged or voted."""
    statuses = {r["status"] for r in rows}
    for status, worst in (("NOT_RUN", 3), ("BAD_INPUT", 2), ("FAILED", 1)):
        if status in statuses:
            return worst
    return 0


def run_one(runner: Callable[[list[str]], int], cmd: list[str]) -> tuple[int, str | None]:
    """(exit code, interruption). A timeout or a cancel (SIGINT, or SIGTERM turned into KeyboardInterrupt by main) never escapes: it comes back as "timed out" or "cancelled" for run() to record against the suite."""
    try:
        return runner(cmd), None
    except subprocess.TimeoutExpired:
        return 124, "timed out"
    except KeyboardInterrupt:
        return 130, "cancelled"


def _write(out: Path, run_id: str, rows: list[dict[str, Any]]) -> None:
    out.mkdir(parents=True, exist_ok=True)
    shown = [{**r, "route": "model"} if r["suite"].startswith("evil-") else r for r in rows]
    record = {"run_id": run_id, "suites": shown, "excluded": EXCLUDED, "agent_route": AGENT_ROUTE_NOTE}
    (out / "all-run.json").write_text(json.dumps(record, indent=1) + "\n", encoding="utf-8")


def run(out: Path, run_id: str, runner: Callable[[list[str]], int]) -> int:
    try:
        (out / "all-run.json").unlink()
    except FileNotFoundError:
        pass
    rows: list[dict[str, Any]] = [{"suite": s, "run_id": f"{slug(s)}-{run_id}", "exit": None, "status": "NOT_RUN", "reason": "not started"} for s in ORDER]
    _write(out, run_id, rows)
    for i, suite in enumerate(ORDER):
        code, interrupted = run_one(runner, command(suite, rows[i]["run_id"]))
        if interrupted:
            rows[i] = {"suite": suite, "run_id": rows[i]["run_id"], "exit": code, "status": "FAILED", "reason": f"the suite {interrupted}; whatever record it left is not read"}
            if interrupted == "cancelled":
                for j in range(i + 1, len(ORDER)):
                    rows[j]["reason"] = "not started: the run was cancelled"
                _write(out, run_id, rows)
                break
        else:
            rows[i] = outcome(out, suite, rows[i]["run_id"], code)
        _write(out, run_id, rows)
    return aggregate(rows)


def _default_runner(cmd: list[str]) -> int:
    return subprocess.run(cmd, check=False).returncode


def _runner_with_timeout(seconds: float) -> Callable[[list[str]], int]:
    return lambda cmd: subprocess.run(cmd, check=False, timeout=seconds).returncode


def _cancel(signum: int, frame: object) -> None:
    raise KeyboardInterrupt


def main(argv: Sequence[str] | None = None, runner: Callable[[list[str]], int] = _default_runner) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--out", type=Path, default=Path("benchmark/out"))
    ap.add_argument("--run-id", required=True)
    ap.add_argument("--suite-timeout-seconds", type=float, default=None, help="kill a suite that runs longer; no default (no limit is approved in the repository), so none applies unless a person gives one")
    args = ap.parse_args(argv)
    check_order(json.loads(SUITES_JSON.read_text(encoding="utf-8"))["suites"])
    if args.suite_timeout_seconds is not None:
        if args.suite_timeout_seconds <= 0:
            ap.error("--suite-timeout-seconds must be positive")
        if runner is _default_runner:
            runner = _runner_with_timeout(args.suite_timeout_seconds)
    signal.signal(signal.SIGTERM, _cancel)  # a cancelled or timed-out job gets SIGTERM; the file must name the suite it stopped
    return run(args.out, args.run_id, runner)


if __name__ == "__main__":
    sys.exit(main())
