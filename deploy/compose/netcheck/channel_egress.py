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
HOST = re.compile(r"(?=.{4,253}\Z)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}")
NOT_PUBLIC = {"internal", "local", "localhost", "arpa"}  # names that point inside the host or the stack


def _once(pairs):
    out = dict(pairs)
    if len(out) != len(pairs):
        raise ValueError("a member is given twice")
    return out


def allowed_hosts(path=HOSTS_FILE):
    """The hosts of the list, and what is wrong with it. One thing wrong and no host is allowed: a list is never used in part."""
    try:
        doc = json.loads(Path(path).read_text(encoding="utf-8"), object_pairs_hook=_once)
    except (OSError, ValueError, RecursionError) as error:
        return frozenset(), [f"the {NETWORK} host list cannot be read ({type(error).__name__}), so no host is allowed"]
    if not isinstance(doc, dict) or set(doc) != {"hosts"} or not isinstance(doc["hosts"], list):
        return frozenset(), [f'the {NETWORK} host list must be {{"hosts": [...]}} and nothing else, so no host is allowed']
    bad = [f"the {NETWORK} host list has an entry that is not a plain public host name: {h!r}" for h in doc["hosts"]
           if not isinstance(h, str) or not HOST.fullmatch(h) or h.rsplit(".", 1)[-1] in NOT_PUBLIC]
    if not bad and len(set(doc["hosts"])) != len(doc["hosts"]):
        bad.append(f"the {NETWORK} host list names a host twice")
    return (frozenset() if bad else frozenset(doc["hosts"])), bad


def permits(url, path=HOSTS_FILE):
    """Whether the list allows this URL: https, port 443, no user, and a host that is in the list letter for letter."""
    try:
        u = urlsplit(url)
        return u.scheme == "https" and u.port in (None, 443) and u.username is None and u.hostname in allowed_hosts(path)[0]
    except ValueError:
        return False


def problems(cfg, path=HOSTS_FILE):
    """Every way one resolved Compose configuration, or the list, breaks the rule."""
    hosts, bad = allowed_hosts(path)
    if hosts:
        bad.append(f"the {NETWORK} host list names {len(hosts)} host(s), but the network is closed and nothing here enforces a list: a host opens only after its connector's live test (A1900)")
    net = (cfg.get("networks") or {}).get(NETWORK)
    if not net and "core" not in cfg["services"]:
        return bad  # a profile of targets only: Compose leaves out a network that none of its services is on
    if not net or net.get("internal") is not True:
        bad.append(f"the network {NETWORK} must exist and be internal: true, so that nothing on it has a route out (A1877)")
    if net and set(net) - {"name", "internal", "ipam"}:
        bad.append(f"the network {NETWORK} sets {sorted(set(net) - {'name', 'internal', 'ipam'})}: a driver, an option or an external network could open it")
    on_it = {name for name, svc in cfg["services"].items() if NETWORK in (svc.get("networks") or {})}
    if "core" not in on_it or on_it - MEMBERS:
        bad.append(f"the network {NETWORK} has the members {sorted(on_it)}; the core is its only one (never the model, a target or a simulator; A1874)")
    # A service in the core's network namespace has every network of the core without being a member of any.
    for name, svc in sorted(cfg["services"].items()):
        if str(svc.get("network_mode") or "").startswith(("service:", "container:")):
            bad.append(f"{name} shares the network namespace of another container, so it could be on {NETWORK} without saying so")
    return bad
