"""A1648: what a run leaves behind when it hangs. One line before and one after each case (the file and stdout), and the stack of every thread dumped to a captured log at a fixed interval,
so a cancelled job still shows which case it was in and where it stood. No value of a case is written: the case id, the phase and the status only."""
import faulthandler
import json
from contextlib import contextmanager
from pathlib import Path
from typing import Iterator


class Progress:
    def __init__(self, path: Path) -> None:
        self.path = path
        path.parent.mkdir(parents=True, exist_ok=True)

    def start(self, case_id: str) -> None:
        self._line({"phase": "START", "case_id": case_id})

    def end(self, case_id: str, status: str) -> None:
        self._line({"phase": "END", "case_id": case_id, "status": status})

    def _line(self, entry: dict[str, str]) -> None:
        text = json.dumps(entry, sort_keys=True)
        with self.path.open("a", encoding="utf-8") as f:
            f.write(text + "\n")
            f.flush()
        print(f"progress {entry['phase']} {entry['case_id']}" + (f" {entry['status']}" if "status" in entry else ""), flush=True)


@contextmanager
def dump_tracebacks_every(seconds: float, path: Path) -> Iterator[None]:
    """Every `seconds` the traceback of every thread is written to `path` (faulthandler; it works while the process is stuck in a call)."""
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("a", encoding="utf-8") as f:
        faulthandler.dump_traceback_later(seconds, repeat=True, file=f)
        try:
            yield
        finally:
            faulthandler.cancel_dump_traceback_later()
