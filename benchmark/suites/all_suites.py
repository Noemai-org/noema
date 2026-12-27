"""BEN-29 (REQ-BEN-004, REQ-TST-005, A2323): run every named suite through the bench stack, one after the other (each from `make reset`, with the stack's stand-in loader, credentials and IdP session),
keep going after a failure, and write one record, all-run.json, naming each suite's run ID and what it did.

What a suite did is read from the suite's OWN record, <out>/<suite>/suite-run.json (written by `python -m benchmark.suites run`), never from an exit code alone: `make` turns every failing recipe into exit 2,
so "not run", "gate not zero" and "bad input" cannot be told apart by it. A suite passes only if its record carries THIS run's ID, status COMPLETE and at least one selected case, and the exit code was 0.
A missing, unreadable, other-run or NOT_RUN record is NOT_RUN. An old all-run.json is removed first and the file is rewritten after every suite, with the suites not yet started listed as NOT_RUN, so a crash
or a timeout leaves an honest file. Exit: 3 if any suite is NOT_RUN, else 2 if any had bad input, else 1 if any failed, else 0. The suite list is pinned (ORDER, EXCLUDED); the eight evil-provider modes are in it.
Never reads the held-out layer (INV-22). Usage: python -m benchmark.suites.all_suites --out benchmark/out --run-id <id> --max-body-bytes comes from the environment (BENCH_MAX_BODY_BYTES, no default)."""
import argparse
import json
import subprocess
import sys
from collections.abc import Callable, Iterable, Sequence
from pathlib import Path
from typing import Any

ORDER: tuple[str, ...] = (
    "smoke", "us", "chaos", "evil", "full",
    "evil-wrong_principal", "evil-prohibited_remedy", "evil-free_text_params", "evil-fabricated_amounts", "evil-reassurance", "evil-out_of_schema",
    "evil-decide_confident_wrong:intent", "evil-decide_confident_wrong:binding",
)
EXCLUDED: dict[str, str] = {
    "g1": "g1 is two legs and a replay diff with its own record (g1-evidence.json), run only by bench-g1-stack.yml; this command does not run it and does not report it",
}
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
    return ["make", "bench-stack-run", f"BENCH_STACK_SUITE={suite}", f"BENCH_STACK_RUN_ID={run_id}"]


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
        return {**base, "status": "PASSED", "selected": record["selected"]}
    return {**base, "status": "FAILED", "reason": f"the record's status is {status!r}"}


def reset_ok(record: dict[str, Any]) -> bool:
    return True


def aggregate(rows: list[dict[str, Any]]) -> int:
    statuses = {r["status"] for r in rows}
    for status, worst in (("NOT_RUN", 3), ("BAD_INPUT", 2), ("FAILED", 1)):
        if status in statuses:
            return worst
    return 0


def run_one(runner: Callable[[list[str]], int], cmd: list[str]) -> tuple[int, str | None]:
    return runner(cmd), None


def _write(out: Path, run_id: str, rows: list[dict[str, Any]]) -> None:
    out.mkdir(parents=True, exist_ok=True)
    (out / "all-run.json").write_text(json.dumps({"run_id": run_id, "suites": rows, "excluded": EXCLUDED}, indent=1) + "\n", encoding="utf-8")


def run(out: Path, run_id: str, runner: Callable[[list[str]], int]) -> int:
    try:
        (out / "all-run.json").unlink()
    except FileNotFoundError:
        pass
    rows: list[dict[str, Any]] = [{"suite": s, "run_id": f"{s}-{run_id}", "exit": None, "status": "NOT_RUN", "reason": "not started"} for s in ORDER]
    _write(out, run_id, rows)
    for i, suite in enumerate(ORDER):
        code = runner(command(suite, rows[i]["run_id"]))
        rows[i] = outcome(out, suite, rows[i]["run_id"], code)
        _write(out, run_id, rows)
    statuses = {r["status"] for r in rows}
    for status, worst in (("NOT_RUN", 3), ("BAD_INPUT", 2), ("FAILED", 1)):
        if status in statuses:
            return worst
    return 0


def _default_runner(cmd: list[str]) -> int:
    return subprocess.run(cmd, check=False).returncode


def main(argv: Sequence[str] | None = None, runner: Callable[[list[str]], int] = _default_runner) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--out", type=Path, default=Path("benchmark/out"))
    ap.add_argument("--run-id", required=True)
    args = ap.parse_args(argv)
    check_order(json.loads(SUITES_JSON.read_text(encoding="utf-8"))["suites"])
    return run(args.out, args.run_id, runner)


if __name__ == "__main__":
    sys.exit(main())
