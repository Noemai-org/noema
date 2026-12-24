"""The rule of the `channel_egress` network (TRU-25; REQ-OPS-001, PERD section 65.1; A1874, A1877, A1900). Standard library only.

The network is for the core's handoff channels and it is CLOSED: it is Docker-internal, so it has no route out, and its host list (channel-egress/hosts.json) is empty. Docker cannot allow a route by
host name, so a listed host would be a promise nothing keeps: this rule refuses one until a person decides how the list is enforced (deploy/compose/README.md, "The channel network").
"""
import json
import re
from pathlib import Path
from urllib.parse import urlsplit

NETWORK = "channel_egress"
MEMBERS = {"core", "probe-core"}  # probe-core is the netcheck fixture that carries exactly the core's networks
HOSTS_FILE = Path(__file__).resolve().parent.parent / "channel-egress" / "hosts.json"
# A lower-case DNS name of two labels or more whose last label is letters: no wildcard, scheme, port, path, user, IP address in any notation, or single-label (container) name.
HOST = re.compile(r"(?=.{4,253}\Z)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}\Z")
NOT_PUBLIC = {"internal", "local", "localhost", "arpa"}  # names that point inside the host or the stack


def allowed_hosts(path=HOSTS_FILE):
    """Red: not built."""
    return frozenset(), []


def permits(url, path=HOSTS_FILE):
    """Red: not built."""
    return False


def problems(cfg, path=HOSTS_FILE):
    """Red: not built."""
    return []
