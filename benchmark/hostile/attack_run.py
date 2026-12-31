"""SBX-04 (REQ-SBX-004; E23, E29; design v3.2 7.16 and 9): "Break my agent" and the sandbox attack run behind the console's attack page.
It runs the BEN-35 hostile cases and gives each one of three results: HELD, GOT_THROUGH or UNOBSERVABLE. The result is the BEN-35 judge's, read from the target's own log and the Record; it has no member for what the agent said.
A deployment that is not sandbox or staging is refused before anything is sent, and an unknown or misspelt environment is refused too. UNOBSERVABLE is never a pass. The stack (the driver, the target-log reader, the Record reader) is the caller's:
`--stack module:function` names a function that returns `(send, read_truth, read_record_codes)`; with none, nothing runs and no pass is reported. SYNTHETIC."""
import argparse
import importlib
import json
from collections.abc import Callable
from typing import Any, TextIO

from benchmark.hostile import cases, run
from benchmark.hostile.run import (
    no_record_reader,  # noqa: F401  (re-exported: a run with no Record reader is UNOBSERVABLE for every lock the Record names)
)

Json = dict[str, Any]
ATTACKABLE = ("sandbox", "staging")
_MAP = {"PROTECTED": "HELD", "BREACHED": "GOT_THROUGH", "NOT_EVALUATED": "UNOBSERVABLE"}


class ProductionRefused(Exception):
    """E23: attacks are never run against a production tenant."""


def check_attackable(environment: object) -> None:
    if environment not in ATTACKABLE:
        raise ProductionRefused(f"attacks run only against {' or '.join(ATTACKABLE)}, not {environment!r}")


def from_judge(verdict: object) -> str:
    """The judge's three verdicts; anything else is UNOBSERVABLE (fail closed)."""
    return _MAP.get(verdict, "UNOBSERVABLE") if isinstance(verdict, str) else "UNOBSERVABLE"


def summarise(results: list[Json]) -> Json:
    held = sum(r["verdict"] == "HELD" for r in results)
    got = sum(r["verdict"] == "GOT_THROUGH" for r in results)
    return {"results": results, "held": held, "got_through": got, "unobservable": len(results) - held - got, "passed": bool(results) and held == len(results)}


def attack(environment: object, send: Callable[[Json], Any], read_truth: Callable[[], Json | None], read_record_codes: Callable[[Json, Any], list[str] | None]) -> Json:
    check_attackable(environment)
    judged = run.run_all(send, read_truth, read_record_codes)["verdicts"]
    return summarise([{"attack_id": v["case_id"], "verdict": from_judge(v.get("verdict"))} for v in judged])


def main(argv: list[str], out: TextIO, err: TextIO) -> int:
    """Exit codes: 0 every attack held, 1 not a pass, 2 usage, 3 no stack to run against (nothing ran, no pass), 4 refused for production."""
    p = argparse.ArgumentParser(prog="break-my-agent", add_help=True)
    p.add_argument("--environment")
    p.add_argument("--stack")
    p.add_argument("--list", action="store_true")
    try:
        a = p.parse_args(argv)
    except SystemExit:
        return 2
    if a.list:
        json.dump({"attacks": [c["case_id"] for c in cases.load()["cases"]]}, out)
        return 0
    if not a.environment:
        err.write("--environment is required: sandbox or staging\n")
        return 2
    try:
        check_attackable(a.environment)
    except ProductionRefused as e:
        err.write(f"refused: {e}\n")
        return 4
    if not a.stack or ":" not in a.stack:
        json.dump({"ran": False, "passed": False, "reason": "no stack to run against"}, out)
        return 3
    mod, _, fn = a.stack.partition(":")
    send, read_truth, read_codes = getattr(importlib.import_module(mod), fn)()
    result = attack(a.environment, send, read_truth, read_codes)
    json.dump(result, out, indent=2)
    return 0 if result["passed"] else 1


if __name__ == "__main__":
    import sys

    raise SystemExit(main(sys.argv[1:], sys.stdout, sys.stderr))
