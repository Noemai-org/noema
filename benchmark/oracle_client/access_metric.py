"""`noema_oracle_access_total`, owned by the side that guards the ground truth (OBS-04; A2154 item 1; SoT 38.3 and 49; REQ-OBS-001; INV-22).

The bench listener of mock-case refuses every identity but the runner's and logs each refusal; `counters.RefusalLog` reads that log. This counter covers the whole run, from the moment it is made to the moment
it is read, so an access between two cases counts too. It names a count and nothing it was refused. The core has no path to the ground truth and neither names nor counts this gate.

A run whose log cannot be read has no sample: a zero that nothing counted is not shown. A count that was read once is never lowered. The alert rules are data, `rules/noema-oracle-access.rules.yml`."""
from pathlib import Path

from .counters import CounterUnavailable, Mark, RefusalLog

METRIC = "noema_oracle_access_total"
FILE = "oracle-access.prom"  # in the run's output directory, Prometheus text format
HELP = "must be zero: runtime access to the ground-truth oracle"


class AccessCounter:
    def __init__(self, log: Path | None) -> None:
        self._log = RefusalLog(log) if log is not None else None
        self._start: Mark | None = None
        self._count = 0

    def collect(self) -> int | None:
        raise NotImplementedError

    def exposition(self) -> str:
        raise NotImplementedError

    def write(self, out: Path) -> Path:
        raise NotImplementedError
