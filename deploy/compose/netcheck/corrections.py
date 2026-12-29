"""The netcheck rule of the ops corrections overlay, bench-ops-corrections.yml (REC-07; REQ-AUD-007, REQ-SEC-001, REQ-SEC-005; INV-11, INV-12, INV-29, AGENT-16; A2390d). `problems(config, profile)` reads a
resolved Compose configuration (the shape of `docker compose config --format json`) and says what must hold: the Record key ring and the two anchor store identities are mounted by the ops process and the one-shot
that writes each, and by nobody else; the one way out to the store, `anchor_egress`, has ops as its only member and is not internal; the ops settings of the route are exactly the overlay's; the pinned-keys
setting, which belongs to the verifier, is named by no service; and a stack without the overlay has none of it. `MUTANTS` are the ways it can be wrong; the offline test and profiles.py's self-test apply each and
require a finding. SYNTHETIC values only."""
from collections.abc import Callable
from typing import Any

Json = dict[str, Any]
OVERLAY = "bench-ops-corrections.yml"
KEYS_INIT, ANCHOR_INIT = "ops-record-keys-init", "ops-anchor-init"
SERVICES = {KEYS_INIT, ANCHOR_INIT}
KEYS_VOLUME, STORE_VOLUME, EGRESS = "ops_record_keys", "ops_anchor_store", "anchor_egress"
DONE = "service_completed_successfully"
# The values the overlay refuses to default (AGENT-16, OD-P-321). These are the TEST's own, so that Compose can resolve the overlay offline; a deployment gives its own.
TEST_ENV = {"NOEMA_OPS_RECORD_KEY_MAX_ACTIVE": "2", "NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS": "71", "NOEMA_OPS_OPERATOR_SKEW_SECONDS": "7", "NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS": "72",
            "NOEMA_OPS_OPERATOR_STEPUP_ALLOWED_AMR": "x-factor", "NOEMA_OPS_OPERATOR_STEPUP_POSSESSION_AMR": "x-factor"}
# What the overlay sets on ops that is not a value of the deployment's.
FIXED_ENV = {"NOEMA_OPS_RECORD_KEY_DIR": "/run/ops-record-keys", "NOEMA_ANCHOR_WRITER_FILE": "/run/ops-anchor/writer.json", "NOEMA_ANCHOR_VERIFIER_FILE": "/run/ops-anchor/verifier.json",
             "NOEMA_PROFILE": "bench", "NOEMA_OPS_OPERATOR_KEY_DIR": "/run/operator-keys", "NOEMA_OPS_OPERATOR_ISSUER": "bench-operator-idp", "NOEMA_OPS_MODE_EVIDENCE_DIR": "/run/mode-evidence",
             "NOEMA_PACK_DIR": "/run/packs", "NOEMA_PACK_MANIFEST": "fintech/manifest.v3.json", "NOEMA_PACK_MAX_BYTES": "1048576"}
OPS_VOLUMES = [("/run/ops-record-keys", True, KEYS_VOLUME), ("/run/ops-anchor", True, STORE_VOLUME), ("/run/packs", True, "packs"), ("/run/operator-keys", True, "operator-keys")]
PINNED = "PINNED"  # the verifier's setting (NOEMA_RECORD_ANCHOR_CORRECTION_PINNED_KEYS_FILE): no service of this stack names one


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


def _waits(service: Json, name: str) -> bool:
    on = service.get("depends_on") or {}
    return isinstance(on, dict) and (on.get(name) or {}).get("condition") == DONE


def _leaf(v: Json) -> str:
    return str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1] if v.get("type") == "bind" else str(v.get("source"))


def present(config: Json) -> bool:
    return bool(SERVICES & set(config["services"])) or EGRESS in config.get("networks", {}) or any(k.startswith(("NOEMA_ANCHOR_", "NOEMA_OPS_RECORD_")) for s in config["services"].values() for k in _env(s))


def ops_env() -> Json:
    return {**FIXED_ENV, **TEST_ENV}


def problems(config: Json, profile: str) -> list[str]:
    """Nothing wrong with a stack that has none of the overlay. With any of it: all of it, in the bench profile only, and every secret with nobody else."""
    services: dict[str, Json] = config["services"]
    bad = [f"{profile}: {name} names {k}, the verifier's pinned-keys setting; the pin is outside the process that signs (REC-07)" for name, s in services.items() for k in _env(s) if PINNED in k]
    for name, s in sorted(services.items()):
        for v in _mounts(s):
            if v.get("source") == KEYS_VOLUME and name not in ("ops", KEYS_INIT):
                bad.append(f"{profile}: {name} mounts the Record key ring; only ops (read-only) and {KEYS_INIT} do (INV-29)")
            if v.get("source") == STORE_VOLUME and name not in ("ops", ANCHOR_INIT):
                bad.append(f"{profile}: {name} mounts the anchor store identities; only ops (read-only) and {ANCHOR_INIT} do (INV-29)")
        if EGRESS in (s.get("networks") or {}) and name != "ops":
            bad.append(f"{profile}: {name} is on {EGRESS}; ops is its only member, every other service has no route to the anchor store (PERD 65.1)")
        if name != "ops" and any(k.startswith(("NOEMA_ANCHOR_", "NOEMA_OPS_RECORD_")) for k in _env(s)):
            bad.append(f"{profile}: {name} names an anchor correction setting; only ops does (INV-29)")
        held = [(x if isinstance(x, str) else x.get("source")) for x in (s.get("secrets") or [])]
        for secret, holder in (("core_record_ed25519_seed_1", KEYS_INIT), ("anchor_writer_settings", ANCHOR_INIT), ("anchor_verifier_settings", ANCHOR_INIT)):
            if secret in held and name != holder:
                bad.append(f"{profile}: {name} holds the secret {secret}; only {holder} does (INV-29)")
    if not present(config):
        return bad
    if profile != "bench":
        return bad + [f"{profile}: the anchor correction overlay, or a part of it, is in a profile other than the bench ({OVERLAY} is the bench's only)"]
    egress = config.get("networks", {}).get(EGRESS)
    if egress is None or egress.get("internal"):
        bad.append(f"{profile}: {EGRESS} must exist and must not be internal: it is the one way out to the anchor store")
    for name in SERVICES:
        if name not in services:
            bad.append(f"{profile}: {name} is missing")
    ops = services.get("ops")
    if ops is None:
        return bad + [f"{profile}: the anchor correction overlay needs the ops listener (bench-ops.yml)"]
    if set((ops.get("networks") or {}).keys()) != {"data_net", EGRESS}:
        bad.append(f"{profile}: ops must be on data_net and {EGRESS} and nowhere else")
    env = _env(ops)
    for k, v in ops_env().items():
        if str(env.get(k)) != v:
            bad.append(f"{profile}: ops's {k} is not the overlay's value; a number or a path is changed in both places on purpose (AGENT-16)")
    got = sorted((str(v.get("target")), bool(v.get("read_only")), _leaf(v)) for v in _mounts(ops) if str(v.get("target")) in {t for t, _, _ in OPS_VOLUMES})
    if got != sorted(OPS_VOLUMES):
        bad.append(f"{profile}: ops must mount {sorted(OPS_VOLUMES)} read-only for the correction route, and mounts {got}")
    for step in SERVICES:
        if not _waits(ops, step):
            bad.append(f"{profile}: ops must wait for {step} to complete successfully, or it starts without its key or its store identity")
    for name, want_vol, want_secrets, want_env in (
        (KEYS_INIT, (KEYS_VOLUME, "/out/record", False), {"core_record_ed25519_seed_1"}, {"CORE_KEYS_FILES": "core_record_ed25519_seed_1=/out/record/core-record.ed25519.1.key", "CORE_KEYS_UID": "65532", "CORE_KEYS_GID": "65532", "CORE_KEYS_SRC": "/run/secrets"}),
        (ANCHOR_INIT, (STORE_VOLUME, "/out", False), {"anchor_writer_settings", "anchor_verifier_settings"}, {"ANCHOR_INIT_FILES": "anchor_writer_settings=/out/writer.json anchor_verifier_settings=/out/verifier.json", "ANCHOR_INIT_UID": "65532", "ANCHOR_INIT_GID": "65532", "ANCHOR_INIT_SRC": "/run/secrets"}),
    ):
        s = services.get(name) or {}
        mounts = [(str(v.get("source")), str(v.get("target")), bool(v.get("read_only"))) for v in _mounts(s) if v.get("type") == "volume" or not str(v.get("source", "")).endswith("init.py")]
        if mounts != [want_vol]:
            bad.append(f"{profile}: {name} must mount its output volume writable once and the script read-only, and nothing else; it mounts {mounts}")
        if {(x if isinstance(x, str) else x.get("source")) for x in (s.get("secrets") or [])} != want_secrets:
            bad.append(f"{profile}: {name} must hold exactly {sorted(want_secrets)}")
        if _env(s) != want_env:
            bad.append(f"{profile}: {name} must set exactly {sorted(want_env)} to the overlay's values")
        if s.get("network_mode") != "none" or s.get("networks") or s.get("ports"):
            bad.append(f"{profile}: {name} has a network or a port; it needs none")
        if str(s.get("user")) != "0:0" or not s.get("read_only") or s.get("restart") != "no" or sorted(s.get("cap_drop") or []) != ["ALL"] or sorted(s.get("cap_add") or []) != ["CHOWN", "DAC_READ_SEARCH", "FOWNER", "SETGID", "SETUID"]:
            bad.append(f"{profile}: {name} must run once, as root with no network, a read-only root, ALL capabilities dropped and only CHOWN, DAC_READ_SEARCH, FOWNER, SETUID and SETGID added back")
    return bad


def _of(name: str, change: Callable[[Json], Any]) -> Callable[[Json], Any]:
    return lambda config: change(config["services"].setdefault(name, {}))


def _mount(source: str, target: str, read_only: bool = True) -> Callable[[Json], Any]:
    return lambda service: service.setdefault("volumes", []).append({"type": "volume", "source": source, "target": target, "read_only": read_only})


def _writable(target: str) -> Callable[[Json], Any]:
    return lambda service: service.update(volumes=[{**_volume(v), "read_only": False} if _volume(v).get("target") == target else v for v in service["volumes"]])


def _without(target: str) -> Callable[[Json], Any]:
    return lambda service: service.update(volumes=[v for v in service["volumes"] if _volume(v).get("target") != target])


def _join(name: str) -> Callable[[Json], Any]:
    return lambda config: config["services"][name].setdefault("networks", {}).update({EGRESS: None})


MUTANTS: dict[str, Callable[[Json], Any]] = {
    "the core mounts the Record key ring": _of("core", _mount(KEYS_VOLUME, "/run/x")),
    "the model mounts the Record key ring": _of("model", _mount(KEYS_VOLUME, "/run/x")),
    "the core mounts the store identities": _of("core", _mount(STORE_VOLUME, "/run/x")),
    "the model mounts the store identities": _of("model", _mount(STORE_VOLUME, "/run/x")),
    "the policy publisher's volume mount reaches the store identities": _of("policy-publish", _mount(STORE_VOLUME, "/run/x")),
    "ops mounts the Record key ring writable": _of("ops", _writable("/run/ops-record-keys")),
    "ops mounts the store identities writable": _of("ops", _writable("/run/ops-anchor")),
    "ops loses the Record key ring": _of("ops", _without("/run/ops-record-keys")),
    "ops loses the store identities": _of("ops", _without("/run/ops-anchor")),
    "ops mounts the admin key volume for the Record ring": _of("ops", lambda s: s.update(volumes=[{**_volume(v), "source": "ops_admin_keys"} if _volume(v).get("target") == "/run/ops-record-keys" else v for v in s["volumes"]])),
    "the core joins the way out": _join("core"),
    "the model joins the way out": _join("model"),
    "the ui joins the way out": _join("ui"),
    "postgres joins the way out": _join("postgres"),
    "ops loses the way out": _of("ops", lambda s: s["networks"].pop(EGRESS)),
    "ops leaves the data network": _of("ops", lambda s: s["networks"].pop("data_net")),
    "the way out is internal": lambda c: c["networks"][EGRESS].update(internal=True),
    "the way out is gone": lambda c: c["networks"].pop(EGRESS),
    "ops loses the Record key setting": _of("ops", lambda s: s["environment"].pop("NOEMA_OPS_RECORD_KEY_DIR")),
    "ops loses the writer file setting": _of("ops", lambda s: s["environment"].pop("NOEMA_ANCHOR_WRITER_FILE")),
    "ops points both identities at one file": _of("ops", lambda s: s["environment"].update(NOEMA_ANCHOR_VERIFIER_FILE="/run/ops-anchor/writer.json")),
    "ops's Record ring is the admin ring": _of("ops", lambda s: s["environment"].update(NOEMA_OPS_RECORD_KEY_DIR="/run/ops-keys")),
    "ops's Record ring overlap changes": _of("ops", lambda s: s["environment"].update(NOEMA_OPS_RECORD_KEY_MAX_ACTIVE="9")),
    "ops names the pinned keys file": _of("ops", lambda s: s["environment"].update(NOEMA_RECORD_ANCHOR_CORRECTION_PINNED_KEYS_FILE="/run/pinned/keys.json")),
    "the core names the pinned keys file": _of("core", lambda s: s["environment"].update(NOEMA_RECORD_ANCHOR_CORRECTION_PINNED_KEYS_FILE="/run/pinned/keys.json")),
    "the core names the writer file": _of("core", lambda s: s["environment"].update(NOEMA_ANCHOR_WRITER_FILE="/x")),
    "the model names the Record key setting": _of("model", lambda s: s.setdefault("environment", {}).update(NOEMA_OPS_RECORD_KEY_DIR="/x")),
    "ops does not wait for the Record key step": _of("ops", lambda s: s["depends_on"].pop(KEYS_INIT)),
    "ops does not wait for the store identity step": _of("ops", lambda s: s["depends_on"].pop(ANCHOR_INIT)),
    "the key step is missing": lambda c: c["services"].pop(KEYS_INIT),
    "the store step is missing": lambda c: c["services"].pop(ANCHOR_INIT),
    "the key step also holds the writer identity": _of(KEYS_INIT, lambda s: s["secrets"].append({"source": "anchor_writer_settings"})),
    "the store step also holds the Record seed": _of(ANCHOR_INIT, lambda s: s["secrets"].append({"source": "core_record_ed25519_seed_1"})),
    "the core holds the Record seed": _of("core", lambda s: s.setdefault("secrets", []).append({"source": "core_record_ed25519_seed_1", "target": "x"})),
    "ops holds the writer identity as a secret": _of("ops", lambda s: s.setdefault("secrets", []).append({"source": "anchor_writer_settings", "target": "x"})),
    "the key step writes another file": _of(KEYS_INIT, lambda s: s["environment"].update(CORE_KEYS_FILES="core_record_ed25519_seed_1=/out/record/x.key")),
    "the store step writes another file": _of(ANCHOR_INIT, lambda s: s["environment"].update(ANCHOR_INIT_FILES="anchor_writer_settings=/out/w.json anchor_verifier_settings=/out/v.json")),
    "the store step runs as the ops user for a root-owned file": _of(ANCHOR_INIT, lambda s: s.update(user="65532:65532")),
    "the key step has a network": _of(KEYS_INIT, lambda s: (s.pop("network_mode"), s.update(networks={"data_net": None}))),
    "the store step has a network": _of(ANCHOR_INIT, lambda s: (s.pop("network_mode"), s.update(networks={EGRESS: None}))),
    "the store step keeps DAC_OVERRIDE": _of(ANCHOR_INIT, lambda s: s.update(cap_add=s["cap_add"] + ["DAC_OVERRIDE"])),
    "the store step can write its root": _of(ANCHOR_INIT, lambda s: s.pop("read_only")),
    "the store step mounts more": _of(ANCHOR_INIT, _mount("ops_admin_keys", "/run/x")),
}
