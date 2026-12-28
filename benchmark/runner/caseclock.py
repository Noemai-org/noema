"""GW1 (A1668, noema#1516): each case's world starts at a fixed instant of the suite, the same in every leg, and the host's clock is moved forward to it before the case. SYNTHETIC.

Why: a case's targets are dated from the instant the case starts at (benchmark/fixtures/standin.py: the transaction's time and every evidence time are minutes before it), and the core
renders the transaction's time to the minute. Read from the host clock, that instant differs between the two legs of a run by however long each leg's earlier cases took, so a case
reached a few seconds either side of a minute renders a different minute (gw1-run-96, BEN-STATE-0952). A fixed instant alone would change what a case decides: the core measures
each evidence item's age and each pair's convergence window against its own clock (the reconcile's deadline is the earlier effective time plus the window), so a world dated
minutes before the core's now would read as stale or past its window. So the host is moved forward to the case's instant before the case (A1668 (a)): the world and the core's
clock agree as they always did, and both legs load the same world.

The instant is thirty seconds past a minute, so the few milliseconds between the move and the load never reach another minute. The instants are a slot apart, longer than any case
takes, and the move is forward only: an instant the host has already passed is an error of the case (CASE_CLOCK_PASSED), never a move back. No window, threshold, TTL, limit or
case expectation changes (AGENT-16, A1653).

The host moves the clock (tools/ci/gw1_lease_keeper.sh, which holds the clock lock): the runner writes `request` ("<ordinal> <instant>") in the shared directory and waits for
`ack` ("<ordinal> <instant> <verdict>"). The ordinal counts the worlds the run has loaded: each case, and each variant and envelope fill of a three-tenant case, loads its own
world and gets its own instant. Both legs run the same suite the same way, so the same world gets the same instant in each.
"""

import os
import time
from collections.abc import Callable
from datetime import datetime, timedelta
from pathlib import Path

from .faultplan import CLOCK_START

CASE_LEAD_S = 330  # the first case's instant: 5 min 30 s after the suite's start, past the stack's start-up in either leg, and half a minute past a minute
CASE_SLOT_S = 180  # between two worlds' instants: longer than any GW1 case run has taken (each about 40 s in gw1-run-96), a whole number of minutes so every instant stays mid-minute
ACK_WAIT_S = 30.0  # how long the host is given to answer; the keeper polls every 50 ms and waits at most 5 s for the clock lock
VERDICTS = ("PASSED", "NOT_IN_SPAN", "NOT_SET")


class CaseClockError(Exception):
    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code


def instant(ordinal: int, start: str = CLOCK_START) -> str:
    """The instant the case at this place in the suite starts at: the suite's fixed start plus the lead plus a slot per case before it, in the start's offset, to the second."""
    if ordinal < 0:
        raise ValueError("a case's place in the suite is never negative")
    return (datetime.fromisoformat(start) + timedelta(seconds=CASE_LEAD_S + ordinal * CASE_SLOT_S)).isoformat()


class HostCaseClock:
    """The runner's side of the handshake. `current` is the start the fixture loader dates the case's world from: the instant of the case last moved to, never the host clock."""

    def __init__(self, directory: Path, *, wait_s: float = ACK_WAIT_S, poll_s: float = 0.05, sleep: Callable[[float], None] = time.sleep,
                 monotonic: Callable[[], float] = time.monotonic) -> None:
        self._dir, self._wait_s, self._poll_s, self._sleep, self._monotonic = directory, wait_s, poll_s, sleep, monotonic
        self._next = 0
        self._current: str | None = None

    def current(self) -> str:
        if self._current is None:
            raise CaseClockError("CASE_CLOCK_NOT_MOVED", "no case's instant has been reached, so the case's world has no start")
        return self._current

    def move_to(self) -> str:
        """Asks the host to move its clock forward to the next world's instant and returns the instant once the host says it is there. A refused move still uses its ordinal."""
        self._current = None
        ordinal, self._next = self._next, self._next + 1
        at = instant(ordinal)
        asked = f"{ordinal} {at}"
        self._dir.mkdir(parents=True, exist_ok=True)
        (self._dir / "request.tmp").write_text(asked + "\n", encoding="utf-8")
        os.replace(self._dir / "request.tmp", self._dir / "request")
        end = self._monotonic() + self._wait_s
        while True:
            try:
                answer = (self._dir / "ack").read_text(encoding="utf-8").strip()
            except FileNotFoundError:
                answer = ""
            if answer.startswith(asked + " "):
                verdict = answer[len(asked) + 1:]
                if verdict == "MOVED":
                    self._current = at
                    return at
                code = f"CASE_CLOCK_{verdict}" if verdict in VERDICTS else "CASE_CLOCK_REFUSED"
                raise CaseClockError(code, f"the host did not move its clock to the case's instant ({verdict[:40]})")
            if self._monotonic() >= end:
                raise CaseClockError("CASE_CLOCK_UNANSWERED", f"the host did not answer within {self._wait_s:g} s")
            self._sleep(self._poll_s)
