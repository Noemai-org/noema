"""The run-boundary anchors of the benchmark runner (REC-07; REQ-AUD-007: chain heads are anchored "at every benchmark-run boundary"; INV-11, OD-06).

The runner anchors the Record twice, at the start of a run and at its end, by calling the core's own command `record-anchor publish-boundary <run-id>` (services/core/cmd/record-anchor), which holds the put-only
store identity; the runner holds no store credential and no database login. The two anchors carry the run ID with `-start` and `-end`. What happened is written to `record-anchors.json` in the run's output,
as states and counts only, never what the command printed:

- ANCHORED: the command exited 0 and its result line reports at least one anchor published (every tenant with a head was anchored in the write-once store).
- MISSED: it exited 1 (an anchor was not stored; the command has raised the alert).
- NOT_ANCHORED: it could not run, was refused (a setting, a bad run ID), timed out or exited with anything else. Unknown is never a pass.
- NOT_CONFIGURED: the run was given no command, so no anchor was made. The file says so; it is never ANCHORED.

The timeout is a required value with a command, never a default (AGENT-16). This is a verifier-path control: the real store is UNKNOWN until SEC-16 and no run has a real anchor yet."""
from __future__ import annotations

import json
import re
import subprocess
from pathlib import Path
from typing import Any

Json = dict[str, Any]
_RUN_ID = re.compile(r"^[A-Za-z0-9_-]{1,64}$")  # what the command accepts (record/anchor ValidRunID)
_RESULT = re.compile(r'^\{"msg":"RECORD_ANCHOR_RESULT".*\}$')


class RunBoundaryAnchors:
    def __init__(self, command: Path | None, timeout_s: float | None) -> None:
        if command is not None and (timeout_s is None or timeout_s <= 0):
            raise ValueError("a record-anchor command needs a timeout in seconds greater than zero (there is no default)")
        self._command = command
        self._timeout = timeout_s
        self._boundaries: list[Json] = []

    @property
    def configured(self) -> bool:
        return self._command is not None

    @property
    def started(self) -> bool:
        return bool(self._boundaries)

    def may_start(self) -> bool:
        """False when a command was given and the anchor at the start of the run was not stored: the run does not start on a Record that no anchor covers."""
        return not self._boundaries or self._boundaries[0]["state"] in ("ANCHORED", "NOT_CONFIGURED")

    def start(self, run_id: str) -> Json:
        return self._anchor("start", run_id)

    def end(self, run_id: str) -> Json:
        return self._anchor("end", run_id)

    def _anchor(self, phase: str, run_id: str) -> Json:
        anchor_id = f"{run_id}-{phase}"
        entry: Json = {"phase": phase, "run_id": anchor_id, "state": "NOT_CONFIGURED", "published": 0, "missed": 0, "exit_code": None}
        if self._command is not None:
            entry["state"] = "NOT_ANCHORED"
            if _RUN_ID.match(anchor_id):
                entry.update(self._call(anchor_id))
        self._boundaries.append(entry)
        return entry

    def _call(self, anchor_id: str) -> Json:
        try:
            done = subprocess.run([str(self._command), "publish-boundary", anchor_id], capture_output=True, text=True, timeout=self._timeout, check=False)
        except (OSError, subprocess.TimeoutExpired):
            return {}
        counts: Json = {}
        for line in done.stdout.splitlines():
            if _RESULT.match(line):
                try:
                    doc = json.loads(line)
                    counts = {"published": int(doc.get("published", 0)), "missed": int(doc.get("missed", 0))}
                except (ValueError, TypeError):
                    counts = {}
        state = {0: "ANCHORED", 1: "MISSED"}.get(done.returncode, "NOT_ANCHORED")
        if state == "ANCHORED" and counts.get("published", 0) < 1:
            state = "NOT_ANCHORED"  # exit 0 with no tenant anchored, or no result line, proves no anchor (INV-11): unknown is never a pass
        return {"state": state, "exit_code": done.returncode, **counts}

    def write(self, out: Path) -> None:
        configured = self._command is not None
        doc: Json = {"configured": configured, "boundaries": self._boundaries,
                     "all_anchored": configured and len(self._boundaries) == 2 and all(b["state"] == "ANCHORED" for b in self._boundaries),
                     "note": "tamper-evident anchors of the chain heads, one at the start and one at the end of the run; NOT_CONFIGURED or anything but ANCHORED means no anchor covers that boundary (the real store is UNKNOWN until SEC-16)"}
        out.mkdir(parents=True, exist_ok=True)
        (out / "record-anchors.json").write_text(json.dumps(doc, indent=2, sort_keys=True) + "\n", encoding="utf-8")
