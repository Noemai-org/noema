"""A2399 (29 Dec 2026): count the refused proposals of one principal for one target in sliding 60 s windows and report the maximum.

The first run of the bench limits (agent-ingress/edge-limits.bench.json) must do this; if the maximum is above 5, `target_denials` goes back to the Founder (the proposal
of `docs/design/agent-edge-limits-bench-proposal.md`, section 5). The input is one JSON object per line, prepared by the operator from the Record of the run:
`principal_id`, `target_ref`, `at` (RFC 3339 with a time zone) and `refused` (true for a received proposal that has a refusal, or none yet, as the limit counts it). This
file reads no oracle document and no held-out material (INV-22) and holds no limit value of its own, other than the 5 the ruling names as the point to stop at.

Exit 0: the maximum is at most 5. 3: above 5, stop and report. 2: unusable input. A row without a time zone or a field is refused, never guessed. An event at exactly the
window's length back is outside the window, as in the journal (`proposalgateway.Limits.denialSince`)."""
import json
import sys
from collections import defaultdict
from dataclasses import dataclass
from datetime import datetime, timedelta
from typing import Callable, Iterable, Mapping, Sequence

STOP_ABOVE = 5  # A2399: "if the maximum is above 5, target_denials goes back to you"
WINDOW_S = 60


class BadRow(ValueError):
    """A row the counter cannot read."""


@dataclass(frozen=True)
class Maximum:
    count: int
    principal_id: str | None
    target_ref: str | None


def _read(row: Mapping[str, object]) -> tuple[str, str, datetime, bool]:
    try:
        p, t, at, refused = row["principal_id"], row["target_ref"], row["at"], row["refused"]
    except KeyError as e:
        raise BadRow(f"a row has no {e.args[0]}") from None
    if not isinstance(p, str) or not isinstance(t, str) or not isinstance(refused, bool) or not isinstance(at, str):
        raise BadRow("a row has a member of the wrong type")
    when = datetime.fromisoformat(at)
    if when.tzinfo is None:
        raise BadRow("a row's time has no time zone")
    return p, t, when, refused


def max_in_window(rows: Iterable[Mapping[str, object]], window_s: int = WINDOW_S) -> Maximum:
    """The most refusals of one principal for one target inside any window of window_s seconds, and where it was."""
    by_key: dict[tuple[str, str], list[datetime]] = defaultdict(list)
    for r in rows:
        p, t, when, refused = _read(r)
        if refused:
            by_key[(p, t)].append(when)
    best = Maximum(0, None, None)
    span = timedelta(seconds=window_s)
    for (p, t), times in by_key.items():
        times.sort()
        lo = 0
        for hi, end in enumerate(times):
            while times[lo] <= end - span:  # at or before the start is outside the window
                lo += 1
            if hi - lo + 1 > best.count:
                best = Maximum(hi - lo + 1, p, t)
    return best


def main(argv: Sequence[str], out: Callable[[str], None] = print) -> int:
    if len(argv) != 1:
        out("usage: denial_windows ROWS.ndjson")
        return 2
    try:
        with open(argv[0], encoding="utf-8") as f:
            rows = [json.loads(line) for line in f if line.strip()]
        best = max_in_window(rows)
    except (OSError, ValueError) as e:  # json.JSONDecodeError and BadRow are ValueErrors
        out(f"unusable input: {e}")
        return 2
    out(f"refused proposals per principal per target in {WINDOW_S} s: maximum {best.count}" + (f" (principal {best.principal_id}, target {best.target_ref})" if best.principal_id else ""))
    if best.count > STOP_ABOVE:
        out(f"STOP: the maximum {best.count} is above {STOP_ABOVE}; target_denials goes back to the Founder (A2399)")
        return 3
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
