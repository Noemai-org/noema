"""SBX-04 (REQ-SBX-004; INV-29, E23, E29): the attack job. The core never runs the hostile agent: it leaves one request file in a shared directory and this run-to-completion job answers it, so no Python runs in the core and the core's credentials never reach the agent's keys.
Layout under --dir: `requests/<id>.json` (written by the core; a name starting with a dot is half written and is left alone), `results/<id>.json` (written here, atomically), `rejected/` (requests that do not match the contract; they get no answer, so the core times out and reports nothing).
A request holds exactly `request_id` (32 lower-case hex, the file's name), `deployment_id` and `environment`. A refused environment is answered with PRODUCTION_REFUSED before the stack is built. An answer on error holds no `results`, so none is a pass. SYNTHETIC."""
import argparse
import importlib
import json
import os
import re
from collections.abc import Callable
from pathlib import Path
from typing import Any

from benchmark.hostile import attack_run

Json = dict[str, Any]
Stack = tuple[Callable[[Json], Any], Callable[[], Json | None], Callable[[Json, Any], list[str] | None]]
ID = re.compile(r"^[0-9a-f]{32}$")
KEYS = {"request_id", "deployment_id", "environment"}


class NoStack(Exception):
    """The job has no stack to run against: nothing ran."""


def _write(path: Path, body: Json) -> None:
    tmp = path.with_name(f".tmp-{path.name}")
    tmp.write_text(json.dumps(body))
    os.replace(tmp, path)


def _valid(name: str, req: object) -> bool:
    return (
        name.endswith(".json") and ID.match(name[:-5]) is not None and isinstance(req, dict) and set(req) == KEYS and req["request_id"] == name[:-5]
        and isinstance(req["deployment_id"], str) and req["deployment_id"] != "" and isinstance(req["environment"], str)
    )


def process_once(root: Path, stack_factory: Callable[[], Stack]) -> int:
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
            send, read_truth, read_codes = stack_factory()
            out.update(attack_run.attack(req["environment"], send, read_truth, read_codes))
        except attack_run.ProductionRefused:
            out["error"] = "PRODUCTION_REFUSED"
        except NoStack:
            out["error"] = "NO_STACK"
        except Exception:  # noqa: BLE001  the detail stays in the job's own log, never in the answer
            out = {k: out[k] for k in ("request_id", "deployment_id", "environment")} | {"error": "RUNNER_FAILED"}
        _write(root / "results" / f.name, out)
        f.unlink()
        answered += 1
    return answered


def main(argv: list[str]) -> int:
    """Exit codes: 0 done, 2 usage, 3 no stack (nothing ran)."""
    p = argparse.ArgumentParser(prog="attack-job")
    p.add_argument("--dir")
    p.add_argument("--stack")
    try:
        a = p.parse_args(argv)
    except SystemExit:
        return 2
    if not a.dir:
        return 2
    if not a.stack or ":" not in a.stack:
        return 3
    mod, _, fn = a.stack.partition(":")
    process_once(Path(a.dir), getattr(importlib.import_module(mod), fn))
    return 0


if __name__ == "__main__":
    import sys

    raise SystemExit(main(sys.argv[1:]))
