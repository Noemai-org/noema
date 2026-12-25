"""The netcheck rule of the notices overlay, bench-notices.yml (BEN-12; REQ-API-008, REQ-ENV-009, INV-12, INV-29, AGENT-16). `problems(config, profile)` reads a resolved Compose configuration (the shape of
`docker compose config --format json`); `load(dir)` gives the same shape from the committed overlay, for the offline test. `MUTANTS` are the ways it can be wrong; the offline test and profiles.py's self-test use them."""
import re
import sys
from collections.abc import Callable
from pathlib import Path
from typing import Any

Json = dict[str, Any]
OVERLAY = "bench-notices.yml"
INIT, SERVICES = "notice-token-init", {"notice-token-init"}
TOKEN_VOLUME, SECRET_VOLUME = "notice_token", "webhook_relay_credentials"
PREFIX = "NOEMA_NOTICE_"
# What the core is told. The numbers are SYNTHETIC BENCH VALUES (bench-notices.yml says why each); a changed one is changed here too, on purpose (AGENT-16).
SETTINGS = {"NOEMA_NOTICE_RELAY_URL": "http://webhook-relay:8090", "NOEMA_NOTICE_RELAY_TOKEN_FILE": "/run/notice-token/pull_token", "NOEMA_NOTICE_SOURCES_FILE": "/run/notice-sources.json",
            "NOEMA_NOTICE_TIMEOUT_MS": "2000", "NOEMA_NOTICE_POLL_MS": "2000", "NOEMA_NOTICE_PAGE": "20", "NOEMA_NOTICE_MAX_BYTES": "2097152"}
COMMAND = ["init-pull-token", "-secret=/run/webhook-relay/signing_secret", "-file=/out/pull_token", "-uid=65532"]
DONE = "service_completed_successfully"


def _volume(v: Any) -> Json:
    if isinstance(v, dict):
        return v
    parts = str(v).split(":")
    return {"type": "bind" if parts[0][:1] in ("/", ".") else "volume", "source": parts[0], "target": parts[1] if len(parts) > 1 else "", "read_only": parts[-1] == "ro"}


def _mounts(service: Json) -> list[Json]:
    return [_volume(v) for v in service.get("volumes") or []]


def _env(service: Json) -> Json:
    env = service.get("environment") or {}
    return env if isinstance(env, dict) else dict(str(e).partition("=")[::2] for e in env)


def _waits(service: Json, name: str, condition: str) -> bool:
    on = service.get("depends_on") or {}
    return isinstance(on, dict) and (on.get(name) or {}).get("condition") == condition


def load(compose_dir: Path) -> Json:
    sys.path.insert(0, str(compose_dir.resolve().parents[1] / "tools" / "ci"))
    import yamlload

    config: Json = yamlload.load((compose_dir / OVERLAY).read_text(encoding="utf-8"), OVERLAY)
    return config


def present(config: Json) -> bool:
    return INIT in config["services"] or any(k.startswith(PREFIX) for s in config["services"].values() for k in _env(s))


def problems(config: Json, profile: str) -> list[str]:
    """Nothing for a stack without the overlay. With it: all of it, in the bench profile only, and the token and the secret with nobody else."""
    services: dict[str, Json] = config["services"]
    if not present(config):
        return [f"{profile}: {name} mounts the core's relay token without the overlay that writes it" for name, s in services.items() if any(v.get("source") == TOKEN_VOLUME for v in _mounts(s))]
    if profile != "bench":
        return [f"{profile}: the core pulls notices, or has a part of it; {OVERLAY} is the bench profile's only (BEN-12)"]
    bad = [f"{profile}: {name} has a {PREFIX} setting; only the core does" for name, s in services.items() if name != "core" and any(k.startswith(PREFIX) for k in _env(s))]
    bad += [f"{profile}: {name} mounts the core's relay token; only the core and {INIT} do (INV-29)" for name, s in services.items() if name not in ("core", INIT) and any(v.get("source") == TOKEN_VOLUME for v in _mounts(s))]
    return bad + _core(services.get("core") or {}, profile) + _init(services.get(INIT) or {}, profile)


def _core(core: Json, profile: str) -> list[str]:
    bad = []
    got = {k: str(v) for k, v in _env(core).items() if k.startswith(PREFIX)}
    if got != SETTINGS:
        bad.append(f"{profile}: the core's notice settings are {got}, not {SETTINGS}: a number is changed in both places on purpose (AGENT-16)")
    mounts = _mounts(core)
    token = [(v.get("target"), bool(v.get("read_only"))) for v in mounts if v.get("source") == TOKEN_VOLUME]
    if token != [("/run/notice-token", True)]:
        bad.append(f"{profile}: the core must mount {TOKEN_VOLUME} once, read-only, at /run/notice-token")
    sources = [v for v in mounts if v.get("target") == SETTINGS["NOEMA_NOTICE_SOURCES_FILE"]]
    if len(sources) != 1 or sources[0].get("type") != "bind" or not sources[0].get("read_only") or Path(str(sources[0].get("source", ""))).name != "bench-notice-sources.json":
        bad.append(f"{profile}: the core must mount bench-notice-sources.json, read-only, at {SETTINGS['NOEMA_NOTICE_SOURCES_FILE']} (INV-12)")
    if any(v.get("source") == SECRET_VOLUME for v in mounts):
        bad.append(f"{profile}: the core mounts the webhook signing secret; it reads notices and never signs one (INV-29)")
    if not _waits(core, INIT, DONE) or not _waits(core, "webhook-relay", "service_healthy"):
        bad.append(f"{profile}: the core must wait for {INIT} to complete and for the relay, or it starts without its token")
    if core.get("ports"):
        bad.append(f"{profile}: the core publishes a port; it dials the relay and nothing dials it")
    return bad


def _init(init: Json, profile: str) -> list[str]:
    bad = []
    mounts = sorted((str(v.get("source")), str(v.get("target")), bool(v.get("read_only"))) for v in _mounts(init))
    if mounts != sorted([(SECRET_VOLUME, "/run/webhook-relay", True), (TOKEN_VOLUME, "/out", False)]):
        bad.append(f"{profile}: {INIT} must mount the relay's signing secret read-only and {TOKEN_VOLUME} writable, and nothing else (INV-29)")
    if init.get("image") != "noema-webhook-relay:dev" or init.get("command") != COMMAND or init.get("entrypoint"):
        bad.append(f"{profile}: {INIT} must run the relay's own step, {COMMAND}")
    if init.get("network_mode") != "none" or init.get("networks") or init.get("ports") or init.get("secrets") or init.get("environment"):
        bad.append(f"{profile}: {INIT} has a network, a port, a variable or a secret; it needs none")
    if str(init.get("user")) != "0:0" or not init.get("read_only") or init.get("restart") != "no" or init.get("cap_drop") != ["ALL"] or init.get("cap_add") != ["CHOWN"] or not re.search("no-new-privileges", str(init.get("security_opt"))):
        bad.append(f"{profile}: {INIT} must run once, with a read-only root and no capability but CHOWN")
    if not _waits(init, "webhook-relay-credentials", DONE):
        bad.append(f"{profile}: {INIT} must wait for the step that writes the signing secret")
    return bad


def _of(name: str, change: Callable[[Json], Any]) -> Callable[[Json], Any]:
    return lambda config: change(config["services"].setdefault(name, {}))


def _mount(source: str, target: str, read_only: bool = True) -> Callable[[Json], Any]:
    return lambda service: service.setdefault("volumes", []).append({"type": "volume", "source": source, "target": target, "read_only": read_only})


def _writable(source: str) -> Callable[[Json], Any]:
    return lambda service: service.update(volumes=[{**_volume(v), "read_only": False} if str(_volume(v).get("source", "")).endswith(source) else v for v in service["volumes"]])


MUTANTS: dict[str, Callable[[Json], Any]] = {
    **{f"the core loses {name}": _of("core", lambda s, name=name: s["environment"].pop(name)) for name in SETTINGS},  # type: ignore[misc]
    "the core reads another relay": _of("core", lambda s: s["environment"].update(NOEMA_NOTICE_RELAY_URL="http://standin:8094")),
    "the core's size bound changes": _of("core", lambda s: s["environment"].update(NOEMA_NOTICE_MAX_BYTES="65536")),
    "the core mounts its token writable": _of("core", _writable("notice_token")),
    "the core mounts the sources writable": _of("core", _writable("bench-notice-sources.json")),
    "the core loses its sources": _of("core", lambda s: s.update(volumes=[v for v in s["volumes"] if _volume(v).get("target") != "/run/notice-sources.json"])),
    "the core mounts the signing secret": _of("core", _mount(SECRET_VOLUME, "/run/x")),
    "the core does not wait for its token": _of("core", lambda s: s["depends_on"].pop(INIT)),
    "the core publishes a port": _of("core", lambda s: s.update(ports=[{"host_ip": "127.0.0.1", "published": "8080"}])),
    "the model mounts the core's token": _of("model", _mount(TOKEN_VOLUME, "/run/x")),
    "the runner has a notice setting": _of("bench-runner", lambda s: s.setdefault("environment", {}).update(NOEMA_NOTICE_PAGE="1")),
    "the token step is missing": lambda c: c["services"].pop(INIT),
    "the token step mounts the secret writable": _of(INIT, _writable(SECRET_VOLUME)),
    "the token step mounts more": _of(INIT, _mount("grant_keys", "/run/x")),
    "the token step has a network": _of(INIT, lambda s: (s.pop("network_mode"), s.update(networks={"tushe_net": None}))),
    "the token step runs another command": _of(INIT, lambda s: s.update(command=["pull-token"])),
    "the token step keeps more capabilities": _of(INIT, lambda s: s.update(cap_add=["CHOWN", "DAC_OVERRIDE"])),
    "the token step can write its root": _of(INIT, lambda s: s.pop("read_only")),
    "the token step does not wait for the secret": _of(INIT, lambda s: s.pop("depends_on")),
}
