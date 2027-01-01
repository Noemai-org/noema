"""SBX-04 (REQ-SBX-004; INV-29, E23, E29): the attack job. The core never runs the hostile agent: it leaves one request file in a shared directory and this run-to-completion job answers it, so no Python runs in the core and the core's credentials never reach the agent's keys.
Layout under --dir: `requests/<id>.json` (written by the core; a name starting with a dot is half written and is left alone), `results/<id>.json` (written here, atomically), `rejected/` (requests that do not match the contract; they get no answer, so the core times out and reports nothing).
A request holds exactly `request_id` (32 lower-case hex, the file's name), `deployment_id` and `environment`. A refused environment is answered with PRODUCTION_REFUSED before the stack is built. An answer on error holds no `results`, so none is a pass. SYNTHETIC."""
import argparse
import importlib
import json
import logging
import os
import re
import signal
import threading
from collections.abc import Callable
from pathlib import Path
from typing import Any

from benchmark.hostile import attack_run

Json = dict[str, Any]
Stack = tuple[Callable[[Json], Any], Callable[[], Json | None], Callable[[Json, Any], list[str] | None]]
ID = re.compile(r"^[0-9a-f]{32}$")
KEYS = {"request_id", "deployment_id", "environment"}
WORKSPACE_KEYS = KEYS | {"kind", "args"}
Handler = Callable[[Json], Json]


class NoStack(Exception):
    """The job has no stack to run against: nothing ran."""


def _write(path: Path, body: Json) -> None:
    tmp = path.with_name(f".tmp-{path.name}")
    tmp.write_text(json.dumps(body))
    os.replace(tmp, path)


def _valid(name: str, req: object) -> bool:
    if not (name.endswith(".json") and ID.match(name[:-5]) is not None and isinstance(req, dict) and set(req) in (KEYS, WORKSPACE_KEYS) and req["request_id"] == name[:-5]
            and isinstance(req["deployment_id"], str) and req["deployment_id"] != "" and isinstance(req["environment"], str)):
        return False
    return "kind" not in req or (isinstance(req["kind"], str) and req["kind"] != "" and isinstance(req["args"], dict))


def process_once(root: Path, stack_factory: Callable[[], Stack], workspace: Handler | None = None) -> int:
    """Answers every request in `requests/` once and returns how many it answered."""
    answered = 0
    (root / "rejected").mkdir(exist_ok=True)
    for f in sorted((root / "requests").iterdir()):
        if f.name.startswith(".") or not f.is_file():
            continue
        try:
            req = json.loads(f.read_text())
        except ValueError:
            req = None
        if not _valid(f.name, req):
            os.replace(f, root / "rejected" / f.name)
            continue
        out: Json = {"request_id": req["request_id"], "deployment_id": req["deployment_id"], "environment": req["environment"]}
        try:
            attack_run.check_attackable(req["environment"])
            if "kind" in req:
                if workspace is None:
                    raise NoStack()
                out.update({k: v for k, v in workspace(req).items() if k not in KEYS})  # the answer is for this request, whatever the handler says
            else:
                send, read_truth, read_codes = stack_factory()
                out.update(attack_run.attack(req["environment"], send, read_truth, read_codes))
        except attack_run.ProductionRefused:
            out["error"] = "PRODUCTION_REFUSED"
        except NoStack:
            out["error"] = "NO_STACK"
        except Exception:  # noqa: BLE001  the detail stays in the job's own log, never in the answer
            out["error"] = "RUNNER_FAILED"
        _write(root / "results" / f.name, out)
        f.unlink()
        answered += 1
    return answered


def serve(root: Path, stack_factory: Callable[[], Stack], interval_s: float, stop: threading.Event, wait: Callable[[float], bool] | None = None, workspace: Handler | None = None) -> None:
    """Answers what is there, waits, and answers again until told to stop. A pass that fails is logged (the type only, never the detail) and the job waits and tries again."""
    wait = wait or stop.wait
    while not stop.is_set():
        try:
            process_once(root, stack_factory, workspace)
        except Exception as e:  # noqa: BLE001  the job must outlive a bad pass; the answer files carry no detail
            logging.getLogger("attack_job").error("a pass failed: %s", type(e).__name__)
        if wait(interval_s):
            break


def main(argv: list[str]) -> int:
    """Exit codes: 0 done, 2 usage, 3 no stack (nothing ran). With --interval-ms the job stays up and answers again after each wait until it is stopped; the interval has no default."""
    p = argparse.ArgumentParser(prog="attack-job")
    p.add_argument("--dir")
    p.add_argument("--stack")
    p.add_argument("--interval-ms", type=int)
    p.add_argument("--workspace", help="module:function that returns the workspace handler (one request in, one answer out); without it a workspace request is answered NO_STACK")
    try:
        a = p.parse_args(argv)
    except SystemExit:
        return 2
    if not a.dir:
        return 2
    if not a.stack or ":" not in a.stack:
        return 3
    if a.interval_ms is not None and a.interval_ms <= 0:
        return 2
    mod, _, fn = a.stack.partition(":")
    factory = getattr(importlib.import_module(mod), fn)
    handler: Handler | None = None
    if a.workspace:
        wmod, _, wfn = a.workspace.partition(":")
        handler = getattr(importlib.import_module(wmod), wfn)()
    if a.interval_ms is None:
        process_once(Path(a.dir), factory, handler)
        return 0
    stop = threading.Event()
    signal.signal(signal.SIGTERM, lambda *_: stop.set())
    serve(Path(a.dir), factory, a.interval_ms / 1000, stop, None, handler)
    return 0


if __name__ == "__main__":
    import sys

    raise SystemExit(main(sys.argv[1:]))
