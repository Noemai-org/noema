"""The netcheck rule of the `vellum` targets (ENV-23, ENV-24, ENV-25; A861, A862; INV-22, INV-29, INV-38). `problems(config)` reads a resolved Compose configuration (the shape of `docker compose config
--format json`); `load(dir)` gives the same shape from the two committed files, for the offline test."""
import re
import sys
from pathlib import Path
from typing import Any

TARGETS = {"mock-ledger": ("read", "write", "bench"), "mock-customer": ("read", "write", "bench"), "mock-switch": ("read", "bench"), "mock-destination": ("read", "bench"),
           "mock-record": ("read", "write", "bench")}
ONESHOTS = {name: ("mock-record-credentials" if name == "mock-record" else "vellum-credentials") for name in TARGETS}
FILES = ("services/vellum-bank.yml", "services/mock-record.yml", "services/vellum-proxy.yml")
SECRET_NAME = re.compile(r"(TOKEN|PASSWORD|CREDENTIAL|SECRET|DSN)(?!.*_FILE$)")


def _volume(v: Any) -> dict[str, Any]:
    if isinstance(v, dict):
        return v
    parts = str(v).split(":")
    return {"source": parts[0], "target": parts[1] if len(parts) > 1 else "", "read_only": parts[-1] == "ro"}


def _mounts(service: dict[str, Any]) -> list[dict[str, Any]]:
    return [_volume(v) for v in service.get("volumes") or []]


def _networks(service: dict[str, Any]) -> set[str]:
    return set(service.get("networks") or [])


def load(compose_dir: Path) -> dict[str, Any]:
    sys.path.insert(0, str(compose_dir.resolve().parents[1] / "tools" / "ci"))
    import yamlload

    services: dict[str, Any] = {}
    for name in FILES:
        path = compose_dir / name
        if path.is_file():
            services.update(yamlload.load(path.read_text(encoding="utf-8"), path.name)["services"])
    return {"services": services}


GOVERNED = ("mock-ledger", "mock-customer")  # the targets bench-ledger.yml binds the core to (EXE-16)


def problems(config: dict[str, Any], governed: bool = False) -> list[str]:
    """`governed`: the stack has bench-ledger.yml. The core may then hold, read-only, the read and write credentials of the two targets it is bound to, and one step copies their truth tokens for the runner; nothing else changes."""
    services: dict[str, Any] = config["services"]
    bad: list[str] = []
    for name in ("mock-ledger", "mock-customer", "mock-switch", "mock-destination", "mock-record"):  # each serves one tenant and stops at start without it
        key = name.replace("-", "_").upper() + "_TENANT_ID"
        if name in services and key not in (services[name].get("environment") or {}):
            bad.append(f"vellum: {name} needs {key}")
    anchor = services.get("vellum-anchor")
    if anchor is None:
        bad.append("vellum: vellum-anchor is missing")
    elif _networks(anchor) != {"bench_net"}:
        bad.append("vellum: vellum-anchor must be on bench_net and nothing else")
    for name in TARGETS:  # A934: the truth listener binds through the anchor and never names an address
        env = (services.get(name) or {}).get("environment") or {}
        key = name.replace("-", "_").upper()
        if env.get(key + "_BENCH_BIND_VIA") != "vellum-anchor":
            bad.append(f"vellum: {name} must set {key}_BENCH_BIND_VIA to vellum-anchor")
        if key + "_BENCH_ADDR" in env:
            bad.append(f"vellum: {name} sets {key}_BENCH_ADDR, which binds on every address")
    proxy = services.get("vellum-proxy")
    if proxy is None:
        bad.append("vellum: vellum-proxy is missing")
    else:  # A934: it fronts the targets, is reachable from the runtime network only through its data port, and holds none of their credentials
        if list(proxy.get("profiles") or []) != ["vellum"]:
            bad.append("vellum: vellum-proxy must be in the vellum profile and no other")
        if _networks(proxy) != {"tushe_net", "bench_net"}:
            bad.append("vellum: vellum-proxy must be on exactly ['bench_net', 'tushe_net']")
        if proxy.get("ports"):
            bad.append("vellum: vellum-proxy publishes a port")
        penv = proxy.get("environment") or {}
        if "HOSTILITY_PROXY_CONTROL_LISTEN" in penv or penv.get("HOSTILITY_PROXY_CONTROL_BIND_VIA") != "vellum-anchor":
            bad.append("vellum: the proxy's control API must bind through vellum-anchor, never to every address")
    owners: dict[str, set[str]] = {}  # credential volume -> the services that may mount it
    for name, kinds in TARGETS.items():
        under, db, oneshot = name.replace("-", "_"), name + "-db", ONESHOTS[name]
        for kind in kinds:
            owners[f"{under}_{kind}_credential"] = {name, oneshot} | ({"bench-runner"} if kind == "bench" else set())
            if governed and name in GOVERNED:
                owners[f"{under}_{kind}_credential"].add("ledger-runner-credentials" if kind == "bench" else "core")
        owners[f"{under}_db_credentials"] = {name, db, oneshot}
        for service, wanted in ((name, {"tushe_net", "bench_net"}), (db, {"bench_net"}), (oneshot, set())):
            if service not in services:
                bad.append(f"vellum: {service} is missing")
                continue
            s = services[service]
            if list(s.get("profiles") or []) != ["vellum"]:
                bad.append(f"vellum: {service} must be in the vellum profile and no other")
            if service == oneshot:
                if s.get("network_mode") != "none":
                    bad.append(f"vellum: {service} writes secrets and must have no network")
            elif _networks(s) != wanted:
                bad.append(f"vellum: {service} must be on exactly {sorted(wanted)}")
            if s.get("ports"):
                bad.append(f"vellum: {service} publishes a port")
            for key in (s.get("environment") or {}):
                if SECRET_NAME.search(str(key)):
                    bad.append(f"vellum: {service} takes a secret in the environment ({key}); only a file is allowed")
    writers = set(ONESHOTS.values())
    if governed:
        owners["gw1_runner_credentials"] = {"bench-runner", "ledger-runner-credentials"}
        if "bench_net" in _networks(services["core"]):
            bad.append("vellum: the core must not be on bench_net, the oracle side")
    for service, s in services.items():
        for m in _mounts(s):
            if str(m.get("source")) in {name.replace("-", "_") + "_runtime_credential" for name in TARGETS}:
                bad.append(f"vellum: {service} mounts {m['source']}: a read token and a write token are two volumes (A933)")
            allowed = owners.get(str(m.get("source")))
            if allowed is None:
                continue
            if service not in allowed:
                bad.append(f"vellum: {service} mounts {m['source']}")
            elif service not in writers and (service, m.get("source")) != ("ledger-runner-credentials", "gw1_runner_credentials") and not m.get("read_only"):
                bad.append(f"vellum: {service} mounts {m['source']} writable")
    return bad
