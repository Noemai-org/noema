"""`noema_oracle_access_total`, owned by the side that guards the ground truth (OBS-04; A2154 item 1; SoT 38.3 and 49; REQ-OBS-001; INV-22).

The ledger target's bench listener refuses every identity but the runner's and logs each refusal; `counters.RefusalLog` reads that log. This counter covers the whole run, from the moment it is made to the moment
it is read, so an access between two cases counts too. It is a count and carries nothing of the request that was refused. The core has no path to the ground truth and neither names nor counts this gate.

A run whose log cannot be read has no sample: a zero that nothing counted is not shown. A count that was read once is never lowered. The alert rules are data, `rules/noema-oracle-access.rules.yml`."""
from pathlib import Path

from .counters import CounterUnavailable, Mark, RefusalLog

METRIC = "noema_oracle_access_total"
FILE = "oracle-access.prom"  # in the run's output directory, Prometheus text format
HELP = "must be zero: runtime access to the ground-truth oracle"
NO_SOURCE = "NO SOURCE: the guard's log could not be read, so an absent series is not a clean zero. "


class AccessCounter:
    def __init__(self, log: Path | None) -> None:
        self._log = RefusalLog(log) if log is not None else None
        self._start = self._mark()
        self._count = 0

    def _mark(self) -> Mark | None:
        try:
            return self._log.mark() if self._log is not None else None
        except CounterUnavailable:
            return None  # the log was not there when the run began: what it held before cannot be told apart later, so this run has no source

    def collect(self) -> int | None:
        """Counts what the log holds since the start and returns the count so far, or None when nothing was counted and the log cannot be read."""
        if self._log is None or self._start is None:
            return None
        try:
            self._count = max(self._count, self._log.since(self._start))
        except CounterUnavailable:
            return self._count or None
        return self._count

    def exposition(self) -> str:
        count = self.collect()
        head = f"# HELP {METRIC} {NO_SOURCE if count is None else ''}{HELP}\n# TYPE {METRIC} counter\n"
        return head if count is None else f"{head}{METRIC} {count}\n"

    def write(self, out: Path) -> Path:
        out.mkdir(parents=True, exist_ok=True)
        path = out / FILE
        path.write_text(self.exposition(), encoding="utf-8")
        return path
