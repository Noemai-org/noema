"""The netcheck rule of the memory writer's overlay, bench-memory-recorder.yml (MEM-01, A2164; REQ-MEM-001, EC-X15, INV-12, INV-29, AGENT-16). `problems(config, profile)` reads a resolved Compose configuration
(the shape of `docker compose config --format json`); `load(dir)` gives the same shape from the committed overlay, for the offline test. `MUTANTS` are the ways it can be wrong; the offline test and profiles.py's
self-test use them. Who else may mount the login volume is profiles.py's own rule (DSN_VOLUME_READERS)."""
import sys
from collections.abc import Callable
from pathlib import Path
from typing import Any

from notices import DONE, Json, _env, _mount, _mounts, _of, _waits, _writable

OVERLAY, NAME = "bench-memory-recorder.yml", "memory-recorder"
PREFIX = "NOEMA_MEMORY_RECORDER_"
BINARY = "/usr/local/bin/memoryrecorder"
LOGINS, LOGINS_AT = "orchestrator_dsns", "/run/orchestrator-dsn"
PRIVATE_NET, RUNNER = "memory_writer_net", "bench-runner"
TENANT = "ten_alpha"  # the stack's default tenant, which profiles.py resolves the overlay with
# The numbers are SYNTHETIC BENCH VALUES (bench-memory-recorder.yml says where each comes from); a changed one is changed here too, on purpose (AGENT-16).
SETTINGS = {"NOEMA_MEMORY_RECORDER_LISTEN_ADDR": "0.0.0.0:8445", "NOEMA_MEMORY_RECORDER_DSN_FILE": f"{LOGINS_AT}/{TENANT}", "NOEMA_MEMORY_RECORDER_WRITE_TIMEOUT_MS": "5000",
            "NOEMA_MEMORY_RECORDER_HEADER_TIMEOUT_MS": "5000", "NOEMA_MEMORY_RECORDER_READ_TIMEOUT_MS": "5000", "NOEMA_MEMORY_RECORDER_MAX_BODY_BYTES": "1024"}
WAITS = {"trust-dsn-init": DONE, "tenants-provision": DONE, "postgres": "service_healthy"}
GRANTS = ("ports", "secrets", "configs", "network_mode", "cap_add", "devices", "privileged", "tmpfs", "env_file", "extra_hosts", "links", "command", "volumes_from")


def load(compose_dir: Path) -> Json:
    """The committed overlay, with the default of its one variable put in as Compose does."""
    sys.path.insert(0, str(compose_dir.resolve().parents[1] / "tools" / "ci"))
    import yamlload

    config: Json = yamlload.load((compose_dir / OVERLAY).read_text(encoding="utf-8").replace("${STANDIN_TENANT_ID:-ten_alpha}", TENANT), OVERLAY)
    return config


def present(config: Json) -> bool:
    return any(name == NAME or any(k.startswith(PREFIX) for k in _env(s)) or BINARY in str(s.get("entrypoint")) + str(s.get("command")) for name, s in config["services"].items())


def problems(config: Json, profile: str) -> list[str]:
    """Nothing for a stack without the writer. With it: this one service, in the bench profile only, with one login volume and nothing else."""
    if not present(config):
        return []
    if profile != "bench":
        return [f"{profile}: the memory writer is in this profile; {OVERLAY} is the bench profile's only (MEM-01)"]
    services: dict[str, Json] = config["services"]
    if NAME not in services:
        return [f"{profile}: another service runs the memory writer or holds its settings; only {NAME} does (MEM-01)"]
    svc, bad = services[NAME], []
    bad += [f"{profile}: {name} has a {PREFIX} setting or runs the memory writer; only {NAME} does" for name, s in services.items() if name != NAME and present({"services": {name: s}})]
    bad += [f"{profile}: {name} waits for {NAME}; no service of the product depends on it (EC-X15)" for name, s in services.items() if NAME in (s.get("depends_on") or {})]
    got = {k: str(v) for k, v in _env(svc).items()}
    if got != SETTINGS:
        bad.append(f"{profile}: {NAME} has the settings {got}, not {SETTINGS}: a number is changed in both places on purpose (AGENT-16)")
    mounts = [(v.get("type"), v.get("source"), v.get("target"), bool(v.get("read_only"))) for v in _mounts(svc)]
    if mounts != [("volume", LOGINS, LOGINS_AT, True)]:
        bad.append(f"{profile}: {NAME} mounts {mounts}; it must mount {LOGINS} once, read-only, at {LOGINS_AT}, and nothing else (INV-29)")
    if svc.get("image") != "noema-policy-publisher:dev" or (svc.get("build") or {}).get("target") != "bench-tools" or list(svc.get("entrypoint") or []) != [BINARY]:
        bad.append(f"{profile}: {NAME} must run {BINARY} from the bench-tools image; the core's image never holds it (A813)")
    held = [k for k in GRANTS if svc.get(k)]
    if held:
        bad.append(f"{profile}: {NAME} sets {held}; it needs none of them")
    if str(svc.get("user")) != "65532:65532" or not svc.get("read_only") or svc.get("cap_drop") != ["ALL"] or svc.get("security_opt") != ["no-new-privileges:true"] or svc.get("restart") != "no":
        bad.append(f"{profile}: {NAME} must run as 65532:65532 with a read-only root, no capability, no new privileges and no restart")
    if set(svc.get("networks") or []) != {PRIVATE_NET, "data_net"}:
        bad.append(f"{profile}: {NAME} must be on {PRIVATE_NET} (the runner asks it) and data_net (the database) and on no other network: the model and the UI must not reach it (INV-29)")
    members = {name for name, s in services.items() if PRIVATE_NET in (s.get("networks") or [])}
    if members != {NAME, RUNNER} or not ((config.get("networks") or {}).get(PRIVATE_NET) or {}).get("internal"):
        bad.append(f"{profile}: {PRIVATE_NET} has {sorted(members)}; it must be internal, with {NAME} and {RUNNER} only (INV-29)")
    if (svc.get("healthcheck") or {}).get("test") != ["CMD", BINARY, "-healthcheck"]:
        bad.append(f"{profile}: {NAME} must have its own health check, or the stack counts as up before it answers")
    bad += [f"{profile}: {NAME} must wait for {step} ({condition}), or it starts without its login or its tenant" for step, condition in WAITS.items() if not _waits(svc, step, condition)]
    return bad


def _it(change: Callable[[Json], Any]) -> Callable[[Json], Any]:
    return _of(NAME, change)


def _join(network: str) -> Callable[[Json], Any]:
    return _it(lambda s: s.update(networks={**dict.fromkeys(s["networks"]), network: None}))


MUTANTS: dict[str, Callable[[Json], Any]] = {
    **{f"it loses {name}": _it(lambda s, name=name: s["environment"].pop(name)) for name in SETTINGS},  # type: ignore[misc]
    **{f"it does not wait for {step}": _it(lambda s, step=step: s["depends_on"].pop(step)) for step in WAITS},  # type: ignore[misc]
    "its size bound changes": _it(lambda s: s["environment"].update(NOEMA_MEMORY_RECORDER_MAX_BODY_BYTES="65536")),
    "it writes for another tenant": _it(lambda s: s["environment"].update(NOEMA_MEMORY_RECORDER_DSN_FILE="/run/orchestrator-dsn/ten_other")),
    "it names one more setting": _it(lambda s: s["environment"].update(PGPASSWORD="x")),
    "it mounts its login writable": _it(_writable(LOGINS)),
    "it mounts Trust's logins": _it(_mount("trust_dsns", "/run/x")),
    "it mounts a grant key": _it(_mount("grant_keys", "/run/x")),
    "it loses its login": _it(lambda s: s.pop("volumes")),
    "it publishes a port": _it(lambda s: s.update(ports=[{"host_ip": "127.0.0.1", "published": "8445"}])),
    "it holds a Compose secret": _it(lambda s: s.update(secrets=[{"source": "noema_tenant_login_password"}])),
    "it runs the core's image": _it(lambda s: s.update(image="noema-core:dev")),
    "it builds another stage": _it(lambda s: s["build"].update(target="build")),
    "it runs another program": _it(lambda s: s.update(entrypoint=["/usr/local/bin/policypublish"])),
    "it runs as root": _it(lambda s: s.update(user="0:0")),
    "it can write its root": _it(lambda s: s.pop("read_only")),
    "it keeps its capabilities": _it(lambda s: s.pop("cap_drop")),
    "it gains a capability": _it(lambda s: s.update(cap_add=["DAC_OVERRIDE"])),
    "it may gain privileges": _it(lambda s: s.pop("security_opt")),
    "it restarts": _it(lambda s: s.update(restart="always")),
    "it has no health check": _it(lambda s: s.pop("healthcheck")),
    "it joins the oracle's network": _join("bench_net"),
    "it joins the network of the model and the UI": _join("edge_net"),
    "the model joins its network": lambda c: c["services"].setdefault("model", {}).update(networks={PRIVATE_NET: None}),
    "the runner leaves its network": lambda c: c["services"][RUNNER].update(networks={"bench_net": None, "edge_net": None}),
    "its network gets a route out": lambda c: c["networks"][PRIVATE_NET].pop("internal"),
    "it joins the targets' network": _join("tushe_net"),
    "it leaves the runner's network": _it(lambda s: s.update(networks={"data_net": None})),
    "the core waits for it": _of("core", lambda s: s.setdefault("depends_on", {}).update({NAME: {"condition": "service_healthy"}})),
    "the core has one of its settings": _of("core", lambda s: s.setdefault("environment", {}).update(NOEMA_MEMORY_RECORDER_LISTEN_ADDR="x")),
    "a second service runs it": _of("ops", lambda s: s.update(entrypoint=[BINARY])),
    "it goes by another name": lambda c: c["services"].update({"writer": c["services"].pop(NAME)}),
}
