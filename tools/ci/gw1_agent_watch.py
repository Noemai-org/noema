"""UND-GW1, gw1-run-95: when do the host's own agents talk to their service? NOT EVIDENCE; the lease probe only.

A GitHub-hosted job dies ("the hosted runner lost communication") when the host clock is held on the SYNTHETIC date for long enough (probes 93 to 97, gw1-run-95 leg B). The runner's own
lease is kept by gw1_lease_keeper.sh; the other processes that hold connections out are the host agents (provjobd and hosted-compute-agent, probe 97). This watches them on the REAL clock, before
any span: every new outbound connection of an agent, and its journal, as seconds since the start, a process name, a remote port and masked text. It prints no address, no identifier and no value
longer than a short word: digits become N and long runs of letters and digits become <id>.

    sudo python3 -I tools/ci/gw1_agent_watch.py SECONDS
"""
import json
import re
import subprocess
import sys
import time
from collections.abc import Iterable

AGENTS = ("provjobd", "hosted-compute")  # ss prints the first 15 characters of a process name
SS = ["ss", "-tnpH", "state", "all"]
SAMPLE_S = 0.5


def mask(text: str) -> str:
    """Text that can be logged: a URL, an identifier and every number are cut."""
    text = re.sub(r"https?://\S+", "<url>", text)
    text = re.sub(r"[0-9A-Za-z_-]{16,}", "<id>", text)
    text = re.sub(r"[0-9a-fA-F-]{8,}", "<id>", text)
    text = re.sub(r"[0-9]+", "N", text)
    return text[:140]


def agent_of(line: str) -> str | None:
    """The agent that owns an `ss -tnpH` line, or None for any other process."""
    m = re.search(r'users:\(\("([^"]+)"', line)
    if m is None:
        return None
    return next((a for a in AGENTS if m.group(1).startswith(a)), None)


def connections(lines: Iterable[str]) -> set[tuple[str, str, str]]:
    """(agent, local port, remote port) of each agent socket with a remote end; the addresses are never kept."""
    out: set[tuple[str, str, str]] = set()
    for line in lines:
        agent = agent_of(line)
        cols = line.split()
        if agent is None or len(cols) < 5:
            continue
        local, remote = cols[3], cols[4]
        if remote.endswith(":*"):
            continue
        out.add((agent, local.rsplit(":", 1)[-1], remote.rsplit(":", 1)[-1]))
    return out


def gaps(times: list[int]) -> str:
    """The gaps between successive events, in whole seconds."""
    return " ".join(str(b - a) for a, b in zip(times, times[1:])) or "-"


def journal(unit: str, since_us: int) -> list[tuple[int, str]]:
    """(seconds since the start, masked message) of a unit's journal lines since the start, on the monotonic clock."""
    done = subprocess.run(["journalctl", "-u", unit, "-o", "json", "--no-pager"], capture_output=True, text=True, timeout=60, check=False)
    out: list[tuple[int, str]] = []
    for raw in done.stdout.splitlines():
        try:
            entry = json.loads(raw)
            at = int(entry["__MONOTONIC_TIMESTAMP"])
        except (ValueError, KeyError, TypeError):
            continue
        if at >= since_us:
            message = entry.get("MESSAGE")
            out.append(((at - since_us) // 1_000_000, mask(message if isinstance(message, str) else "")))
    return out


def units() -> list[str]:
    done = subprocess.run(["systemctl", "list-units", "--type=service", "--all", "--no-legend", "--plain"], capture_output=True, text=True, timeout=60, check=False)
    names = [line.split()[0] for line in done.stdout.splitlines() if line.split()]
    return [n for n in names if any(a.split("-")[0] in n for a in AGENTS)]


def main(argv: list[str]) -> int:
    if len(argv) != 1 or not argv[0].isdigit() or not 0 < int(argv[0]) <= 1200:
        print("usage: gw1_agent_watch.py SECONDS (1 to 1200)")
        return 2
    seconds = int(argv[0])
    start = time.monotonic()
    start_us = time.clock_gettime_ns(time.CLOCK_MONOTONIC) // 1000
    seen: set[tuple[str, str, str]] = set()
    first: dict[str, list[int]] = {a: [] for a in AGENTS}
    while time.monotonic() - start < seconds:
        lines = subprocess.run(SS, capture_output=True, text=True, timeout=30, check=False).stdout.splitlines()
        now = connections(lines)
        t = int(time.monotonic() - start)
        for agent, local, remote in sorted(now - seen):
            print(f"t={t} {agent} new connection, remote port {remote}")
            first[agent].append(t)
        seen |= now
        time.sleep(SAMPLE_S)
    for agent in AGENTS:
        print(f"{agent}: {len(first[agent])} new connections; gaps in seconds: {gaps(first[agent])}")
    for unit in units():
        entries = journal(unit, start_us)
        print(f"== journal of {unit}: {len(entries)} lines")
        for at, message in entries[:80]:
            print(f"t={at} {message}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
