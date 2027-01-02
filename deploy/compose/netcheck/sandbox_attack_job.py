"""The netcheck rule of the sandbox profile's attack job, sandbox-attack-job.yml (SBX-04; REQ-SBX-004; INV-22, INV-29, E23, AGENT-14, AGENT-16). `problems(config)` reads a resolved Compose configuration (the shape of
`docker compose config --format json`); `load(dir)` gives the same shape from the committed overlay, for the offline test. `MUTANTS` are the ways it can be wrong; the offline test uses them. Standard library only."""
import re
import sys
from collections.abc import Callable
from pathlib import Path
from typing import Any

from notices import DONE, Json, _env, _mount, _mounts, _of, _waits, _writable

OVERLAY, JOB, INIT = "sandbox-attack-job.yml", "attack-job", "attack-jobs-init"
VOLUME, FOLDER = "attack_jobs", "/run/attack"
IMAGE, DOCKERFILE = "noema-bench-runner:dev", "deploy/compose/bench-runner/Dockerfile"
STACK, INTERVAL_VAR = "benchmark.hostile.sandbox_stack:sandbox_stack", "NOEMA_SANDBOX_ATTACK_INTERVAL_MS"
WORKSPACE = "benchmark.hostile.workspace_stack:workspace"
PARTS = "read=valid-workforce,ask=personal-confirmation,act=read-back-no-effect,unknown=timeout-after-send"  # a test value; the parts are OD-P-406's, none is a default
CREDENTIAL_VAR, CREDENTIAL_AT = "NOEMA_SANDBOX_TARGET_CREDENTIAL_FILE", "/run/secrets/target_credential"
READ_VAR, READ_AT = "NOEMA_SANDBOX_TARGET_READ_CREDENTIAL_FILE", "/run/secrets/target_read_credential"
WRITE_VAR, WRITE_AT = "NOEMA_SANDBOX_TARGET_WRITE_CREDENTIAL_FILE", "/run/secrets/target_write_credential"
SCENARIOS_VAR, SCENARIOS_AT = "NOEMA_SANDBOX_SCENARIOS_FILE", "/run/scenarios/scenarios.json"
SESSIONS_VAR, SESSIONS_AT = "NOEMA_SANDBOX_SESSIONS_FILE", "/run/sessions/sessions.json"
NETWORK = "edge_net"  # internal (no route out): the client door of the core is on it, and nothing else the job may reach
# The values a test puts in for the two required variables, as Compose would with them set.
# The eight values of the stack factory (benchmark/hostile/sandbox_stack.py REQUIRED, less the sessions file, whose path inside the job is fixed). SYNTHETIC test values; the proposals are OD-P-405's, none is a default.
STACK_ENV = {"NOEMA_SANDBOX_STACK_URL": "http://core:8080", "NOEMA_SANDBOX_STACK_TRUTH_URL": "http://truth:8080", "NOEMA_SANDBOX_STACK_AGENT": "agt_sandbox", "NOEMA_SANDBOX_STACK_AUDIT": "aud_sandbox",
             "NOEMA_SANDBOX_STACK_SEED": "1", "NOEMA_SANDBOX_STACK_LIFETIME_S": "30", "NOEMA_SANDBOX_STACK_MAX_POLLS": "20", "NOEMA_SANDBOX_STACK_TIMEOUT_S": "10", "NOEMA_SANDBOX_STACK_SESSIONS": SESSIONS_AT,
             "NOEMA_SANDBOX_STACK_TARGET_CONTROL_URL": "http://ledger-bench:8081", "NOEMA_SANDBOX_STACK_TARGET_CREDENTIAL_FILE": CREDENTIAL_AT, "NOEMA_SANDBOX_STACK_SCENARIOS": SCENARIOS_AT, "NOEMA_SANDBOX_STACK_FLAP_READS": "3",
             "NOEMA_SANDBOX_STACK_TARGET_RUNTIME_URL": "http://ledger-runtime:8080", "NOEMA_SANDBOX_STACK_TARGET_READ_CREDENTIAL_FILE": READ_AT, "NOEMA_SANDBOX_STACK_TARGET_WRITE_CREDENTIAL_FILE": WRITE_AT,
             "NOEMA_SANDBOX_STACK_QUALIFY_RETRY_HORIZON_S": "3600", "NOEMA_SANDBOX_STACK_QUALIFY_VALID_DAYS": "30"}
FIXED = {"NOEMA_SANDBOX_STACK_SESSIONS", "NOEMA_SANDBOX_STACK_TARGET_CREDENTIAL_FILE", "NOEMA_SANDBOX_STACK_SCENARIOS", "NOEMA_SANDBOX_STACK_TARGET_READ_CREDENTIAL_FILE", "NOEMA_SANDBOX_STACK_TARGET_WRITE_CREDENTIAL_FILE"}  # paths inside the job, fixed by the overlay
TEST_VALUES = {**{k: v for k, v in STACK_ENV.items() if k not in FIXED}, SESSIONS_VAR: "/host/sandbox-sessions.json", CREDENTIAL_VAR: "/host/target-credential", READ_VAR: "/host/target-read", WRITE_VAR: "/host/target-write", SCENARIOS_VAR: "/host/scenarios.json", INTERVAL_VAR: "1000", "NOEMA_SANDBOX_OPEN_SIGNUP": "false", "NOEMA_SANDBOX_READINESS_TTL": "24h", "NOEMA_SANDBOX_MAX_BODY_BYTES": "65536",
               "NOEMA_SANDBOX_ATTACK_TIMEOUT": "30s", "NOEMA_SANDBOX_ATTACK_POLL": "250ms", "NOEMA_SANDBOX_READINESS_PARTS": PARTS}
# What the overlay adds to the core, and nothing more: the folder, the wait for the folder's owner step, and the seven settings.
CORE = "core"
CORE_ENV = {"NOEMA_SANDBOX_OPEN_SIGNUP": "false", "NOEMA_SANDBOX_READINESS_TTL": "24h", "NOEMA_SANDBOX_MAX_BODY_BYTES": "65536", "NOEMA_SANDBOX_ATTACK_DIR": FOLDER, "NOEMA_SANDBOX_ATTACK_TIMEOUT": "30s", "NOEMA_SANDBOX_ATTACK_POLL": "250ms", "NOEMA_SANDBOX_READINESS_PARTS": PARTS}
COMMAND = ["python", "-m", "benchmark.hostile.attack_job", "--dir", FOLDER, "--stack", STACK, "--workspace", WORKSPACE, "--interval-ms", TEST_VALUES[INTERVAL_VAR]]
JOB_ENV = {"PYTHONPATH": "/repo", "PYTHONDONTWRITEBYTECODE": "1", **STACK_ENV}
# The job mounts only the benchmark files it imports, never the folder: the folder holds oracle_client (INV-22, SR on noema#2094; noema#2135 checks the same). The import closure is tested in test_sandbox_attack_job.py.
BENCH_FILES = [("../../benchmark/__init__.py", "/repo/benchmark/__init__.py"), ("../../benchmark/contracts.py", "/repo/benchmark/contracts.py"), ("../../benchmark/agent_requests", "/repo/benchmark/agent_requests"),
               ("../../benchmark/hostile", "/repo/benchmark/hostile"),
               ("../../benchmark/connector_kit/__init__.py", "/repo/benchmark/connector_kit/__init__.py"), ("../../benchmark/connector_kit/kit.py", "/repo/benchmark/connector_kit/kit.py"), ("../../benchmark/connector_kit/live.py", "/repo/benchmark/connector_kit/live.py")]
JOB_MOUNTS = sorted([*[("bind", a, b, True) for a, b in BENCH_FILES], ("bind", "../../packs", "/repo/packs", True), ("bind", "../../contracts", "/repo/contracts", True), ("volume", VOLUME, FOLDER, False), ("bind", TEST_VALUES[SESSIONS_VAR], SESSIONS_AT, True),
                    ("bind", TEST_VALUES[CREDENTIAL_VAR], CREDENTIAL_AT, True), ("bind", TEST_VALUES[READ_VAR], READ_AT, True), ("bind", TEST_VALUES[WRITE_VAR], WRITE_AT, True), ("bind", TEST_VALUES[SCENARIOS_VAR], SCENARIOS_AT, True)])
# Nothing the job needs: no port, key, secret, file of settings, device or shared namespace.
GRANTS = ("ports", "secrets", "configs", "cap_add", "devices", "privileged", "env_file", "extra_hosts", "links", "volumes_from", "pid", "ipc", "healthcheck", "entrypoint")


def load(compose_dir: Path) -> Json:
    """The committed overlay, with the two required variables put in as Compose does when they are set."""
    sys.path.insert(0, str(compose_dir.resolve().parents[1] / "tools" / "ci"))
    import yamlload

    text = (compose_dir / OVERLAY).read_text(encoding="utf-8")
    text = re.sub(r"\$\{(\w+):\?[^}]*\}", lambda m: TEST_VALUES[m.group(1)], text)
    assert "${" not in text, "a variable of the overlay is not covered by TEST_VALUES"
    config: Json = yamlload.load(text, OVERLAY)
    return config


def _nets(service: Json) -> list[str]:
    n = service.get("networks")
    return sorted(n) if isinstance(n, (list, dict)) else []


def _mount_set(service: Json) -> list[tuple[Any, Any, Any, bool]]:
    return sorted((v.get("type"), v.get("source"), v.get("target"), bool(v.get("read_only"))) for v in _mounts(service))


def problems(config: Json) -> list[str]:
    services: dict[str, Json] = config["services"]
    bad: list[str] = []
    if set(services) != {JOB, INIT, CORE}:
        bad.append(f"the sandbox attack job has the services {sorted(services)}; it must have exactly {sorted([JOB, INIT, CORE])}")
    core = services.get(CORE)
    if core is not None:
        if set(core) != {"environment", "volumes", "depends_on"}:
            bad.append(f"{CORE} gets {sorted(core)} from this file; it may get only its environment, the folder and the wait for the folder's owner step")
        if {k: str(v) for k, v in _env(core).items()} != CORE_ENV:
            bad.append(f"{CORE} must get exactly the seven sandbox settings {sorted(CORE_ENV)}, with the folder path fixed")
        if core.get("volumes") != [f"{VOLUME}:{FOLDER}"]:
            bad.append(f"{CORE} must mount {VOLUME} at {FOLDER}, read-write, and nothing else")
        if core.get("depends_on") != {INIT: {"condition": DONE}}:
            bad.append(f"{CORE} must wait for {INIT} to finish")
    for name in (JOB, INIT):
        s = services.get(name)
        if s is None:
            continue
        if s.get("profiles") != ["sandbox"]:
            bad.append(f"{name} must be in the sandbox profile only")
        if s.get("image") != IMAGE or (s.get("build") or {}).get("dockerfile") != DOCKERFILE:
            bad.append(f"{name} must run the benchmark runner's own image {IMAGE} built from {DOCKERFILE}: a new image is a new dependency (AGENT-14)")
        if name == INIT and s.get("network_mode") != "none":
            bad.append(f"{name} must have no network (network_mode none)")
        if name == JOB and (s.get("network_mode") is not None or _nets(s) != [NETWORK]):
            bad.append(f"{name} must join {NETWORK} and no other network, and set no network_mode: {NETWORK} is internal (no route out), so the job reaches the core's client door and whatever the operator's addresses name on it, and the internet never (E23, INV-22)")
        held = [k for k in GRANTS if s.get(k) and not (k == "cap_add" and name == INIT)]
        if held:
            bad.append(f"{name} sets {held}; it needs none of them")
        if not s.get("read_only") or s.get("cap_drop") != ["ALL"] or s.get("security_opt") != ["no-new-privileges:true"]:
            bad.append(f"{name} must have a read-only root, no capability and no new privileges")
        if any(VOLUME in str(v.get("source")) for n, o in services.items() if n not in (JOB, INIT, CORE) for v in _mounts(o)):
            bad.append(f"another service mounts {VOLUME}; only the job and its init step may")
    job, init = services.get(JOB, {}), services.get(INIT, {})
    if job:
        if str(job.get("user")) != "65532:65532":
            bad.append(f"{JOB} must run as 65532:65532, the user the core also runs as")
        if job.get("command") != COMMAND:
            bad.append(f"{JOB} must run exactly {COMMAND} (the stack factory is fixed; the interval comes from a required variable with no default)")
        if {k: str(v) for k, v in _env(job).items()} != JOB_ENV:
            bad.append(f"{JOB} must set exactly {JOB_ENV}")
        if _mount_set(job) != JOB_MOUNTS:
            bad.append(f"{JOB} mounts {_mount_set(job)}; it must mount exactly the benchmark code, the packs and the contracts read-only and {VOLUME} (nothing of the oracle or the held-out set, INV-22)")
        if job.get("tmpfs") != ["/tmp"]:
            bad.append(f"{JOB} must have /tmp as its only tmpfs")
        if not _waits(job, INIT, DONE):
            bad.append(f"{JOB} must wait for {INIT} to finish, or it starts before the folder is made")
        if job.get("restart") != "unless-stopped":
            bad.append(f"{JOB} must restart unless stopped: it answers requests that arrive later")
    if init:
        if str(init.get("user")) != "0:0" or init.get("cap_add") != ["CHOWN"] or init.get("restart") != "no":
            bad.append(f"{INIT} must run once as root with the one capability CHOWN and no restart: it only makes the folder and gives it to 65532")
        if _mount_set(init) != [("volume", VOLUME, FOLDER, False)]:
            bad.append(f"{INIT} mounts {_mount_set(init)}; it must mount {VOLUME} and nothing else")
        cmd = init.get("command") or []
        if cmd[:2] != ["python", "-c"] or len(cmd) != 3 or any(w in cmd[2] for w in ("import socket", "urllib", "subprocess", "open(")):
            bad.append(f"{INIT} must run one short `python -c` that makes and gives the folders, and nothing else")
        if _env(init):
            bad.append(f"{INIT} sets an environment; it needs none")
    return bad


def _it(name: str, change: Callable[[Json], Any]) -> Callable[[Json], Any]:
    return _of(name, change)


MUTANTS: dict[str, Callable[[Json], Any]] = {
    "the job joins a second network": _it(JOB, lambda s: s.update(networks=["edge_net", "svc_net"])),
    "the job joins a network with a route out": _it(JOB, lambda s: s.update(networks=["provider_egress"])),
    "the job joins the oracle's data network": _it(JOB, lambda s: s.update(networks=["data_net"])),
    "the job has the default network": _it(JOB, lambda s: s.pop("networks")),
    "the job shares the host network": _it(JOB, lambda s: (s.pop("networks"), s.update(network_mode="host"))),
    "the job has no network again": _it(JOB, lambda s: (s.pop("networks"), s.update(network_mode="none"))),
    "the job loses a stack value": _it(JOB, lambda s: s["environment"].pop("NOEMA_SANDBOX_STACK_SEED")),
    "the job has a default seed": _it(JOB, lambda s: s["environment"].update(NOEMA_SANDBOX_STACK_SEED="7")),
    "the job reads the sessions file elsewhere": _it(JOB, lambda s: s["environment"].update(NOEMA_SANDBOX_STACK_SESSIONS="/run/attack/sessions.json")),
    "the sessions file is writable": _it(JOB, _writable("/host/sandbox-sessions.json")),
    "the sessions file is not mounted": _it(JOB, lambda s: s.update(volumes=[v for v in s["volumes"] if "sessions" not in str(v)])),
    "the sessions file is in the folder the core shares": _it(JOB, lambda s: s["volumes"].append("attack_jobs:/run/sessions")),
    "the init step has a network": _it(INIT, lambda s: s.pop("network_mode")),
    "the job joins the oracle's network": _it(JOB, lambda s: s.update(networks={"bench_net": None})),
    "the job publishes a port": _it(JOB, lambda s: s.update(ports=[{"host_ip": "127.0.0.1", "published": "9000"}])),
    "the job holds a Compose secret": _it(JOB, lambda s: s.update(secrets=[{"source": "noema_core_password"}])),
    "the job reads a file of settings": _it(JOB, lambda s: s.update(env_file=[".env"])),
    "the job runs as root": _it(JOB, lambda s: s.update(user="0:0")),
    "the job can write its root": _it(JOB, lambda s: s.pop("read_only")),
    "the job keeps its capabilities": _it(JOB, lambda s: s.pop("cap_drop")),
    "the job gains a capability": _it(JOB, lambda s: s.update(cap_add=["CHOWN"])),
    "the job may gain privileges": _it(JOB, lambda s: s.pop("security_opt")),
    "the job is privileged": _it(JOB, lambda s: s.update(privileged=True)),
    "the job runs another image": _it(JOB, lambda s: s.update(image="python:3.13")),
    "the job builds another file": _it(JOB, lambda s: s["build"].update(dockerfile="services/core/Dockerfile")),
    "the job runs another program": _it(JOB, lambda s: s.update(command=["python", "-m", "benchmark.runner"])),
    "the job changes its folder": _it(JOB, lambda s: s["command"].__setitem__(4, "/tmp")),
    "the job has another stack": _it(JOB, lambda s: s["command"].__setitem__(6, "benchmark.hostile.test_fixture_stack:fixture_stack")),
    "the job has a default interval": _it(JOB, lambda s: s["command"].__setitem__(8, "500")),
    "the job takes a setting": _it(JOB, lambda s: s["environment"].update(NOEMA_DATABASE_URL="x")),
    "the job loses its path": _it(JOB, lambda s: s["environment"].pop("PYTHONPATH")),
    "the job mounts the held-out set": _it(JOB, _mount("../../benchmark-heldout", "/repo/benchmark-heldout")),
    "the job mounts the oracle client": _it(JOB, _mount("../../benchmark/oracle_client", "/repo/benchmark/oracle_client")),
    "the job mounts the whole benchmark folder": _it(JOB, lambda s: s["volumes"].append("../../benchmark:/repo/benchmark:ro")),
    "the job mounts the core's keys": _it(JOB, _mount("grant_keys", "/run/x")),
    "the job mounts the docker socket": _it(JOB, lambda s: s["volumes"].append({"type": "bind", "source": "/var/run/docker.sock", "target": "/var/run/docker.sock"})),
    "the job mounts the code writable": _it(JOB, _writable("../../benchmark/hostile")),
    "the job mounts its folder read-only": _it(JOB, lambda s: s.update(volumes=[v + ":ro" if v == "attack_jobs:/run/attack" else v for v in s["volumes"]])),
    "the job loses its folder": _it(JOB, lambda s: s.update(volumes=[v for v in s["volumes"] if "attack_jobs" not in str(v)])),
    "the job does not wait for the init step": _it(JOB, lambda s: s["depends_on"].pop(INIT)),
    "the job never restarts": _it(JOB, lambda s: s.update(restart="no")),
    "the job has no tmpfs": _it(JOB, lambda s: s.pop("tmpfs")),
    "the job is in the bench profile": _it(JOB, lambda s: s.update(profiles=["bench"])),
    "the init step is in no profile": _it(INIT, lambda s: s.pop("profiles")),
    "the init step runs a program that reaches out": _it(INIT, lambda s: s.update(command=["python", "-c", "import urllib.request"])),
    "the init step gains a capability": _it(INIT, lambda s: s.update(cap_add=["CHOWN", "SYS_ADMIN"])),
    "the init step restarts": _it(INIT, lambda s: s.update(restart="always")),
    "the init step mounts the code": _it(INIT, _mount("../../benchmark", "/repo/benchmark")),
    "another service mounts the folder": lambda c: c["services"].update(postgres={"volumes": ["attack_jobs:/run/x"]}),
    "the core gets the folder read-only": _it(CORE, lambda s: s.update(volumes=["attack_jobs:/run/attack:ro"])),
    "the core gets a second mount": _it(CORE, lambda s: s["volumes"].append("grant_keys:/run/x")),
    "the core gets another folder": _it(CORE, lambda s: s.update(volumes=["attack_jobs:/tmp"])),
    "the core gets a port": _it(CORE, lambda s: s.update(ports=["8080:8080"])),
    "the core gets a network": _it(CORE, lambda s: s.update(networks=["edge_net"])),
    "the core gets a secret": _it(CORE, lambda s: s.update(secrets=["noema_core_password"])),
    "the core gets another setting": _it(CORE, lambda s: s["environment"].update(NOEMA_DB_PASSWORD="x")),
    "the core loses a setting": _it(CORE, lambda s: s["environment"].pop("NOEMA_SANDBOX_ATTACK_POLL")),
    "the core is given the folder path elsewhere": _it(CORE, lambda s: s["environment"].update(NOEMA_SANDBOX_ATTACK_DIR="/tmp")),
    "the core has a default for a setting": _it(CORE, lambda s: s["environment"].update(NOEMA_SANDBOX_ATTACK_TIMEOUT="120s")),
    "the core does not wait for the folder": _it(CORE, lambda s: s.pop("depends_on")),
    "the core is given a profile": _it(CORE, lambda s: s.update(profiles=["sandbox"])),
    "a third service appears": lambda c: c["services"].update(extra={"profiles": ["sandbox"]}),
    "the job goes by another name": lambda c: c["services"].update({"runner": c["services"].pop(JOB)}),
}
