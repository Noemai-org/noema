"""The GW1 run's clock moves, made exactly (SYNTHETIC; A1248; noema#1516).

The stack runs only on the synthetic clock, and at every pause of the stack (a step boundary, or a pause of the lease keeper,
tools/ci/gw1_lease_keeper.sh) the host clock goes to real time and back. On its way back the synthetic clock must be exactly
where the stack's own monotonic clock says it is: the wall time at the pause plus the monotonic time since. A clock that comes
back even a millisecond short breaks every wait that compares the wall clock with a deadline after a monotonic sleep: the
core's verifier waits out a settle window on a monotonic timer and then reads the wall clock again (outcome/verifier), so a
clock set short by the latency of `sudo date -s` and the 10 ms grain of /proc/uptime left six writes of gw1-run-93 with
their settle window still open after the wait. Reading both clocks and setting the wall clock in this one process, in
nanoseconds, keeps the error to the time between two system calls.

  python3 -I gw1_clock.py now                   print "<wall> <monotonic>", read back to back, in seconds with nine decimals
  python3 -I gw1_clock.py mono                  print the monotonic clock
  sudo python3 -I gw1_clock.py set-from W M     set the wall clock to W + (monotonic now - M), and print "@<what was set>"
  sudo python3 -I gw1_clock.py forward-to T     A1668 (a): set the wall clock to the instant T (ISO 8601, whole seconds, with an offset) and print "@<what was set>"; an
                                                instant already passed is refused with exit 3 and "PASSED": the clock never goes back
  python3 -I gw1_clock.py until T               print the whole seconds from now to the instant T (negative once it has passed)
  python3 -I gw1_clock.py case-instant S N      print case N's instant in a suite that starts at S: S + 330 s + N x 180 s, the runner's own
                                                formula (benchmark/runner/caseclock.py), so the keeper moves the clock only to the instant
                                                the ordinal gives (SR's follow-up on noema#1516, A1673)

GW1_CLOCK_DRY=1 computes and prints without setting (the tests; the run never sets it).
"""

import os
import re
import sys
import time
from datetime import datetime, timedelta

NS = 1_000_000_000
CASE_LEAD_S = 330  # benchmark/runner/caseclock.py CASE_LEAD_S; a test holds the two equal
CASE_SLOT_S = 180  # benchmark/runner/caseclock.py CASE_SLOT_S; a test holds the two equal
CASE_MAX = 9999  # far above any suite's worlds (17 in GW1); a larger ordinal is a malformed request


def parse_ns(text: str) -> int:
    """A time in seconds as "<whole>[.<fraction>]" (no sign, at most nine decimals) in whole nanoseconds, with no float on the way."""
    whole, _, frac = text.partition(".")
    if not whole.isdigit() or (frac and (not frac.isdigit() or len(frac) > 9)):
        raise ValueError("a time must be <whole seconds>[.<up to nine decimals>]")
    return int(whole) * NS + int(frac.ljust(9, "0") or "0")


def show_ns(ns: int) -> str:
    return f"{ns // NS}.{ns % NS:09d}"


def target_ns(wall_ns: int, mono_ns: int, mono_now_ns: int) -> int:
    """The wall time the stack is at: the wall time at the pause plus the monotonic time since. A monotonic reading that went back is refused."""
    if mono_now_ns < mono_ns:
        raise ValueError("the monotonic clock went back")
    return wall_ns + (mono_now_ns - mono_ns)


def instant_ns(text: str) -> int:
    """An instant as "YYYY-MM-DDTHH:MM:SS+HH:MM" (whole seconds, an explicit offset) in nanoseconds since the epoch."""
    if not re.fullmatch(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}[+-]\d{2}:\d{2}", text):
        raise ValueError("an instant is YYYY-MM-DDTHH:MM:SS with an offset, in whole seconds")
    return int(datetime.fromisoformat(text).timestamp()) * NS


def main(argv: list[str]) -> int:
    cmd = argv[1] if len(argv) > 1 else ""
    if cmd == "now" and len(argv) == 2:
        mono = time.clock_gettime_ns(time.CLOCK_MONOTONIC)
        wall = time.clock_gettime_ns(time.CLOCK_REALTIME)
        sys.stdout.write(f"{show_ns(wall)} {show_ns(mono)}\n")
        return 0
    if cmd == "mono" and len(argv) == 2:
        sys.stdout.write(show_ns(time.clock_gettime_ns(time.CLOCK_MONOTONIC)) + "\n")
        return 0
    if cmd == "set-from" and len(argv) == 4:
        try:
            wall, mono = parse_ns(argv[2]), parse_ns(argv[3])
            t = target_ns(wall, mono, time.clock_gettime_ns(time.CLOCK_MONOTONIC))
        except ValueError as e:
            sys.stderr.write(f"gw1_clock: {e}\n")
            return 2
        if os.environ.get("GW1_CLOCK_DRY") != "1":
            time.clock_settime_ns(time.CLOCK_REALTIME, t)
        sys.stdout.write(f"@{show_ns(t)}\n")
        return 0
    if cmd in ("forward-to", "until") and len(argv) == 3:
        try:
            at = instant_ns(argv[2])
        except ValueError as e:
            sys.stderr.write(f"gw1_clock: {e}\n")
            return 2
        now = time.clock_gettime_ns(time.CLOCK_REALTIME)
        if cmd == "until":
            sys.stdout.write(f"{(at - now) // NS}\n")
            return 0
        if now >= at:
            sys.stdout.write("PASSED\n")
            return 3
        if os.environ.get("GW1_CLOCK_DRY") != "1":
            time.clock_settime_ns(time.CLOCK_REALTIME, at)
        sys.stdout.write(f"@{show_ns(at)}\n")
        return 0
    if cmd == "case-instant" and len(argv) == 4:
        start, ordinal = argv[2], argv[3]
        try:
            instant_ns(start)
        except ValueError as e:
            sys.stderr.write(f"gw1_clock: {e}\n")
            return 2
        if not re.fullmatch(r"\d{1,4}", ordinal) or int(ordinal) > CASE_MAX:
            sys.stderr.write("gw1_clock: a case's ordinal is a whole number from 0\n")
            return 2
        case_at = datetime.fromisoformat(start) + timedelta(seconds=CASE_LEAD_S + int(ordinal) * CASE_SLOT_S)
        sys.stdout.write(case_at.isoformat() + "\n")
        return 0
    sys.stderr.write("usage: gw1_clock.py now | mono | set-from WALL MONO | forward-to INSTANT | until INSTANT | case-instant START N\n")
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv))
