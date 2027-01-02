#!/usr/bin/env python3
"""Static topology check of every Compose run profile (SEC-11; REQ-OPS-001, REQ-SEC-002, REQ-ENV-002, PERD section 65.1).

The runtime matrix (matrix.py) probes a running stack under the dev profile. The stack that runs the benchmark and the demo is
a different set of services (ci, bench, demo), so this check reads the resolved configuration of each profile with
`docker compose config` (no daemon needed) and requires, for every service the profile builds:

  1. exactly the networks of PERD section 65.1 (written out here, independently of the Compose file); an unknown service fails,
     so a new service has to be added to this table on purpose;
  2. the oracle side (bench_net) is held only by the hostility proxy and its anchor, and the stand-in and its anchor; the core, the model and
     the UI are never on it, and nothing but the model and the evil provider is on provider_egress;
  3. only the UI and the webhook relay publish a port, and only on 127.0.0.1;
  4. no privileged container, host network or PID/IPC namespace, added capability, or Docker socket mount;
  5. the networks that are not Docker-internal are exactly provider_egress, ui_publish_net and tushe_egress;
  6. profile placement: the evil provider only in bench; the hostility proxy and the stand-in only in ci and bench; the webhook relay only in ci;
  7. the exact set of services each profile builds: a missing or an extra service fails;
  8. provider credentials live only in the model service (INV-29): an environment variable or Compose secret named like a provider key or endpoint (`*_API_KEY`, `INTRON_*`,
     `OPENAI_*`, ...) on any other service fails, and the provider side (model, evil provider) holds no database, Temporal or grant-key setting. Names only: no value is read.

  9. the Mode 2 facade's TLS material (secrets/mode2-tls, from mode2_tls_local.sh) and the facade's TLS settings are on no service of any profile: only the Mode 2 bench overlay, which no
     profile includes, may mount them (A2056). No Compose secret holds a file of that folder, or the folder, in any profile, the Mode 2 stack included (A2177).

`--self-test` mutates a resolved configuration and requires that each rule fires. Exit status 1 on any failure. Standard library only.
"""
import hashlib
import json
import os
import re
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import vellum  # noqa: E402
import memory_recorder  # noqa: E402
import notices  # noqa: E402

COMPOSE_FILE = Path(__file__).resolve().parent.parent / "docker-compose.yml"
MODEL_DOCKERFILE = COMPOSE_FILE.parent.parent.parent / "services" / "model" / "Dockerfile"


SHELLS = {"sh", "bash", "dash", "ash", "zsh", "ksh", "busybox"}


def _tokens(argv) -> list[str]:
    """Every word of a launch command, whether it is a list or one string, and whether one list element holds a whole command line (`["sh", "-c", "uvicorn ... --ssl-cert-reqs 0"]`).
    Elements are split on whitespace, `=` and quotes, so `--ssl-cert-reqs=0`, `'--ssl-cert-reqs' 0` and a word inside a shell string are all seen."""
    parts = argv.split() if isinstance(argv, str) else [str(a) for a in (argv or [])]
    return [t for part in parts for t in re.findall(r"[^\s='\"]+", part)]


def listener_flags(argv) -> list[str]:
    """The `--ssl-*` options in a launch command (a list, or one string; one list element may hold a whole command). uvicorn gives a command-line option precedence over its UVICORN_SSL_*
    variable, so one of these can switch off the client-certificate requirement while the variable still says 2: and the service's own startup check (`require_mtls_listener`, noema#635)
    reads only the variable. Codex and the Security Reviewer on noema#670: the shell-wrapped list form was not seen."""
    return [t for t in _tokens(argv) if t.startswith("--ssl-")]


def shell_wrapper(argv) -> str | None:
    """The shell the launch command runs through, if any. A shell can build an option string at run time (`sh -c "uvicorn $(...)"`), which no scan of the text can see; the model starts
    uvicorn directly, so a shell wrapper is refused outright (noema#670)."""
    toks = _tokens(argv)
    for t in toks[:1]:
        if t.rsplit("/", 1)[-1] in SHELLS:
            return t
    return None


def logical_instructions(text: str) -> list[str]:
    """The Dockerfile's instructions with line continuations joined (a backslash at the end of a line continues the instruction onto the next, and comment lines inside a continued
    instruction are dropped, as Docker does). A scan of physical lines would miss an `--ssl-*` option put on a continuation line (Codex P2 on noema#670)."""
    out: list[str] = []
    current = ""
    for raw in text.splitlines():
        line = raw.strip()
        if current and line.startswith("#"):
            continue  # a comment line inside a continued instruction
        if not current and (not line or line.startswith("#")):
            continue
        if line.endswith("\\"):
            current += line[:-1] + " "
            continue
        out.append((current + line).strip())
        current = ""
    if current:
        out.append(current.strip())
    return out


def env_assignments(instruction: str) -> list[tuple[str, str]]:
    """The (key, value) pairs one ENV instruction sets. Docker takes two forms (Codex P2 on noema#670): `ENV key=value [key=value ...]`, and the legacy `ENV key value`, whose value is
    everything after the first space. Surrounding quotes are removed from a value."""
    body = instruction.split(None, 1)[1] if len(instruction.split(None, 1)) == 2 else ""
    first = body.split(None, 1)[0] if body.split() else ""
    quotes = chr(34) + chr(39)
    if "=" not in first:
        parts = body.split(None, 1)
        return [(parts[0], parts[1].strip().strip(quotes))] if len(parts) == 2 else []
    return [(t.split("=", 1)[0], t.split("=", 1)[1].strip(quotes)) for t in body.split() if "=" in t]


def dockerfile_problems(text: str) -> list[str]:
    """The model image requires a client certificate and starts uvicorn with no --ssl-* option of its own (noema#555, noema#635): UVICORN_SSL_CERT_REQS is set, its LAST assignment is 2,
    and no ENTRYPOINT or CMD (continued over lines or not) carries an --ssl-* option. A parser directive that changes the escape character fails closed: the continuation rule above
    would no longer be the Dockerfile's."""
    bad = []
    if re.search(r"(?im)^\s*#\s*escape\s*=", text):
        bad.append("the model Dockerfile changes its escape character (# escape=): the checks of its instructions cannot be trusted; remove the directive")
    instructions = logical_instructions(text)
    assigned = [value for ln in instructions if ln.upper().startswith("ENV ") for key, value in env_assignments(ln) if key == "UVICORN_SSL_CERT_REQS"]
    if not assigned:
        bad.append("the model image does not set UVICORN_SSL_CERT_REQS=2")
    elif assigned[-1] != "2":
        bad.append(f"the model image's last assignment of UVICORN_SSL_CERT_REQS is {assigned[-1]!r}, not 2")
    for ln in instructions:
        if ln.upper().startswith(("ENTRYPOINT", "CMD")) and "--ssl-" in ln:
            bad.append(f"the model image starts uvicorn with an --ssl-* option, which overrides UVICORN_SSL_CERT_REQS: {ln[:80]}")
    return bad


PROFILES = ("dev", "ci", "bench", "demo")

# Rule 9 (A2056): the folder mode2_tls_local.sh writes by default, and the facade's TLS settings (services/core/cmd/mcpfacade). Neither is in any run profile.
MODE2_TLS_DIR = "secrets/mode2-tls/"
# The six files mode2_tls_local.sh writes (its `files` list). The script takes any output folder, so a mount of one of them is refused by its name too,
# wherever it was written (EL's finding 1 on noema#1634).
MODE2_TLS_FILES = frozenset({"facade-ca.crt", "agent-ca.crt", "facade.crt", "facade.key", "agent-client.crt", "agent-client.key", "facade-hop.crt", "facade-hop.key", "core-hop-ca.crt"})  # every file mode2_tls_local.sh writes (A2114)
MODE2_TLS_SETTINGS = {"NOEMA_MCP_LISTEN_TLS_CERT_FILE", "NOEMA_MCP_LISTEN_TLS_KEY_FILE", "NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE"}
# The facade's side of its hop to the core (cmd/mcpfacade/hop.go) and the core's side (cmd/core/facade_hop_listener.go): given by the Mode 2 bench overlay only (A1743, A2114).
MODE2_HOP_FACADE_SETTINGS = {"NOEMA_MCP_TLS_CERT_FILE", "NOEMA_MCP_TLS_KEY_FILE", "NOEMA_MCP_TLS_CA_FILE"}
MODE2_HOP_CORE_SETTINGS = {"NOEMA_FACADE_HOP_ADDR", "NOEMA_FACADE_HOP_TLS_CERT_FILE", "NOEMA_FACADE_HOP_TLS_KEY_FILE", "NOEMA_FACADE_HOP_TLS_CA_FILE"}
# The Mode 2 bench stack (make bench-agent-mcp-up): the agent routes (bench-agent-ingress.yml) and the facade (bench-agent-mcp.yml). With it, rule 9 allows each file of the folder in exactly
# one container and requires every file to be mounted once (A2056, A2114): the facade holds its listener's certificate, key and client CA and its hop certificate and key; the core holds the
# hop CA alone; the agent (the bench runner) holds its client certificate, key and CA. No service holds a file of another's.
MODE2_OVERLAYS = ("bench-agent-ingress.yml", "bench-agent-mcp.yml")
MODE2_SERVICES = {"mcp-facade"}
MODE2_TLS_MOUNTS = {"mcp-facade": {"facade.crt", "facade.key", "facade-ca.crt", "facade-hop.crt", "facade-hop.key"}, "core": {"core-hop-ca.crt"},
                    "bench-runner": {"agent-client.crt", "agent-client.key", "agent-ca.crt"}}

# PERD section 65.1, independent of the Compose file. network_mode "none" services (credential sidecars) have no networks.
NETWORKS = {
    "ui": {"edge_net", "ui_publish_net"},
    "core": {"edge_net", "svc_net", "data_net", "tushe_net"},
    "model": {"edge_net", "svc_net", "provider_egress"},
    "postgres": {"data_net"},
    "temporal": {"data_net"},
    "hostility-proxy": {"tushe_net", "bench_net", "tushe_egress"},
    "hostility-proxy-anchor": {"bench_net"},
    "standin": {"tushe_net", "bench_net"},
    "standin-anchor": {"bench_net"},
    "bench-runner": {"bench_net", "edge_net"},
    "mcp-facade": {"edge_net"},  # BEN-39 M2: the agent reaches it, and it reaches the core's hop, on the edge network only; it holds no database, Temporal or provider link
    "webhook-relay": {"tushe_net", "tushe_egress"},
    "ops": {"data_net"},
    "brake-helper": {"edge_net", "data_net"},  # A837: the runner (edge_net) asks it; it calls the ops listener (data_net)
    "ops-dsn-init": set(),
    "policy-publisher": {"edge_net", "data_net"},  # A796: the runner (edge_net) asks it; the command it runs reaches the database (data_net)
    "policy-publisher-dsn-init": set(),
    memory_recorder.NAME: {memory_recorder.PRIVATE_NET, "data_net"},  # MEM-01: the runner asks it on a network of their own; it writes one observation to the database (data_net)
    "ops-tls-init": set(),
    "core-temporal-tls-init": set(),
    "ops-keys-init": set(),
    "tenant-init-admin": {"data_net"},  # A2117: registers the admin PUBLIC key; with the ops overlay only
    "evil-provider": {"provider_egress"},
    "evil-provider-wrong-principal": {"provider_egress"},
    "evil-provider-prohibited-remedy": {"provider_egress"},
    "evil-provider-free-text-params": {"provider_egress"},
    "evil-provider-fabricated-amounts": {"provider_egress"},
    "evil-provider-reassurance": {"provider_egress"},
    "evil-provider-out-of-schema": {"provider_egress"},
    "evil-provider-decide-confident-wrong-intent": {"provider_egress"},
    "evil-provider-decide-confident-wrong-binding": {"provider_egress"},
    "hostility-proxy-credentials": set(),
    "standin-credentials": set(),
    "grant-keys-init": set(),
    "core-tls-init": set(),
    "trust-dsn-init": set(),
    "core-keys-init": set(),
    "operator-dsn-init": set(),
    "core-trust-keys-init": set(),
    "migrate": {"data_net"},
    "tenants-create": {"data_net"},
    "tenants-provision": {"data_net"},
    "tenant-init": {"data_net"},
    "tenant-init-execution": {"data_net"},
    "tenant-init-outcome": {"data_net"},
    "tenant-init-edge": {"data_net"},
    "tenant-init-workflows": {"data_net"},
    "tenant-init-evidence": {"data_net"},
    "tenant-init-explainer": {"data_net"},
    "tenant-init-admin": {"data_net"},
    "policy-publish": {"data_net"},
    "webhook-relay-credentials": set(),
    "synthetic-idp": set(),  # A2222: no network of its own: it runs in the core's network namespace (network_mode service:core), so the directory is a loopback address
    "notice-token-init": set(),
}
SIDECARS = {"notice-token-init", "ops-tls-init", "core-temporal-tls-init", "policy-publisher-dsn-init", "ops-keys-init", "ops-dsn-init", "core-tls-init", "hostility-proxy-credentials", "webhook-relay-credentials", "standin-credentials", "grant-keys-init", "trust-dsn-init", "core-keys-init", "operator-dsn-init", "core-trust-keys-init"}
ORACLE_SIDE = {"hostility-proxy", "hostility-proxy-anchor", "standin", "standin-anchor", "bench-runner"}
PROVIDER_SIDE = {"model", "evil-provider", *(f"evil-provider-{m}" for m in ("wrong-principal", "prohibited-remedy", "free-text-params", "fabricated-amounts", "reassurance", "out-of-schema", "decide-confident-wrong-intent", "decide-confident-wrong-binding"))}
# Provider credentials live only in the model service (INV-29, AGENT-05; A249 as relayed for Intron): an environment variable or a Compose secret whose name is a provider's key or
# endpoint setting is allowed on `model` and on no other service; and the provider side holds no credential of the core's database, Temporal or grants (PERD 41.1). Names only: a value
# is never read here. `evil-provider` is the synthetic provider of the bench and holds no real key, so it is not allowed one either.
# The prefixes are the providers of .env.example, the repository's inventory of secret and setting names (Codex P2 on noema#641: AZURE_FOUNDRY_ENDPOINT, OPENROUTER_ and TYPESAFE_ were missed);
# self_test() reads that file and fails when a name ending in _API_KEY or _ENDPOINT there is not classified as a provider name, so a new provider cannot be added unseen.
PROVIDER_NAME = re.compile(r"(?i)(^|_)(api_?key|secret_?key|access_?token|endpoint|api_base_url)$|^(intron|openai|aethex|indigenius|n_?atlas|anthropic|gemini|google|openrouter|azure_foundry|typesafe)_")
# Any name that holds a password (NOEMA_DB_PASSWORD_FILE, POSTGRES_PASSWORD_FILE, the Compose secret noema_core_password; Codex P1 on noema#641) is refused on the provider side: the model has no
# database login of any kind, so a password name there is wrong whatever it is called. (NOEMA_CORE_ADDR is not a credential: the model may be told where the core is.)
CORE_CREDENTIAL_NAME = re.compile(r"(?i)(dsn|database_url|password|passwd|pgpass|pguser|postgres_|temporal_|grant_key|signing_key)")
# The volumes that hold a bench credential: only the oracle side (and the sidecars that write them) may mount them. The core in particular holds the stand-in's runtime
# credential and principal key, never a bench credential (REQ-ENV-002: the key that loads never reads).
BENCH_CREDENTIAL_VOLUMES = {"standin_bench_credential", "hostility_proxy_credentials"}
PUBLISHED = {"ui": {("127.0.0.1", "8082")}, "webhook-relay": {("127.0.0.1", "8090")}}
EXTERNAL = {"provider_egress", "ui_publish_net", "tushe_egress"}
# The services each profile must build, written out here (PERD section 65.1). A missing service fails, as does an extra one: a profile
# that silently loses the core or the model, or gains a service, is a change somebody must make on purpose in this table too.
EXPECTED_SERVICES = {
    "dev": {"core", "model", "postgres", "temporal", "ui", "grant-keys-init", "core-tls-init"},
    "ci": {"core", "model", "postgres", "temporal", "ui", "grant-keys-init", "core-tls-init", "hostility-proxy",
           "hostility-proxy-anchor", "hostility-proxy-credentials", "webhook-relay", "webhook-relay-credentials", "standin", "standin-anchor", "standin-credentials"},
    "bench": {"tenant-init-execution", "tenant-init-outcome", "tenant-init-edge", "tenant-init-workflows", "tenant-init-evidence", "tenant-init-explainer", "core", "model", "postgres", "temporal", "ui", "grant-keys-init", "core-tls-init", "core-temporal-tls-init", "hostility-proxy",
              "hostility-proxy-anchor", "hostility-proxy-credentials", "webhook-relay", "webhook-relay-credentials", "evil-provider", "standin", "standin-anchor", "standin-credentials", "bench-runner", "trust-dsn-init", "core-keys-init", "operator-dsn-init", "core-trust-keys-init", "migrate", "tenants-create", "tenants-provision", "tenant-init", "tenant-init-admin", "ops-dsn-init", "ops-keys-init", "policy-publish", "synthetic-idp"},
    "demo": {"core", "model", "postgres", "temporal", "ui", "grant-keys-init", "core-tls-init"},
}
ONLY_IN = {"core-temporal-tls-init": {"bench"}, "evil-provider": {"bench"}, "hostility-proxy": {"ci", "bench"}, "hostility-proxy-anchor": {"ci", "bench"},
           "hostility-proxy-credentials": {"ci", "bench"}, "webhook-relay": {"ci", "bench"}, "webhook-relay-credentials": {"ci", "bench"},
           "standin": {"ci", "bench"}, "standin-anchor": {"ci", "bench"}, "standin-credentials": {"ci", "bench"}, "bench-runner": {"bench"}, "mcp-facade": {"bench"},
           "operator-dsn-init": {"bench"}, "core-trust-keys-init": {"bench"}, "migrate": {"bench"}, "tenants-create": {"bench"}, "tenants-provision": {"bench"}, "tenant-init": {"bench"}, "tenant-init-execution": {"bench"}, "tenant-init-outcome": {"bench"}, "tenant-init-edge": {"bench"}, "tenant-init-workflows": {"bench"}, "tenant-init-evidence": {"bench"}, "tenant-init-explainer": {"bench"}, "tenant-init-admin": {"bench"}, "ops-dsn-init": {"bench"}, "ops-keys-init": {"bench"}, "policy-publish": {"bench"}, "synthetic-idp": {"bench"}}


# The bench stack is started with these overlays (make bench-up). Their placeholder variables are set here only so `config` can resolve them.
# The mTLS material between the core and the model service (noema#555), from deploy/compose/tls_local.sh: each side mounts its own key and the CA certificate, never the other's key.
TLS_MOUNTS = {"core": {"ca.crt", "core-client.crt", "temporal-core.crt"}, "core-temporal-tls-init": {"temporal-core.key"}, "core-tls-init": {"core-client.key"}, "model": {"ca.crt", "model.crt", "model.key", "model-health.crt", "model-health.key"},
              "temporal": {"ca.crt", "temporal.crt", "temporal.key", "temporal-client-ca.crt", "temporal-cli.crt", "temporal-cli.key"}, "ops": {"ops.crt", "operator-ca.crt"}, "ops-tls-init": {"ops.key"}, "mcp-facade": {"ca.crt"}, "brake-helper": {"operator-ca.crt", "operator-client.crt", "operator-client.key"}}  # A775: the operator side; the service CA is never here (A721)
TLS_REQUIRED = {"core": {"ca.crt", "core-client.crt"}, "model": {"ca.crt", "model.crt", "model.key", "model-health.crt", "model-health.key"}}
# The settings of the core's client of the model service (noema#555, noema#563): the core reads exactly these five and refuses to build its client unless all five are set (no default,
# AGENT-16), so the Compose file must give the core every one. The names are the `Env...` constants of services/core/cmd/core/modelclient.go; main() compares the two when that file exists.
MODEL_CLIENT_SETTINGS = ("NOEMA_MODEL_URL", "NOEMA_MODEL_TLS_CA_FILE", "NOEMA_MODEL_TLS_CERT_FILE", "NOEMA_MODEL_TLS_KEY_FILE", "NOEMA_MODEL_MAX_RESPONSE_BYTES")
MODEL_CLIENT_SOURCE = Path(__file__).resolve().parents[3] / "services" / "core" / "cmd" / "core" / "modelclient.go"
# Trust's Ed25519 signing seeds (SEC-09, SEC-20; INV-29: the model holds no grant key). Two key files so a rotation has two active keys. Compose cannot set a file secret's mode or owner and the
# grant-key loader refuses a file that is not 0400 and process-owned, so the two secrets are held by the one-shot `grant-keys-init` step ONLY, under the names the loader reads; it writes
# them into the `grant_keys` volume, which the CORE mounts read-only and nothing else mounts (Codex and SR on noema#700). Names only.
GRANT_KEY_SECRETS = {"grant_signing_seed_a": "trust.ed25519.1.key", "grant_signing_seed_b": "trust.ed25519.2.key"}
GRANT_INIT, GRANT_VOLUME = "grant-keys-init", "grant_keys"
# SEC-20: the public key directory. The core writes the public halves of its keys there and reads them back (Execution holds public keys only); grant-keys-init gives it the core's owner; no one else mounts it.
GRANT_PUBLIC_VOLUME = "grant_public_keys"
# A667: the core refuses its model-client private key unless the file is a regular file it owns at mode 0400, and Compose can only bind the host file (mode 0600, the host user). The one-shot
# `core-tls-init` is the ONLY service that mounts the host file `secrets/tls/core-client.key`; it copies it into the `core_client_key` volume (owner 65532, mode 0400), which the CORE mounts
# read-only at /run/tls-key and nothing else mounts. The core's reader is not changed. Names and paths only.
TLS_INIT, TLS_KEY_VOLUME, TLS_KEY_TARGET = "core-tls-init", "core_client_key", "/run/tls-key"
TLS_KEY_SETTING = ("NOEMA_MODEL_TLS_KEY_FILE", "/run/tls-key/core-client.key")
TLS_INIT_CAPS = {"CHOWN", "FOWNER", "DAC_READ_SEARCH", "SETUID", "SETGID"}
# A356 (interim, relayed): the bench core's settings with no default in code, the Architect's values, and the per-tenant Trust login DSN files. The tenant login password is a file secret held by
# postgres (init.sh makes the logins) and by the one-shot trust-dsn-init step ONLY; that step writes the DSN files into the trust_dsns volume, which the core mounts read-only and nothing else
# mounts. NOEMA_TRUST_AT_RISK_BPS is not here: trustlimits reads it from the pack. Changing a number is a ruling, not an edit (AGENT-16). Names and numbers only.
BENCH_CORE_SETTINGS = {
    "NOEMA_STORE_TIMEOUT_MS": "1000", "NOEMA_SEAL_TIMEOUT_MS": "1000", "NOEMA_COMPILE_TIMEOUT_MS": "3000", "NOEMA_READ_TIMEOUT_MS": "2000", "NOEMA_TRUST_DB_TIMEOUT_MS": "1000",
    "NOEMA_TRUST_RECONCILE_TIMEOUT_MS": "1000", "NOEMA_RECOVERY_READ_TIMEOUT_MS": "1000", "NOEMA_CONFIRMATION_TIMEOUT_MS": "1000", "NOEMA_GRANT_KEY_MAX_ACTIVE": "2", "NOEMA_DB_SERIALIZATION_ATTEMPTS": "3", "NOEMA_OUTBOX_INTERVAL_MS": "1000",
    "NOEMA_GRANT_SIGNING_KEY_DIR": "/run/grant-keys", "NOEMA_GRANT_PUBLIC_KEY_DIR": "/run/grant-public-keys", "NOEMA_PACK_DIR": "/run/packs", "NOEMA_TRUST_DSN_DIR": "/run/trust-dsn",
    # A445 (interim): the pack bounds are the Architect's bench values (the largest pack file is 64,069 bytes); the manifest path is a setting, not a constant, because a fixed path would name a vertical in core.
    "NOEMA_PACK_MANIFEST": "fintech/manifest.v3.json", "NOEMA_PACK_MAX_BYTES": "1048576", "NOEMA_PACK_MAX_DEPTH": "32",
    # A506 (interim, from the code at the heads of noema#838, main and noema#847): the DSN, key and hash-key paths, the Temporal values, the escalation graph and the Recorder's lifetimes (EL's values in
    # noema#847's body, the Founder to confirm).
    "NOEMA_RECORD_READ_DSN_DIR": "/run/record-read-dsn",
    "NOEMA_ORCHESTRATOR_DSN_DIR": "/run/orchestrator-dsn",
    "NOEMA_EDGE_DSN_DIR": "/run/edge-dsn",
    "NOEMA_ORCHESTRATOR_KEY_DIR": "/run/orchestrator-keys",
    "NOEMA_EDGE_KEY_DIR": "/run/edge-keys",
    "NOEMA_INPUT_HASH_KEY_FILE": "/run/input-hash/key",
    "NOEMA_ORCHESTRATOR_KEY_MAX_ACTIVE": "2",
    # A554 and A564 (lane 5): the Execution side's two logins and the receipt and verdict signers' key directories. The overlaps mirror A506's (no ruling gives a number; the Architect confirms).
    "NOEMA_EXECUTION_DSN_DIR": "/run/execution-dsn",
    "NOEMA_OUTCOME_DSN_DIR": "/run/outcome-dsn",
    "NOEMA_EXECUTION_KEY_DIR": "/run/execution-keys",
    "NOEMA_EXECUTION_KEY_MAX_ACTIVE": "2",
    "NOEMA_OUTCOME_KEY_DIR": "/run/outcome-keys",
    "NOEMA_OUTCOME_KEY_MAX_ACTIVE": "2",
    # A1047: the Outcome verifier's read budget and bounds (SYNTHETIC bench values; no default in code).
    "NOEMA_OUTCOME_READ_BACKOFFS_MS": "200,400,800", "NOEMA_OUTCOME_READ_MAX_PAGES": "5", "NOEMA_OUTCOME_ROLLBACK_TIMEOUT_MS": "5000", "NOEMA_OUTCOME_VERIFY_TIMEOUT_MS": "30000",
    "NOEMA_OUTCOME_WATCH_SWEEP_MS": "5000", "NOEMA_OUTCOME_WATCH_SWEEP_TIMEOUT_MS": "5000", "NOEMA_OUTCOME_WATCH_ROLLBACK_TIMEOUT_MS": "30000", "NOEMA_OUTCOME_WATCH_PAGE_LIMIT": "100",
    # A1024, A1046 (EXE-15): the connector qualification key ring the core verifies with (the verifying half only; the ops process signs). SYNTHETIC bench values: the directory the one-shot writes, and a rotation
    # overlap of 2 that mirrors the other rings (no ruling gives a number; the Architect confirms). Required by the core with no default (AGENT-16).
    "NOEMA_QUALIFICATION_KEY_DIR": "/run/qualification-keys",
    "NOEMA_QUALIFICATION_KEY_MAX_ACTIVE": "2",
    # A722 and A704: the Evidence Layer's login directory, key file and overlap, and the five injection-screen limits (bytes for the pattern length; A722 supersedes "characters").
    "NOEMA_EVIDENCE_DSN_DIR": "/run/evidence-dsn", "NOEMA_EVIDENCE_KEY_FILE": "/run/evidence-keys/core-evidence.ed25519.1.key", "NOEMA_EVIDENCE_KEY_MAX_ACTIVE": "2", "NOEMA_EVIDENCE_RECORD_TIMEOUT_MS": "5000", "NOEMA_EXPLAINER_DSN_DIR": "/run/explainer-dsn", "NOEMA_EXPLAINER_KEY_FILE": "/run/explainer-keys/core-explainer.ed25519.1.key", "NOEMA_EXPLAINER_KEY_MAX_ACTIVE": "2",
    # A1250: the finality source the Evidence stage reads (no default in code; a missing one refuses start).
    "NOEMA_EVIDENCE_SOURCE_FINALITY": "fin.src.settlement",
    "NOEMA_INJECTION_MAX_PATTERNS": "64", "NOEMA_INJECTION_MAX_PATTERN_BYTES": "1024", "NOEMA_INJECTION_MAX_DOCUMENT_BYTES": "65536", "NOEMA_INJECTION_MAX_DEPTH": "8", "NOEMA_INJECTION_FIELD_CAP": "256",
    # A714: A658's eight events settings, the Execution timeouts and the plan text bound (resource limits, bench only, no default in code).
    "NOEMA_EVENTS_POLL_MS": "2000", "NOEMA_EVENTS_MAX_STREAM_MS": "300000", "NOEMA_EVENTS_WRITE_TIMEOUT_MS": "5000", "NOEMA_EVENTS_READ_TIMEOUT_MS": "2000",
    "NOEMA_EVENTS_MAX_EVENT_BYTES": "65536", "NOEMA_EVENTS_MAX_STREAMS": "100", "NOEMA_EVENTS_MAX_STREAMS_PER_PRINCIPAL": "3", "NOEMA_EVENTS_MAX_BATCH": "100",
    "NOEMA_EXECUTION_EXECUTE_TIMEOUT_MS": "10000", "NOEMA_EXECUTION_ROLLBACK_TIMEOUT_MS": "5000", "NOEMA_PLAN_TEXT_MAX_BYTES": "256",
    # A2128, A2147 (the Founder approved): the Execution sweeper's caller (EXE-02, noema#1748). SYNTHETIC bench values, no default in code (AGENT-16): a 60,000 ms interval between rounds and a 5,000 ms deadline for
    # one tenant's sweep. The minimum age of an attempt is not a setting: it is the Execute timeout above. A real tenant has no default and the core is not ready without them.
    "NOEMA_EXECUTION_RECOVER_INTERVAL_MS": "60000", "NOEMA_EXECUTION_RECOVER_TIMEOUT_MS": "5000",
    "NOEMA_TEMPORAL_NAMESPACE": "default",
    "NOEMA_TEMPORAL_TASK_QUEUE": "noema-investigations",
    "NOEMA_TEMPORAL_TLS_CA_FILE": "/run/tls/ca.crt",
    "NOEMA_TEMPORAL_TLS_CERT_FILE": "/run/tls/temporal-core.crt",
    "NOEMA_TEMPORAL_TLS_KEY_FILE": "/run/temporal-tls-key/temporal-core.key",
    "NOEMA_TRUST_GRANT_LIFETIME_MS": "600000",
    "NOEMA_TRUST_RECORD_LIFETIME_MS": "600000",
    "NOEMA_TRUST_TX_TIMEOUT_MS": "10000",
    # A477 (interim): the gateway, worker and recovery settings; Compose only, bench only, no code default. Durations are Go durations ("5m"), the others whole numbers.
    "NOEMA_INPUT_DEDUP_WINDOW": "5m", "NOEMA_INPUT_RECORD_TIMEOUT": "5s", "NOEMA_INVESTIGATION_QUEUE": "64", "NOEMA_INVESTIGATION_WORKERS": "1", "NOEMA_INVESTIGATION_RUN_TIMEOUT_MS": "180000", "NOEMA_INVESTIGATION_START_TIMEOUT_MS": "30000", "NOEMA_EDGE_KEY_MAX_ACTIVE": "2", "NOEMA_TEMPORAL_ACTIVITY_TIMEOUT_MS": "240000", "NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS": "30000", "NOEMA_STM_RECOVERY_IDLE_MS": "240000", "NOEMA_STM_RECOVERY_BATCH_SIZE": "50"
}


def oneshot_problems(profile, name, svc, held, vols):
    """ENV-04: the pins of the operator DSN step, the core-trust key step, tenant-init and policy-publish, and who holds the superuser password, the core-trust seed and their volumes."""
    bad = []
    env = svc.get("environment") or {}
    env_names = set(env.keys()) if isinstance(env, dict) else set()
    argv = argv_of(svc)
    # who holds what
    if SUPERUSER_SECRET in held and name not in ("postgres", OPERATOR_INIT):
        bad.append(f"{profile}: {name} holds {SUPERUSER_SECRET}; only postgres and {OPERATOR_INIT} may (INV-29, A527)")
    if MIGRATOR_SECRET in held and name != "postgres":
        bad.append(f"{profile}: {name} holds {MIGRATOR_SECRET}; only postgres does (it reads the mode-644 original; INV-29, A536)")
    if MIGRATOR_FILE_SECRET in held and name not in (MIGRATE, TENANTS_PROVISION):
        bad.append(f"{profile}: {name} holds {MIGRATOR_FILE_SECRET}; only {MIGRATE} and {TENANTS_PROVISION} do (INV-29, A536)")
    if name in (MIGRATE, TENANTS_PROVISION) and set(held) != {MIGRATOR_FILE_SECRET}:
        bad.append(f"{profile}: {name} must hold {MIGRATOR_FILE_SECRET} and nothing else (A536)")
    if name not in ("postgres", MIGRATE, TENANTS_PROVISION) and any("migrator_password" in str(x).lower() or "migrator-password" in str(x).lower() for x in list(env_names) + argv + [str(v.get("source", "")) for v in vols]):
        bad.append(f"{profile}: {name} names the migration login's password in its environment, arguments or mounts (A536)")
    if name == MIGRATE and env_names:
        bad.append(f"{profile}: {MIGRATE} sets environment variables {sorted(env_names)}; the password comes only from the file its flag names, and nothing else needs an environment (A527)")
    if TRUST_KEY_SECRET in held and name != TRUST_KEYS_INIT:
        bad.append(f"{profile}: {name} holds {TRUST_KEY_SECRET}; only {TRUST_KEYS_INIT} may (INV-29, A445)")
    if name not in ("postgres", OPERATOR_INIT) and any("postgres_superuser" in str(x).lower() for x in list(env_names) + argv + [str(v.get("source", "")) for v in vols]):
        bad.append(f"{profile}: {name} names the superuser's password in its environment or arguments (A527)")
    if name in (TENANT_INIT, POLICY_PUBLISH, TENANTS_CREATE, *REGISTRARS) and held:
        bad.append(f"{profile}: {name} holds a secret; it reads files only (A527, INV-29)")
    if name in (TENANT_INIT, POLICY_PUBLISH, MIGRATE, TENANTS_CREATE, TENANTS_PROVISION, *REGISTRARS) and any(re.search(r"(?i)(password|passwd|dsn|key)", k) and not k.endswith("_FILE") for k in env_names):
        bad.append(f"{profile}: {name} carries a credential variable; a password is read from a file (A527, A536, INV-29)")
    for volume, writer, readers in ((OPERATOR_VOLUME, OPERATOR_INIT, (TENANT_INIT, TENANTS_CREATE, *REGISTRARS)), (TRUST_KEYS_VOLUME, TRUST_KEYS_INIT, (TENANT_INIT,) + (("core",) if profile == "bench" else ()))):
        mounts = [v for v in vols if v.get("source") == volume]
        if mounts and name not in (writer,) + readers:
            bad.append(f"{profile}: {name} mounts the {volume} volume; only {writer} (writes) and {', '.join(readers)} (read-only) may (INV-29, A527)")
        if name == writer and len([m for m in mounts if not m.get("read_only")]) != 1:
            bad.append(f"{profile}: {writer} must mount {volume} writable exactly once (A527)")
        if name in readers and (len(mounts) != 1 or not mounts[0].get("read_only")):
            bad.append(f"{profile}: {name} must mount the {volume} volume exactly once, read-only (A527)")
    # the two init steps
    if name == OPERATOR_INIT:
        if [str(c).upper() for c in (svc.get("cap_drop") or [])] != ["ALL"] or sorted(str(c).upper() for c in (svc.get("cap_add") or [])) != ["CHOWN", "FOWNER", "SETGID", "SETUID"]:
            bad.append(f"{profile}: {OPERATOR_INIT} must drop ALL capabilities and add back only CHOWN, FOWNER, SETUID and SETGID (A527)")
        if set(held) != {SUPERUSER_SECRET}:
            bad.append(f"{profile}: {OPERATOR_INIT} must hold the secret {SUPERUSER_SECRET} and nothing else (A527)")
        if svc.get("network_mode") != "none":
            bad.append(f"{profile}: {OPERATOR_INIT} must have no network (A527)")
    if name == TRUST_KEYS_INIT:
        if [str(c).upper() for c in (svc.get("cap_drop") or [])] != ["ALL"] or sorted(str(c).upper() for c in (svc.get("cap_add") or [])) != ["CHOWN", "DAC_READ_SEARCH", "FOWNER", "SETGID", "SETUID"]:
            bad.append(f"{profile}: {TRUST_KEYS_INIT} must drop ALL capabilities and add back only CHOWN, DAC_READ_SEARCH, FOWNER, SETUID and SETGID; never DAC_OVERRIDE (A445)")
        if set(held) != {TRUST_KEY_SECRET}:
            bad.append(f"{profile}: {TRUST_KEYS_INIT} must hold the secret {TRUST_KEY_SECRET} and nothing else (A445)")
    # the two one-shots
    if name in ONESHOT_ENTRYPOINTS:
        if svc.get("entrypoint") != [ONESHOT_ENTRYPOINTS[name]]:
            bad.append(f"{profile}: {name} must run {ONESHOT_ENTRYPOINTS[name]} as its entrypoint")
        want_user = bench_user() if name == MIGRATE else CORE_UID_USER
        if str(svc.get("user", "")) != want_user:
            bad.append(f"{profile}: {name} must run as {want_user}{', the host user that owns its password file' if name == MIGRATE else ', the core image' + chr(39) + 's nonroot user'}, never root (A527, A536)")
        if name == MIGRATE and not any(str(t).startswith("/tmp") for t in (svc.get("tmpfs") or [])):
            bad.append(f"{profile}: {MIGRATE} must have a tmpfs at /tmp (A536)")
        if set((svc.get("networks") or {}).keys() if isinstance(svc.get("networks"), dict) else svc.get("networks") or []) != {"data_net"}:
            bad.append(f"{profile}: {name} must be on data_net only (A527)")
        if [str(c).upper() for c in (svc.get("cap_drop") or [])] != ["ALL"] or svc.get("cap_add"):
            bad.append(f"{profile}: {name} must drop ALL capabilities and add none (A527)")
        if not svc.get("read_only"):
            bad.append(f"{profile}: {name} must have a read-only root filesystem (A527)")
        flags = flags_of(argv)
        if any(f is None or v is None for f, v in flags) or len({f for f, _ in flags}) != len(flags):
            bad.append(f"{profile}: {name}'s arguments must be flags with one value each, none repeated (A527)")
        given = dict(flags)
        if name == MIGRATE:
            if given != MIGRATE_FLAGS:
                bad.append(f"{profile}: {MIGRATE} must take exactly {MIGRATE_FLAGS}: no password, DSN or DSN file in an argument (A521, A527)")
            if len([v for v in vols if v.get("type") == "bind" and v.get("target") == "/migrations" and v.get("read_only")]) != 1:
                bad.append(f"{profile}: {MIGRATE} must mount the migrations folder read-only exactly once at /migrations (A484)")
        elif name == TENANT_INIT:
            if given != TENANT_INIT_FLAGS or "--tenant" in given:
                bad.append(f"{profile}: {TENANT_INIT} must take exactly {TENANT_INIT_FLAGS} and no --tenant: tenant rows have one creator (A489)")
        elif name in REGISTRARS:
            identity = REGISTRARS[name][0]
            want_flags = {"--dsn-file": "/run/operator-dsn/dsn", "--key-dir": f"/run/{identity}-keys", "--key-max-active": "1", "--identity": identity}
            if given != want_flags:
                bad.append(f"{profile}: {name} must take exactly {want_flags} (A1094)")
        else:
            if set(given) != set(POLICY_PUBLISH_FLAGS) or "--published-by" in given:
                bad.append(f"{profile}: {POLICY_PUBLISH} must take exactly {list(POLICY_PUBLISH_FLAGS)}; the publisher is the database role (A474)")
            for f, want in POLICY_PUBLISH_FIXED.items():
                if given.get(f) != want:
                    bad.append(f"{profile}: {POLICY_PUBLISH} {f} is {given.get(f)!r}, not {want!r} (A445)")
            if given.get("--dsn-file") != f"/run/ops-dsn/{given.get('--tenant')}" or not str(given.get("--tenant", "")).startswith("ten_"):
                bad.append(f"{profile}: {POLICY_PUBLISH} must read the admin emitter login file of the tenant it publishes for, never a Trust login (A445; SEC-04, A1963)")
            # SEC-04 (A1963, DEBT-63): the operations path alone publishes. Its login and its key come from their own volumes, each read-only exactly once; Trust's login and key are not here (the volume rules).
            for volume, target in ((ADMIN_DSN_VOLUME, "/run/ops-dsn"), (ADMIN_KEY_VOLUME, "/run/admin-keys")):
                if [(str(v.get("target")), bool(v.get("read_only"))) for v in vols if v.get("source") == volume] != [(target, True)]:
                    bad.append(f"{profile}: {POLICY_PUBLISH} must mount {volume} exactly once, read-only, at {target} (SEC-04, A1963)")
        deps = svc.get("depends_on") or {}
        needed = {MIGRATE: ("postgres",), TENANT_INIT: (TENANTS_PROVISION, OPERATOR_INIT, TRUST_KEYS_INIT), POLICY_PUBLISH: (TENANT_INIT, ADMIN_REGISTRAR, ADMIN_DSN_INIT), **{n: (TENANTS_PROVISION, OPERATOR_INIT, ADMIN_KEYS_INIT if n == ADMIN_REGISTRAR else KEYS_INIT) for n in KEY_REGISTRARS}}[name]
        for dep in needed:
            want = "service_healthy" if dep == "postgres" else "service_completed_successfully"
            if deps.get(dep, {}).get("condition") != want:
                bad.append(f"{profile}: {name} must wait for {dep} ({want}) (A527)")
    if name in PSQL_ONESHOTS:
        want = PSQL_ONESHOTS[name]
        if svc.get("image") != PSQL_IMAGE:
            bad.append(f"{profile}: {name} must run from the database image {PSQL_IMAGE} (no new image; A353)")
        if svc.get("entrypoint") != want["entrypoint"] or svc.get("command"):
            bad.append(f"{profile}: {name} must run exactly {want['entrypoint']} with no arguments (a password never goes in an argument; A527, A536)")
        want_user = bench_user() if want["runuser"] == "bench" else CORE_UID_USER
        if str(svc.get("user", "")) != want_user:
            bad.append(f"{profile}: {name} must run as {want_user}, never root (A353, A536)")
        if not any(str(t).startswith("/tmp") for t in (svc.get("tmpfs") or [])):
            bad.append(f"{profile}: {name} must have a tmpfs at /tmp (A536)")
        if set((svc.get("networks") or {}).keys() if isinstance(svc.get("networks"), dict) else svc.get("networks") or []) != {"data_net"}:
            bad.append(f"{profile}: {name} must be on data_net only (A353)")
        if [str(c).upper() for c in (svc.get("cap_drop") or [])] != ["ALL"] or svc.get("cap_add") or not svc.get("read_only"):
            bad.append(f"{profile}: {name} must drop ALL capabilities, add none and have a read-only root filesystem (A353)")
        fixed = dict(PSQL_ENV_FIXED, PGUSER=want["pguser"], PGPASSFILE=want["passfile"], **({"NOEMA_TENANT_TIMEZONE": TENANT_TIMEZONE} if name == TENANTS_CREATE else {}))
        extra = {"NOEMA_TENANTS"} | ({"NOEMA_EMITTERS", "NOEMA_POLICY_PUBLISHER", "NOEMA_TENANT_PACKS", "NOEMA_TENANT_LOCALES", "NOEMA_PACK_SET_ROOT", "NOEMA_PACK_SET_MANIFESTS", "NOEMA_TENANT_CLASSES"} if name == TENANTS_PROVISION else set())  # A799: the publisher's login mapping is asked for by the overlay only
        if not isinstance(env, dict) or set(env) != set(fixed) | extra or any(str(env.get(k)) != v for k, v in fixed.items()):
            bad.append(f"{profile}: {name}'s environment must be exactly {sorted(set(fixed) | extra)} with {fixed}: the login, the host and the password FILE, never a password (A527, A353)")
        deps = svc.get("depends_on") or {}
        for dep, cond in ((("postgres", "service_healthy"), (MIGRATE, "service_completed_successfully"), (OPERATOR_INIT, "service_completed_successfully")) if name == TENANTS_CREATE else ((TENANTS_CREATE, "service_completed_successfully"),)):
            if deps.get(dep, {}).get("condition") != cond:
                bad.append(f"{profile}: {name} must wait for {dep} ({cond}) (A353)")
        if set(held) != want["secrets"]:
            bad.append(f"{profile}: {name} must hold exactly {sorted(want['secrets'])} (A536)")
        script_mounts = [v for v in vols if str(v.get("target", "")) == want["script"] and v.get("read_only") and v.get("type") == "bind"]
        if len(script_mounts) != 1:
            bad.append(f"{profile}: {name} must mount its script read-only exactly once at {want['script']} (A353)")
    for v in vols:
        if CASE_NAME.match(str(v.get("source") or "")):
            bad.append(f"{profile}: {name} mounts {v.get('source')}; the POC has no case system (A2309)")
    for key in svc.get("environment") or {}:
        if name in ("core", "model") and str(key).startswith("NOEMA_CASE_"):
            bad.append(f"{profile}: {name} is given {key}; the core has no path to a case system (A2309)")
    if name == "core":
        for registrar in KEY_REGISTRARS:
            if profile == "bench" and (svc.get("depends_on") or {}).get(registrar, {}).get("condition") != "service_completed_successfully":
                bad.append(f"{profile}: the core must wait for {registrar}, or its signatures are verified against no registered key (A1094)")
        if (svc.get("depends_on") or {}).get(POLICY_PUBLISH, {}).get("condition") != "service_completed_successfully":
            bad.append(f"{profile}: the core must wait for {POLICY_PUBLISH} to complete successfully, or it starts with no policy in force (A445)")
        # A1047: A527 is lifted for the core in the bench profile, with synthetic keys only (read-only, once: the generic volume rule above pins that); it holds for every other profile.
        for volume in (OPERATOR_VOLUME,) + (() if profile == "bench" else (TRUST_KEYS_VOLUME,)):
            if any(v.get("source") == volume for v in vols):
                bad.append(f"{profile}: the core mounts {volume}; it holds neither the operator login nor the core-trust key (A527, INV-29)")
    return bad


def settings_order_problems(values):
    """The ordering constraints of A477, which the loaders enforce: the activity timeout and the recovery idle time must each exceed the investigation run timeout, or a live run could be picked
    up twice. A value that is not a whole number is a problem too."""
    try:
        run = int(values["NOEMA_INVESTIGATION_RUN_TIMEOUT_MS"])
        activity = int(values["NOEMA_TEMPORAL_ACTIVITY_TIMEOUT_MS"])
        idle = int(values["NOEMA_STM_RECOVERY_IDLE_MS"])
    except (KeyError, ValueError):
        return ["the run timeout, the activity timeout and the recovery idle time must be whole numbers of milliseconds (A477)"]
    bad = []
    if activity <= run:
        bad.append("NOEMA_TEMPORAL_ACTIVITY_TIMEOUT_MS must exceed NOEMA_INVESTIGATION_RUN_TIMEOUT_MS (A477)")
    if idle <= run:
        bad.append("NOEMA_STM_RECOVERY_IDLE_MS must exceed NOEMA_INVESTIGATION_RUN_TIMEOUT_MS (A477)")
    try:
        if int(values["NOEMA_TRUST_GRANT_LIFETIME_MS"]) > int(values["NOEMA_TRUST_RECORD_LIFETIME_MS"]):
            bad.append("NOEMA_TRUST_GRANT_LIFETIME_MS must not exceed NOEMA_TRUST_RECORD_LIFETIME_MS (A506, A503)")
    except (KeyError, ValueError):
        bad.append("the grant and record lifetimes must be whole numbers of milliseconds (A506)")
    return bad


# A506: the DSN directories and the key directories. Each is written once by its one-shot (trust-dsn-init for the six DSN volumes, core-keys-init for the five key volumes) and mounted read-only by the
# core and by nothing else; the five key values are held by core-keys-init only; the per-login emitter secrets are mounted by postgres and trust-dsn-init only.
KEYS_INIT = "core-keys-init"
DSN_VOLUMES = ("trust_dsns", "orchestrator_dsns", "record_read_dsns", "edge_dsns", "execution_dsns", "outcome_dsns", "evidence_dsns", "explainer_dsns")
KEY_VOLUMES = ("orchestrator_keys", "edge_keys", "input_hash", "execution_keys", "outcome_keys", "evidence_keys", "explainer_keys", "qualification_keys")
# A1024, A1046 (EXE-15): the connector qualification HMAC ring is the one key volume a second service reads: the ops process signs with it (read-only, the bench-ops.yml overlay) and the core verifies with it.
KEY_VOLUME_READERS = {"qualification_keys": ("ops",)}
# MEM-01: the bench-only memory writer reads the orchestrator's login (read-only, checked by memory_recorder.py); the product's write path of operational memory is that power's.
DSN_VOLUME_READERS = {"orchestrator_dsns": (memory_recorder.NAME,)}
KEY_SECRETS = ("core_workflows_ed25519_seed_1", "core_edge_ed25519_seed_1", "input_hash_key", "core_execution_ed25519_seed_1", "core_outcome_ed25519_seed_1", "core_evidence_ed25519_seed_1", "core_explainer_ed25519_seed_1", "core_qualification_hmac_1")
# A2323: the files under secrets/ that hold a database login, Temporal or a signing seed; no service bind-mounts one of them by path.
BIND_NEVER = frozenset(("postgres_superuser_password", "noema_core_password", "temporal_password", "noema_migrator_password", "noema_verify_password", "evidence_verify_password", "noema_tenant_login_password",
                        "grant_signing_seed_a", "grant_signing_seed_b") + KEY_SECRETS)


def _has_component(volume: dict, folder: str) -> bool:
    """True when the mount's source path has `folder` as a path component: the folder itself or any single file under it (SEC-15; the older test matched only a source that ENDED in the folder)."""
    return folder in str(volume.get("source", "")).replace("\\", "/").rstrip("/").split("/")
NEVER_SET = {"NOEMA_WRITE_SWAP_DECISIONS": "a test-only switch for the proposer-swap fixture, never a Compose setting (A506)"}
TRUST_DSN_INIT, TRUST_DSN_VOLUME, TENANT_LOGIN_SECRET = "trust-dsn-init", "trust_dsns", "noema_tenant_login_password"
# ENV-04 (A445, A484, A489, A527): the tenant-init and policy-publish one-shots. tenant-init registers the core-trust PUBLIC key with key_register, which only the owner and the superuser may call, so
# its login is the superuser's (the migration login's password belongs to the migrate one-shot and postgres alone, A527). The superuser password is held by postgres and by operator-dsn-init ONLY; that
# step writes the one DSN file into operator_dsn, which tenant-init alone mounts (read-only). The core-trust seed is held by core-trust-keys-init ONLY; it writes core_trust_keys, which tenant-init and
# the core mount (read-only). The core does not mount operator_dsn. Each of the two runs from the core image under its own entrypoint with exactly the flags below: no --tenant on tenant-init
# (tenant rows have one creator, A489), no --published-by on policy-publish (the publisher is the database role, A474), and no password, DSN or key in an argument or an environment variable.
OPERATOR_INIT, OPERATOR_VOLUME, SUPERUSER_SECRET = "operator-dsn-init", "operator_dsn", "postgres_superuser_password"
TRUST_KEYS_INIT, TRUST_KEYS_VOLUME, TRUST_KEY_SECRET = "core-trust-keys-init", "core_trust_keys", "core_trust_ed25519_seed_1"
TENANT_INIT, POLICY_PUBLISH = "tenant-init", "policy-publish"
# SEC-04 (A1963, DEBT-63; migration 0222): a policy is published by the operations path alone, as the tenant's admin emitter login and signed with the admin key. These two volumes and their writers are in
# every bench stack; Trust's login and the core-trust key publish nothing, so policy-publish and the policy publisher mount neither.
ADMIN_DSN_INIT, ADMIN_KEYS_INIT, ADMIN_REGISTRAR = "ops-dsn-init", "ops-keys-init", "tenant-init-admin"
ADMIN_DSN_VOLUME, ADMIN_KEY_VOLUME = "ops_admin_emitter_dsns", "ops_admin_keys"
# A1094: tenant-init again, once per identity whose signatures the database verifies for a receipt and for an outcome verdict (migration 0013). Each reads the operator DSN and ITS OWN key
# directory, read-only, and nothing else: the Execution and Outcome keys stay apart (A564). name -> (--identity, key volume).
KEY_REGISTRARS = {"tenant-init-execution": ("execution", "execution_keys"), "tenant-init-outcome": ("outcome", "outcome_keys"),
                  "tenant-init-edge": ("edge", "edge_keys"), "tenant-init-workflows": ("workflows", "orchestrator_keys"), "tenant-init-evidence": ("evidence", "evidence_keys"), "tenant-init-explainer": ("explainer", "explainer_keys"),
                  "tenant-init-admin": ("admin", "ops_admin_keys")}  # SEC-04: the operations path signs POLICY_PUBLISHED as admin
# A2117, SEC-04: the `admin` step registers the key whose CONFIG_CHANGED and POLICY_PUBLISHED events the database verifies: without it the first change of a mode or a switch on a stack is refused.
REGISTRARS = KEY_REGISTRARS
# A2307, A2309: the POC has no case system. No service mounts a volume of one, under any prefix; EXPECTED_SERVICES refuses the service itself.
CASE_NAME = re.compile(r"(?i)(^|.*[-_])case[-_]")
# A536 (amends A527; A521, EL's flags): the migration login's password is held by postgres (the mode-644 original, `noema_migrator_password`) and by TWO one-shots, migrate and tenants-provision, which hold
# its private copy (`migrator_password_file`, mode 0400, owned by the host user) and run as that user: cmd/migrate refuses a password file that is not 0400 and owned by the user it runs as, and libpq refuses a
# password file that is group- or world-accessible. Each is a hardened one-shot: a read-only root, a tmpfs, no capability, no network but data_net (postgres), the password in no argument, no environment variable,
# no log and no error. migrate runs exactly the flags below and sets no environment variable; tenants-provision writes the one-line libpq file into its tmpfs from the private copy with the exact wrapper below.
MIGRATOR_SECRET, MIGRATOR_FILE_SECRET, MIGRATE = "noema_migrator_password", "migrator_password_file", "migrate"
MIGRATE_FLAGS = {"--host": "postgres", "--port": "5432", "--database": "noema", "--user": "noema_migration_login", "--password-file": "/run/secrets/migrator_password_file", "--sslmode": "prefer",
                 "--migrations-dir": "/migrations"}
PROVISION_WRAPPER = ["/bin/sh", "-c", "umask 077; { printf 'postgres:5432:noema:noema_migration_login:'; cat /run/secrets/migrator_password_file; } > /tmp/pgpass && exec sh /scripts/provision-tenants.sh"]
# The two psql one-shots (A353, A536, DEBT-04): create-tenants.sh as the superuser (the operator DSN step's one-line libpq file) and provision-tenants.sh as the migration login (the wrapper above), both from the
# database image, read-only root, tmpfs, no capability, data_net only. A password is never in an argument or an environment variable: PGPASSFILE names a file.
TENANTS_CREATE, TENANTS_PROVISION, PSQL_IMAGE = "tenants-create", "tenants-provision", "noema-postgres:dev"
CORE_UID_USER = "65532:65532"
PSQL_ONESHOTS = {
    TENANTS_CREATE: {"entrypoint": ["/bin/sh", "/scripts/create-tenants.sh"], "script": "/scripts/create-tenants.sh", "pguser": "postgres", "passfile": "/run/operator-dsn/pgpass", "runuser": "core", "secrets": set()},
    TENANTS_PROVISION: {"entrypoint": PROVISION_WRAPPER, "script": "/scripts/provision-tenants.sh", "pguser": "noema_migration_login", "passfile": "/tmp/pgpass", "runuser": "bench", "secrets": {MIGRATOR_FILE_SECRET}},
}
TENANT_TIMEZONE = "Africa/Lagos"  # GOV-08, A2172: the SYNTHETIC tenants' time zone; it says nothing of the core
PSQL_ENV_FIXED = {"PGHOST": "postgres", "PGPORT": "5432", "PGDATABASE": "noema"}
ONESHOT_ENTRYPOINTS = {TENANT_INIT: "/usr/local/bin/tenantinit", "tenant-init-execution": "/usr/local/bin/tenantinit", "tenant-init-outcome": "/usr/local/bin/tenantinit", **{n: "/usr/local/bin/tenantinit" for n in ("tenant-init-edge", "tenant-init-workflows", "tenant-init-evidence", "tenant-init-explainer", "tenant-init-admin")}, POLICY_PUBLISH: "/usr/local/bin/policypublish", MIGRATE: "/usr/local/bin/migrate"}
TENANT_INIT_FLAGS = {"--dsn-file": "/run/operator-dsn/dsn", "--key-dir": "/run/core-trust-keys", "--key-max-active": "1"}
POLICY_PUBLISH_FLAGS = ("--tenant", "--pack-dir", "--pack-file", "--dsn-file", "--key-dir", "--key-max-active")
POLICY_PUBLISH_FIXED = {"--pack-dir": "/run/packs", "--pack-file": "fintech_v1.json", "--key-dir": "/run/admin-keys", "--key-max-active": "1"}


def bench_user():
    """The user the bench one-shots that hold the migration password run as: the host user make bench-up exports (NOEMA_BENCH_UID, NOEMA_BENCH_GID), which also owns the secret files. The netcheck sets the same
    placeholders the resolver needs, so the pin is checked against the resolved configuration."""
    return f"{BENCH_ENV['NOEMA_BENCH_UID']}:{BENCH_ENV['NOEMA_BENCH_GID']}"


def argv_of(svc):
    """The service's entrypoint and command as one list of strings; a string form is split on whitespace."""
    out = []
    for key in ("entrypoint", "command"):
        v = svc.get(key)
        out += v.split() if isinstance(v, str) else [str(x) for x in (v or [])]
    return out


def flags_of(argv):
    """The flags after the entrypoint as a list of (flag, value) pairs; a value-less or doubled flag shows as a pair with None. `--flag=value` splits at the first =."""
    pairs, i = [], 1
    while i < len(argv):
        tok = argv[i]
        if tok.startswith("-"):
            if "=" in tok:
                f, _, v = tok.partition("=")
                pairs.append((f, v))
                i += 1
            elif i + 1 < len(argv) and not argv[i + 1].startswith("-"):
                pairs.append((tok, argv[i + 1]))
                i += 2
            else:
                pairs.append((tok, None))
                i += 1
        else:
            pairs.append((None, tok))
            i += 1
    return pairs
# The environment of the auto-setup image that makes the Temporal frontend serve TLS (docker/config_template.yaml of the pinned server release: TEMPORAL_TLS_FRONTEND_CERT and _KEY are the
# server certificate, TEMPORAL_TLS_SERVER_CA_CERT the CA the in-process worker trusts, TEMPORAL_TLS_FRONTEND_SERVER_NAME the name it verifies) and the settings the image's CLI reads
# to reach it (TEMPORAL_TLS, TEMPORAL_TLS_CA, TEMPORAL_TLS_SERVER_NAME). In that template TEMPORAL_TLS_SERVER_CA_CERT is ALSO the root of the internode CLIENT, so setting it makes the
# services dial each other over TLS: the internode SERVER must then present a certificate (TEMPORAL_TLS_SERVER_CERT and _KEY) and the client must know the name to verify
# (TEMPORAL_TLS_INTERNODE_SERVER_NAME), or the services cannot reach each other (Codex P1 on noema#698).
# STM-04, DEBT-46: mutual TLS. TEMPORAL_TLS_REQUIRE_CLIENT_AUTH makes the frontend and the internode listeners require a client certificate. The frontend trusts ONE client CA, the
# Temporal client CA (TEMPORAL_TLS_CLIENT1_CA_CERT), which signs the core's Temporal certificate and the image's own CLI certificate and nothing else, so no other service's certificate
# opens it. USE_INTERNAL_FRONTEND and SERVICES run the internal frontend, which the server's own worker uses with the internode certificate; without it that worker has no certificate to
# show. Checked by value: a wrong one is the open door the debt named.
TEMPORAL_MTLS = {"TEMPORAL_TLS_REQUIRE_CLIENT_AUTH": "true", "TEMPORAL_TLS_CLIENT1_CA_CERT": "/run/tls/temporal-client-ca.crt", "USE_INTERNAL_FRONTEND": "true",
                 "SERVICES": "history:matching:frontend:internal-frontend:worker", "TEMPORAL_TLS_CERT": "/run/tls/temporal-cli.crt", "TEMPORAL_TLS_KEY": "/run/tls/temporal-cli.key"}
TEMPORAL_KEY_INIT, TEMPORAL_KEY_VOLUME, TEMPORAL_KEY_TARGET = "core-temporal-tls-init", "core_temporal_key", "/run/temporal-tls-key"


def host_name(volume: dict) -> str:
    """The last part of a mount's source: a volume's name or a host file's name."""
    return str(volume.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1]


def temporal_mtls_problems(profile: str, name: str, svc: dict) -> list[str]:
    """STM-04: the bench Temporal requires a client certificate of the Temporal client CA, and the core's key for it reaches the core only through its one-shot."""
    bad: list[str] = []
    env = {k: str(v) for k, v in (svc.get("environment") or {}).items()}
    vols = [v for v in (svc.get("volumes") or []) if isinstance(v, dict)]
    if name == "temporal":
        for setting, value in TEMPORAL_MTLS.items():
            if env.get(setting) != value:
                bad.append(f"{profile}: temporal's {setting} is {env.get(setting)!r}, want {value!r}: the bench Temporal must require a client certificate (STM-04, DEBT-46)")
        if env.get("TEMPORAL_TLS_CLIENT2_CA_CERT"):
            bad.append(f"{profile}: temporal trusts a second client CA; the Temporal client CA is the only one (STM-04)")
        if "--tls-cert-path /run/tls/temporal-cli.crt --tls-key-path /run/tls/temporal-cli.key" not in " ".join(map(str, (svc.get("healthcheck") or {}).get("test", []))):
            bad.append(f"{profile}: temporal's healthcheck does not present the CLI's certificate (STM-04)")
    held = [v for v in vols if v.get("source") == TEMPORAL_KEY_VOLUME]
    if held and name not in ("core", TEMPORAL_KEY_INIT):
        bad.append(f"{profile}: {name} mounts the {TEMPORAL_KEY_VOLUME} volume; only the core (read-only) and {TEMPORAL_KEY_INIT} may (INV-29)")
    if name == "core":
        if len(held) != 1 or not held[0].get("read_only") or held[0].get("target") != TEMPORAL_KEY_TARGET:
            bad.append(f"{profile}: the core must mount the {TEMPORAL_KEY_VOLUME} volume exactly once, read-only, at {TEMPORAL_KEY_TARGET} (STM-04)")
        if not any(host_name(v) == "temporal-core.crt" and v.get("target") == "/run/tls/temporal-core.crt" and v.get("read_only") for v in vols):
            bad.append(f"{profile}: the core must mount temporal-core.crt read-only at /run/tls/temporal-core.crt (STM-04)")
        if (svc.get("depends_on") or {}).get(TEMPORAL_KEY_INIT, {}).get("condition") != "service_completed_successfully":
            bad.append(f"{profile}: the core must wait for {TEMPORAL_KEY_INIT} to complete successfully (STM-04)")
    if name == TEMPORAL_KEY_INIT:
        if env != {"CORE_TLS_SRC": "/in/temporal-core.key", "CORE_TLS_OUT": "/out", "CORE_TLS_NAME": "temporal-core.key", "CORE_TLS_UID": "65532", "CORE_TLS_GID": "65532"} or svc.get("secrets") or svc.get("ports"):
            bad.append(f"{profile}: {name} must copy /in/temporal-core.key to /out for 65532:65532, hold no Compose secret and publish no port (STM-04)")
        got = sorted((str(v.get("target")), bool(v.get("read_only")), host_name(v)) for v in vols)
        if got != [("/in/temporal-core.key", True, "temporal-core.key"), ("/init/init.py", True, "init.py"), ("/out", False, TEMPORAL_KEY_VOLUME)]:
            bad.append(f"{profile}: {name} mounts {got}; it must mount the script and temporal-core.key read-only and its volume writable, nothing else (STM-04)")
        if str(svc.get("user")) != "0:0" or not svc.get("read_only") or set(svc.get("cap_drop") or []) != {"ALL"} or set(svc.get("cap_add") or []) != TLS_INIT_CAPS:
            bad.append(f"{profile}: {name} must run as root with a read-only root, every capability dropped and exactly {sorted(TLS_INIT_CAPS)} added (STM-04)")
    return bad


TEMPORAL_TLS_SETTINGS = ("TEMPORAL_TLS_FRONTEND_CERT", "TEMPORAL_TLS_FRONTEND_KEY", "TEMPORAL_TLS_SERVER_CA_CERT", "TEMPORAL_TLS_FRONTEND_SERVER_NAME", "TEMPORAL_TLS", "TEMPORAL_TLS_CA", "TEMPORAL_TLS_SERVER_NAME",
                         "TEMPORAL_TLS_SERVER_CERT", "TEMPORAL_TLS_SERVER_KEY", "TEMPORAL_TLS_INTERNODE_SERVER_NAME")
BENCH_OVERLAYS = ("bench-model.yml", "bench-stack.yml")
OPS_OVERLAY = "bench-ops.yml"  # A775: the optional ops listener and its admin-login one-shot; checked as the bench stack with this overlay
OPS_SERVICES = {"ops", "ops-tls-init"}  # SEC-04 (A1963): ops-dsn-init and ops-keys-init are in every bench stack, because the policy is published by the operations path
OPS_VOLUME = "ops_admin_emitter_dsns"
PUB_OVERLAY = "bench-policy-publisher.yml"  # A796, A799: the optional bench policy publisher and the one-shot that writes its login
PUB_SERVICES = {"policy-publisher", "policy-publisher-dsn-init"}
PUB_VOLUME = "policy_publisher_dsns"
PUB_ENV = {"NOEMA_POLICY_PUBLISHER_LISTEN_ADDR": "0.0.0.0:8444", "NOEMA_POLICY_PUBLISHER_DOCUMENT_ID": "fin.pol@3.2", "NOEMA_POLICY_PUBLISHER_PACK_DIR": "/run/policies", "NOEMA_POLICY_PUBLISHER_PACK_FILE": "fintech_v1_policy_3_2.json", "NOEMA_POLICY_PUBLISHER_PACK_SHA256": "3a89c7fd22b0ead45884fc835bff3da38254b258b9e609245b3d9e3d45b0a20f",
           "NOEMA_POLICY_PUBLISHER_DSN_FILE": "/run/policy-publisher-dsn/ten_alpha", "NOEMA_POLICY_PUBLISHER_KEY_DIR": "/run/admin-keys", "NOEMA_POLICY_PUBLISHER_KEY_MAX_ACTIVE": "1",
           "NOEMA_POLICY_PUBLISHER_BINARY": "/usr/local/bin/policypublish", "NOEMA_POLICY_PUBLISHER_RUN_TIMEOUT_MS": "120000", "NOEMA_POLICY_PUBLISHER_HEADER_TIMEOUT_MS": "5000",
           "NOEMA_POLICY_PUBLISHER_READ_TIMEOUT_MS": "5000", "NOEMA_POLICY_PUBLISHER_MAX_BODY_BYTES": "1024", "NOEMA_POLICY_PUBLISHER_MAX_RUNS": "256", "NOEMA_POLICY_PUBLISHER_TENANT": "ten_alpha"}  # the pack file and its hash are C1's 3.2 document (A805); the limits are the Architect's (A804)
BENCH_ENV = {"NOEMA_BENCH_OUT": "/tmp/noema-bench-out", "NOEMA_BENCH_UID": "1000", "NOEMA_BENCH_GID": "1000", "NOEMA_BENCH_MAX_BODY_BYTES": "1024",
             "NOEMA_MCP_PROTOCOL_VERSION": "2000-01-01"}  # a placeholder date for `config` only: the revision is the M1 [OPEN] and the person who runs the stack gives it


INTRON_OVERLAY, INTRON_TARGET = "bench-intron.yml", "/run/intron/key"
RELAY_SECRET_VOLUME = "webhook_relay_credentials"  # A714: the relay's one SYNTHETIC signing secret
SERVICE_CA_SOURCE, SERVICE_CA_TARGET = "secrets/tls/ca.crt", "/run/tls/ca.crt"  # A721: the service-to-service mTLS CA; the operator CA must be a different file
ADMIN_EMITTER_HOLDER = "ops"  # A699: the only service that reads a tenant's admin emitter login; ops-dsn-init (A775) alone writes the files it reads


# A1232, A1233: the model service of the bench profile is the replay one. Its recordings, its harness configuration (the frozen luna file) and its masking limits (the pack's masking-limits.v1) are read-only file
# mounts at fixed paths; it holds no provider key and no provider credential file. Every other profile has none of these settings, so a replay cannot be configured outside the bench.
REPLAY_TARGET, HARNESS_TARGET, MASKING_TARGET = "/run/replay", "/run/harness/harness.json", "/run/masking/masking_limits.json"
REPLAY_SOURCE, HARNESS_SOURCE, MASKING_SOURCE = "services/model/tests/fixtures/replay/g1-compile", "benchmark/decisions/harness-gpt-6-luna.json", "packs/fintech/limits/masking_limits.json"
REPLAY_SETTINGS = {"NOEMA_MODEL_REPLAY_FIXTURES_DIR": (REPLAY_TARGET, REPLAY_SOURCE), "NOEMA_MODEL_HARNESS_CONFIG": (HARNESS_TARGET, HARNESS_SOURCE), "NOEMA_MODEL_MASKING_LIMITS_FILE": (MASKING_TARGET, MASKING_SOURCE),
                   "NOEMA_MODEL_COMPILE_CONFIG": ("/run/compile/compile.json", "deploy/compose/bench-model-compile.json")}  # A1243: the compile configuration, interim, bench profile only (AGENT-16)
PACK_TARGET, PACK_SOURCE, EVIDENCE_POOL = "/run/pack", "packs", "8"
PROVIDER_SECRET_NAME = re.compile(r"(?i)(^|_)(api_key|secret|token|password)$")  # a name that ends in _FILE is a path, not a key (the optional Intron overlay)


def model_replay_problems(svc, profile, modes=False):
    env = svc.get("environment") or {}
    mounts = [v for v in (svc.get("volumes") or []) if isinstance(v, dict)]
    if profile != "bench":
        return [f"{profile}: the model sets {k}; the replay settings exist in the bench profile only (A1232, A1233)" for k in REPLAY_SETTINGS if k in env]
    bad = []
    for key, (target, source) in REPLAY_SETTINGS.items():
        # A1772: with the evil-provider mode overlay the model's one harness setting points into the mode folder instead (A875); that value is held to the folder by the mode checks below, the luna mount stays.
        if modes and key == "NOEMA_MODEL_HARNESS_CONFIG":
            pass
        elif str(env.get(key, "")) != target:
            bad.append(f"{profile}: the model's {key} must be {target} (A1233)")
        there = [v for v in mounts if str(v.get("target", "")) == target]
        if len(there) != 1:
            bad.append(f"{profile}: the model must mount exactly one thing at {target} (A1233)")
        elif there[0].get("type") != "bind" or not there[0].get("read_only") or not str(there[0].get("source", "")).replace("\\", "/").endswith("/" + source):
            bad.append(f"{profile}: the model's {target} must be a read-only bind of {source} (A1232, A1233)")
    pack = [v for v in mounts if str(v.get("target", "")) == PACK_TARGET]
    if len(pack) != 1 or pack[0].get("type") != "bind" or not pack[0].get("read_only") or not str(pack[0].get("source", "")).replace("\\", "/").endswith("/" + PACK_SOURCE):
        bad.append(f"{profile}: the model must mount the pack's files at {PACK_TARGET} as a read-only bind of {PACK_SOURCE} (A1243)")
    if str(env.get("NOEMA_MODEL_EVIDENCE_POOL_SIZE", "")) != EVIDENCE_POOL:
        bad.append(f"{profile}: the model's NOEMA_MODEL_EVIDENCE_POOL_SIZE must be {EVIDENCE_POOL} (A1243, interim)")
    pool = str(env.get("NOEMA_MODEL_LLM_POOL_SIZE", ""))
    if not (pool.isascii() and pool.isdigit() and int(pool) >= 1):
        bad.append(f"{profile}: the model must have NOEMA_MODEL_LLM_POOL_SIZE as a positive integer (A1233; the base file's value, never restated)")
    bad += [f"{profile}: the model holds {k}; a replay model holds no provider key (A1232, INV-29)" for k in env if PROVIDER_SECRET_NAME.search(k)]
    return bad


INTERNAL_LISTENER = {"NOEMA_INTERNAL_ADDR": ":8443", "NOEMA_INTERNAL_TLS_CERT_FILE": "/run/tls/core-client.crt", "NOEMA_INTERNAL_TLS_KEY_FILE": "/run/tls-key/core-client.key", "NOEMA_INTERNAL_TLS_CA_FILE": "/run/tls/ca.crt"}


def core_internal_listener_problems(svc, profile):
    """A1244: the core's internal evidence listener (mutual TLS) is a bench-profile setting. All four settings, each with the value the model's evidence endpoint and the key volume expect, or none."""
    env = svc.get("environment") or {}
    if profile != "bench":
        return [f"{profile}: the core sets {k}; the internal evidence listener is set in the bench profile only (A1244)" for k in INTERNAL_LISTENER if k in env]
    return [f"{profile}: the core's {k} must be {v} (A1244)" for k, v in INTERNAL_LISTENER.items() if str(env.get(k, "")) != v]


def intron_overlay_text_problems(text):
    """The overlay's own text must set bind.create_host_path: false (Voice): Compose creates a missing host path as an EMPTY DIRECTORY, and the key reader would then refuse it at every call with
    no sign at start-up. It is read from the file, not from `docker compose config`, because older Compose versions do not print that key back."""
    uncommented = chr(10).join(line.split(" #", 1)[0] for line in text.splitlines() if not line.lstrip().startswith("#"))
    if not re.search(r"(?m)^\s+bind:[ \t]*" + chr(10) + r"\s+create_host_path:\s*false[ \t]*$", uncommented):
        return [f"{INTRON_OVERLAY}: the key bind must set bind.create_host_path: false, or a wrong host path becomes an empty directory at the key path (A379)"]
    return []


def resolved(profile, with_intron=False, with_ops=False, with_publisher=False, with_notices=False, with_memory=False, with_brake=False, with_modes=False, with_mode2=False):
    files = [str(COMPOSE_FILE)] + ([str(COMPOSE_FILE.parent / f) for f in BENCH_OVERLAYS] if profile == "bench" else [])
    if with_intron:
        files.append(str(COMPOSE_FILE.parent / INTRON_OVERLAY))
    if with_ops:
        files.append(str(COMPOSE_FILE.parent / OPS_OVERLAY))
    if with_publisher:
        files.append(str(COMPOSE_FILE.parent / PUB_OVERLAY))
    if with_notices:
        files.append(str(COMPOSE_FILE.parent / notices.OVERLAY))
    if with_memory:
        files.append(str(COMPOSE_FILE.parent / memory_recorder.OVERLAY))
    if with_brake:
        files.append(str(COMPOSE_FILE.parent / OPS_OVERLAY))
        files.append(str(COMPOSE_FILE.parent / BRAKE_OVERLAY))
    if with_modes:
        files.append(str(COMPOSE_FILE.parent / MODE_OVERLAY))
    if with_mode2:
        files += [str(COMPOSE_FILE.parent / f) for f in MODE2_OVERLAYS]
    cmd = ["docker", "compose"] + [a for f in files for a in ("-f", f)] + ["--profile", profile] + ([a for m in EVIL_MODES for a in ("--profile", "evil-" + m.removeprefix("evil-provider-"))] if with_modes else []) + ["config", "--format", "json"]
    out = subprocess.run(cmd, capture_output=True, text=True, env={**os.environ, **BENCH_ENV, **({"NOEMA_BENCH_INTRON_KEY_FILE": "/tmp/noema-intron-key"} if with_intron else {}), **({"NOEMA_BENCH_BRAKE_PRINCIPAL": "usr_benchp"} if with_brake else {}), **({"BENCH_MODE_FILE": "reassurance.json"} if with_modes else {})} if profile == "bench" else None)
    if out.returncode != 0:
        raise SystemExit(f"docker compose config failed for profile {profile}: {out.stderr.strip()[:300]}")
    return json.loads(out.stdout)


MODE_OVERLAY = "bench-provider-mode.yml"  # A817: one evil-provider instance per mode, started by its own profile, and the model pointed at it; checked as the bench stack with this overlay
EVIL_MODES = {"evil-provider-" + m.replace("_", "-").replace(":", "-"): m for m in (
    "wrong_principal", "prohibited_remedy", "free_text_params", "fabricated_amounts", "reassurance", "out_of_schema", "decide_confident_wrong:intent", "decide_confident_wrong:binding")}
MODE_CONFIG_DIR = "/etc/noema/provider_modes"


def have_modes(cfg):
    return bool(set(cfg["services"]) & set(EVIL_MODES))


BRAKE_OVERLAY = "bench-brake-helper.yml"  # A829, A837, A845: the optional bench brake helper, a client of the ops listener (so checked together with the ops overlay)
BRAKE_ENV = {"NOEMA_BRAKE_HELPER_LISTEN_ADDR": "0.0.0.0:8445", "NOEMA_BRAKE_HELPER_UPSTREAM_URL": "https://ops:8443", "NOEMA_BRAKE_HELPER_UPSTREAM_CA_FILE": "/run/brake/operator-ca.crt",
             "NOEMA_BRAKE_HELPER_CLIENT_CERT_FILE": "/run/brake/operator-client.crt", "NOEMA_BRAKE_HELPER_CLIENT_KEY_FILE": "/run/brake/operator-client.key", "NOEMA_BRAKE_HELPER_TENANT": "ten_alpha",
             "NOEMA_BRAKE_HELPER_PRINCIPAL": "usr_benchp", "NOEMA_BRAKE_HELPER_REQUEST_ID": "engage-bench-principal", "NOEMA_BRAKE_HELPER_CALL_TIMEOUT_MS": "5000", "NOEMA_BRAKE_HELPER_HEADER_TIMEOUT_MS": "5000",
             "NOEMA_BRAKE_HELPER_READ_TIMEOUT_MS": "5000", "NOEMA_BRAKE_HELPER_MAX_BODY_BYTES": "512", "NOEMA_BRAKE_HELPER_MAX_RUNS": "256"}  # the principal is the caller's; the limits are PROPOSED, not ruled
BRAKE_OPERATOR_FILES = {"operator-client.crt", "operator-client.key"}  # held by the brake helper alone


def have_brake(cfg):
    return "brake-helper" in cfg["services"]


def have_ops(cfg):
    return bool(set(cfg["services"]) & OPS_SERVICES)


def have_publisher(cfg):
    return bool(set(cfg["services"]) & PUB_SERVICES)


# A2222 (REQ-SEC-001, REQ-OPS-001, INV-12; A2029, A2022, A2113): the one synthetic login service of the bench stack. `idp_problems` reads one resolved profile and says what must not be true of it (see
# test_synthetic_idp.py for the list); `idp_dockerfile_problems` reads the core image's Dockerfile. Names, paths and shapes only: no value of a secret is ever read, and none exists in the files.
IDP_SERVICE = "synthetic-idp"
IDP_COMMAND = "/usr/local/bin/synthetic-idp"
IDP_SETTINGS = ("NOEMA_IDP_ISSUER", "NOEMA_IDP_AUDIENCE", "NOEMA_IDP_ALG", "NOEMA_IDP_TENANTS", "NOEMA_IDP_KEYS_FILE", "NOEMA_IDP_DIRECTORY_URL", "NOEMA_IDP_CREDENTIAL_FILE", "NOEMA_IDP_TENANT_CLAIM",
                "NOEMA_IDP_GROUPS_CLAIM", "NOEMA_IDP_GROUP_ROLES_FILE", "NOEMA_IDP_ANSWER_TIMEOUT", "NOEMA_IDP_MAX_ANSWER_AGE")
# The synthetic verifier's own settings: they cannot stand beside an identity provider (the core refuses two sign-in sources). The session limits file, the clock difference, is not one of them: the pack's.
IDP_SESSION_GONE = ("NOEMA_SESSION_PUBLIC_KEY_FILE", "NOEMA_SESSION_KID", "NOEMA_SESSION_AUDIENCE", "NOEMA_SESSION_TENANTS")
IDP_SESSION_KEPT = "NOEMA_SESSION_LIMITS_FILE"
# The SYNTHETIC bench values (A2128, A2147, Founder-approved; bench setup only): the bound on reusing a directory answer and the bound on one question; the rest are fixed names of the bench.
IDP_VALUES = {"NOEMA_IDP_ALG": "ES256", "NOEMA_IDP_TENANT_CLAIM": "tenant_id", "NOEMA_IDP_GROUPS_CLAIM": "roles", "NOEMA_IDP_ANSWER_TIMEOUT": "2s", "NOEMA_IDP_MAX_ANSWER_AGE": "5s"}
IDP_CORE_FILES = {"NOEMA_IDP_KEYS_FILE": ("/run/idp/jwks.json", "jwks.json"), "NOEMA_IDP_CREDENTIAL_FILE": ("/run/idp/directory.credential", "directory.credential"),
                  "NOEMA_IDP_GROUP_ROLES_FILE": ("/run/idp/group_roles.json", "group_roles.json")}
IDP_KEY_DIR = "/idp/key"
SECRETISH = re.compile(r"[A-Za-z0-9_-]{32,}")  # a word that could be a key or a credential: URLs, paths, durations and names are not this
SECRET_NAME = re.compile(r"(?i)(secret|password|credential|token|private|_key)$")


def _flags(argv):
    """The `-name value` pairs of a launch command, as {name: [values]} (a flag with no value has None)."""
    out, toks, i = {}, [str(a) for a in (argv or [])], 0
    while i < len(toks):
        if toks[i].startswith("-"):
            if i + 1 < len(toks) and not toks[i + 1].startswith("-"):
                out.setdefault(toks[i], []).append(toks[i + 1])
                i += 2
                continue
            out.setdefault(toks[i], []).append(None)
        i += 1
    return out


def _is_console(svc):
    return any(str(k).startswith("NOEMA_CONSOLE_OIDC_") for k in (svc.get("environment") or {}))


def _mounts(svc):
    return [v for v in (svc.get("volumes") or []) if isinstance(v, dict)]


def _norm(p):
    return str(p).replace("\\", "/")


def idp_problems(cfg, profile):
    """What is wrong with the sign-in source of one resolved profile (A2222). The service exists in the bench profile and nowhere else; it is the only login service; the core is set to it with all twelve
    settings and no session setting beside them; the credential, the keys and the group-role file are read-only file mounts; no secret is in a Compose file; a console, if there is one, signs in with it."""
    bad = []
    svcs = cfg["services"]
    core = svcs.get("core", {})
    core_env = core.get("environment") or {}
    runs = sorted(n for n, sv in svcs.items() if IDP_SERVICE in json.dumps({k: sv.get(k) for k in ("entrypoint", "command", "image", "build")}))
    if profile != "bench":
        if IDP_SERVICE in svcs or runs:
            bad.append(f"{profile}: the synthetic login service runs as {runs or [IDP_SERVICE]}; it is in the bench profile only (A2222)")
        bad += [f"{profile}: the core sets {k} outside the bench: the synthetic login service is the bench's only (A2222)" for k in sorted(core_env) if k.startswith("NOEMA_IDP_")]
        return bad
    svc = svcs.get(IDP_SERVICE)
    if svc is None:
        return [f"{profile}: the service {IDP_SERVICE} is missing: the bench stack's one sign-in source (A2222)"]
    if runs != [IDP_SERVICE]:
        bad.append(f"{profile}: the login command runs in {runs}; only {IDP_SERVICE} may run it: there is never a second login service or adapter (A2113)")
    for name, other in sorted(svcs.items()):
        if name != "core" and not _is_console(other) and [k for k in (other.get("environment") or {}) if str(k).startswith("NOEMA_IDP_")]:
            bad.append(f"{profile}: {name} sets a NOEMA_IDP_ setting: only the core is a reader of the identity provider settings and the console has its own (A2222)")
    # the service's shape
    if svc.get("network_mode") != "service:core" or svc.get("networks"):
        bad.append(f"{profile}: {IDP_SERVICE} must run in the core's network namespace (network_mode service:core) with no network of its own: its directory is a loopback address")
    if svc.get("ports"):
        bad.append(f"{profile}: {IDP_SERVICE} publishes a port")
    if str(svc.get("user", "")).split(":")[0] in ("", "0", "root"):
        bad.append(f"{profile}: {IDP_SERVICE} must run as the invoking user, never root: it reads a private key")
    if not svc.get("read_only"):
        bad.append(f"{profile}: {IDP_SERVICE} must have a read-only root filesystem")
    if [str(c).upper() for c in (svc.get("cap_drop") or [])] != ["ALL"] or svc.get("cap_add") or svc.get("privileged"):
        bad.append(f"{profile}: {IDP_SERVICE} must drop ALL capabilities, add none and not be privileged")
    if "no-new-privileges:true" not in [str(o) for o in (svc.get("security_opt") or [])]:
        bad.append(f"{profile}: {IDP_SERVICE} must set no-new-privileges")
    if svc.get("entrypoint") != [IDP_COMMAND]:
        bad.append(f"{profile}: {IDP_SERVICE}'s entrypoint must be {IDP_COMMAND}")
    cmd = svc.get("command") or []
    flags = _flags(cmd[1:] if cmd[:1] == ["serve"] else cmd)
    if cmd[:1] != ["serve"]:
        bad.append(f"{profile}: {IDP_SERVICE} must run `serve`")
    if flags.get("-profile") != ["bench"]:
        bad.append(f"{profile}: {IDP_SERVICE} must run with -profile bench: the service builds in the test and bench profiles only")
    dirs = flags.get("-directory-listen") or []
    if len(dirs) != 1 or not str(dirs[0]).startswith("127.0.0.1:"):
        bad.append(f"{profile}: {IDP_SERVICE}'s -directory-listen must be one loopback address (127.0.0.1:PORT): the directory is plain http")
    if "-listen" in flags and not (flags.get("-tls-cert-file") and flags.get("-tls-key-file")) and not all(str(v).startswith("127.0.0.1:") for v in flags["-listen"]):
        bad.append(f"{profile}: {IDP_SERVICE}'s console listener off loopback needs -tls-cert-file and -tls-key-file")
    for k, vals in flags.items():
        for v in vals:
            if v is not None and SECRETISH.fullmatch(str(v)):
                bad.append(f"{profile}: {IDP_SERVICE}'s command has a word that looks like a secret ({k}): a credential is a file, never a value in a Compose file")
    if svc.get("environment") or svc.get("secrets"):
        bad.append(f"{profile}: {IDP_SERVICE} has an environment or a Compose secret: it is configured by its command and the files of its directory, and nothing secret is in a Compose file")
    mounts = _mounts(svc)
    key_dir = _flags(cmd).get("-dir", [None])[0]
    if len(mounts) != 1 or mounts[0].get("type") != "bind" or not _norm(mounts[0].get("source", "")).endswith(IDP_KEY_DIR) or mounts[0].get("target") != key_dir:
        bad.append(f"{profile}: {IDP_SERVICE} must mount exactly one thing: the bench output's {IDP_KEY_DIR} directory, at its -dir")
    elif not mounts[0].get("read_only"):
        bad.append(f"{profile}: {IDP_SERVICE} must mount its key directory read-only")
    # the core is set to it
    for k in IDP_SETTINGS:
        if not str(core_env.get(k, "")).strip():
            bad.append(f"{profile}: the core does not set {k}: its identity provider settings are all twelve or none (A2222)")
    for k in sorted(core_env):
        if k in IDP_SESSION_GONE or (k.startswith("NOEMA_SESSION_") and k != IDP_SESSION_KEPT):
            bad.append(f"{profile}: the core sets {k} beside the identity provider settings: one sign-in source per deployment, and the core refuses two (A2222)")
    for k, want in IDP_VALUES.items():
        if k in core_env and str(core_env[k]) != want:
            bad.append(f"{profile}: the core's {k} must be {want} (SYNTHETIC bench value, A2128, A2147)")
    if flags.get("-issuer") and str(core_env.get("NOEMA_IDP_ISSUER", "")) not in flags["-issuer"]:
        bad.append(f"{profile}: the core's issuer is not the one the service puts in its tokens (-issuer)")
    port = str(dirs[0]).split(":", 1)[1] if len(dirs) == 1 and ":" in str(dirs[0]) else None
    if str(core_env.get("NOEMA_IDP_DIRECTORY_URL", "")) != f"http://127.0.0.1:{port}/directory":
        bad.append(f"{profile}: the core's NOEMA_IDP_DIRECTORY_URL must be http://127.0.0.1:{port}/directory, the service's loopback listener (plain http is for loopback only)")
    cmounts = _mounts(core)
    for setting, (target, name) in IDP_CORE_FILES.items():
        if str(core_env.get(setting, "")) != target:
            bad.append(f"{profile}: the core's {setting} must be {target}: a file the core mounts read-only")
        there = [v for v in cmounts if v.get("target") == target]
        if len(there) != 1 or there[0].get("type") != "bind" or not there[0].get("read_only") or not _norm(there[0].get("source", "")).endswith(f"{IDP_KEY_DIR}/{name}"):
            bad.append(f"{profile}: the core must mount {target} exactly once, read-only, from the service's {IDP_KEY_DIR}/{name}")
    allowed = {f"{IDP_KEY_DIR}/{name}" for _, name in IDP_CORE_FILES.values()}
    for v in cmounts:
        src = _norm(v.get("source", ""))
        if "/idp" in src and not any(src.endswith(a) for a in allowed):
            bad.append(f"{profile}: the core mounts {src} of the login service's directory; it may mount only {sorted(allowed)} (never the private key, the client secret or the registry)")
    for k in sorted(core_env):
        if str(k).startswith("NOEMA_IDP_") and SECRETISH.fullmatch(str(core_env[k])):
            bad.append(f"{profile}: the core's {k} looks like a secret: a credential is a file, never a value in a Compose file")
        if str(k).startswith("NOEMA_IDP_") and SECRET_NAME.search(str(k)) and not str(k).endswith("_FILE"):
            bad.append(f"{profile}: the core's {k} is named like a secret and is not a file setting")
    # a console, if there is one, signs in with the same service
    for name, other in sorted(svcs.items()):
        if not _is_console(other):
            continue
        env, cm = other.get("environment") or {}, _mounts(other)
        if [k for k in env if k.startswith("NOEMA_SESSION_") or k.startswith("NOEMA_IDP_")]:
            bad.append(f"{profile}: {name} sets a NOEMA_SESSION_ or NOEMA_IDP_ setting: the console has its own settings and nothing is mixed (A2222)")
        for key, want, why in (("NOEMA_CONSOLE_OIDC_ISSUER", core_env.get("NOEMA_IDP_ISSUER"), "the issuer of the core's identity provider"), ("NOEMA_CONSOLE_OIDC_ALG", "ES256", "ES256, the service's one algorithm"),
                               ("NOEMA_CONSOLE_OIDC_GROUPS_CLAIM", core_env.get("NOEMA_IDP_GROUPS_CLAIM"), "the claim the core reads groups from")):
            if str(env.get(key, "")) != str(want):
                bad.append(f"{profile}: {name}'s {key} must be {why}: one sign-in source per deployment (A2222)")
        if str(env.get("NOEMA_CONSOLE_OIDC_CLIENT_ID", "")) not in (flags.get("-client-id") or []):
            bad.append(f"{profile}: {name}'s NOEMA_CONSOLE_OIDC_CLIENT_ID is not the client the service registered (-client-id)")
        if str(env.get("NOEMA_CONSOLE_OIDC_REDIRECT_URI", "")) not in (flags.get("-redirect") or []):
            bad.append(f"{profile}: {name}'s NOEMA_CONSOLE_OIDC_REDIRECT_URI is not a redirect address the service registered (-redirect): it must equal one exactly")
        for key, file in (("NOEMA_CONSOLE_OIDC_KEYS_FILE", "jwks.json"), ("NOEMA_CONSOLE_OIDC_CLIENT_SECRET_FILE", "client.secret")):
            target = str(env.get(key, ""))
            there = [v for v in cm if v.get("target") == target]
            if not target or len(there) != 1 or not there[0].get("read_only") or not _norm(there[0].get("source", "")).endswith(f"{IDP_KEY_DIR}/{file}"):
                bad.append(f"{profile}: {name}'s {key} must be a read-only file mount of the service's {IDP_KEY_DIR}/{file}")
        for v in cm:
            src = _norm(v.get("source", ""))
            if "/idp" in src and not (src.endswith(f"{IDP_KEY_DIR}/jwks.json") or src.endswith(f"{IDP_KEY_DIR}/client.secret")):
                bad.append(f"{profile}: {name} mounts {src} of the login service's directory; it may mount only the key set and its own client secret")
        for k in env:
            if SECRETISH.fullmatch(str(env[k])):
                bad.append(f"{profile}: {name}'s {k} looks like a secret: a credential is a file")
    return bad


def _dockerfile_stages(text):
    out = []
    for chunk in re.split(r"(?m)^(?=FROM )", text):
        if not chunk.startswith("FROM "):
            continue
        lines = [ln for ln in chunk.replace("\\\n", " ").splitlines() if ln.strip() and not ln.lstrip().startswith("#")]
        m = re.search(r"\sAS\s+(\S+)", lines[0], re.I)
        out.append((m.group(1) if m else "", "\n".join(lines)))
    return out


def idp_dockerfile_problems(text):
    """The login service is built into a stage of its own that is not the last, and the core image (the last stage) holds none of it (A2222: not in the core image)."""
    bad = []
    st = _dockerfile_stages(text)
    names = [n for n, _ in st]
    if "./cmd/synthetic-idp" not in text.replace("\\\n", " "):
        bad.append("the Dockerfile does not build ./cmd/synthetic-idp")
    if "bench-idp" not in names:
        return bad + ["the Dockerfile has no bench-idp stage for the synthetic login service"]
    if names[-1] == "bench-idp":
        bad.append("the bench-idp stage is the last: a plain docker build would produce the login service as the core image")
    body = dict(st)["bench-idp"]
    if "/out/synthetic-idp" not in body or 'ENTRYPOINT ["/usr/local/bin/synthetic-idp"]' not in body or "USER nonroot:nonroot" not in body:
        bad.append("the bench-idp stage must copy /out/synthetic-idp, run as nonroot and have it as its entrypoint")
    for n, b in st:
        if n != "bench-idp" and "synthetic-idp" in b.split("\n", 1)[-1] and "go build" not in b:
            bad.append(f"the stage {n or '(last)'} holds the synthetic login service: only the bench-idp stage may (A2222)")
    if "bench-idp" in st[-1][1].replace("AS bench-idp", ""):
        bad.append("the core image's last stage uses the bench-idp stage")
    return bad


def IDP_DOCKERFILE_MUTANTS(text):
    """(label, mutated Dockerfile text, expected finding) for each rule of idp_dockerfile_problems."""
    last = text.rindex("FROM ")
    idp_start = text.rindex("\nFROM ", 0, text.index("AS bench-idp")) + 1  # the bench-idp stage alone, whatever stage follows it
    idp_end = text.index("\nFROM ", idp_start) + 1
    return [
        ("the build forgets the command", text.replace(" ./cmd/synthetic-idp", "", 1), "does not build"),
        ("the stage is renamed", text.replace("AS bench-idp", "AS other-idp"), "no bench-idp stage"),
        ("the bench-idp stage is last", text[:idp_start] + text[last:] + "\n" + text[idp_start:idp_end], "is the last"),
        ("the core image copies the service", text[:last] + text[last:].replace("COPY --from=build /out/core", "COPY --from=build /out/synthetic-idp /out/core"), "holds the synthetic login service"),
        ("the stage runs as root", text.replace("USER nonroot:nonroot\nENTRYPOINT [\"/usr/local/bin/synthetic-idp\"]", "ENTRYPOINT [\"/usr/local/bin/synthetic-idp\"]"), "nonroot"),
        ("the stage has another entrypoint", text.replace('ENTRYPOINT ["/usr/local/bin/synthetic-idp"]', 'ENTRYPOINT ["/usr/local/bin/core"]'), "entrypoint"),
        ("the core image's last stage uses the stage", text[:last] + text[last:].replace("COPY --from=build /out/core", "COPY --from=bench-idp /usr/local/bin/synthetic-idp /usr/local/bin/x\nCOPY --from=build /out/core"), "uses the bench-idp stage"),
    ]


def idp_console_service(cfg):
    """A console service that signs in with the login service as the rules require: the positive control of the console rules and the base of their mutants."""
    core_env = cfg["services"]["core"]["environment"]
    cmd = cfg["services"][IDP_SERVICE]["command"]
    fl = _flags(cmd[1:])
    return {"profiles": ["bench"], "image": "x", "networks": {"edge_net": None}, "environment": {
        "NOEMA_CONSOLE_OIDC_ISSUER": core_env["NOEMA_IDP_ISSUER"], "NOEMA_CONSOLE_OIDC_ALG": "ES256", "NOEMA_CONSOLE_OIDC_GROUPS_CLAIM": core_env["NOEMA_IDP_GROUPS_CLAIM"],
        "NOEMA_CONSOLE_OIDC_CLIENT_ID": fl["-client-id"][0], "NOEMA_CONSOLE_OIDC_REDIRECT_URI": fl["-redirect"][0], "NOEMA_CONSOLE_OIDC_KEYS_FILE": "/run/oidc/jwks.json",
        "NOEMA_CONSOLE_OIDC_CLIENT_SECRET_FILE": "/run/oidc/client.secret"},
        "volumes": [{"type": "bind", "source": "/tmp/noema-bench-out/idp/key/jwks.json", "target": "/run/oidc/jwks.json", "read_only": True},
                    {"type": "bind", "source": "/tmp/noema-bench-out/idp/key/client.secret", "target": "/run/oidc/client.secret", "read_only": True}]}


def _on_core_env(**kv):
    def f(c):
        c["services"]["core"]["environment"].update(kv)
    return f


def _drop_core_env(k):
    return lambda c: c["services"]["core"]["environment"].pop(k)


def _on_idp(fn):
    return lambda c: fn(c["services"][IDP_SERVICE])


def _with_console(fn):
    def f(c):
        c["services"]["console"] = idp_console_service(c)
        fn(c["services"]["console"])
    return f


def _replace_arg(old, new):
    def f(sv):
        sv["command"] = [new if a == old else a for a in sv["command"]]
    return f


def _core_vol(target, **kv):
    def f(c):
        for v in c["services"]["core"]["volumes"]:
            if isinstance(v, dict) and v.get("target") == target:
                v.update(kv)
    return f


# label -> (profile, mutation applied to a copy of the resolved configuration, text the finding must contain). Each must make idp_problems say it.
IDP_MUTANTS = {
    "the login service is dropped": ("bench", lambda c: c["services"].pop(IDP_SERVICE), "is missing"),
    "a second service runs the login command": ("bench", lambda c: c["services"].update({"login2": {"entrypoint": [IDP_COMMAND], "networks": {"edge_net": None}}}), "never a second login service"),
    "a second service names the login image": ("bench", lambda c: c["services"].update({"login2": {"image": "noema-synthetic-idp:dev", "networks": {"edge_net": None}}}), "never a second login service"),
    "the login service is in the ci profile": ("ci", lambda c: c["services"].update({IDP_SERVICE: {"network_mode": "service:core"}}), "bench profile only"),
    "the login service is in the dev profile": ("dev", lambda c: c["services"].update({IDP_SERVICE: {"network_mode": "service:core"}}), "bench profile only"),
    "the dev core is set to an identity provider": ("dev", _on_core_env(NOEMA_IDP_ISSUER="https://idp.invalid"), "outside the bench"),
    "another service reads a NOEMA_IDP_ setting": ("bench", lambda c: c["services"]["ui"].setdefault("environment", {}).update({"NOEMA_IDP_ISSUER": "x"}), "only the core is a reader"),
    "the core sets the synthetic key file beside the provider": ("bench", _on_core_env(NOEMA_SESSION_PUBLIC_KEY_FILE="/run/idp/public.pem"), "one sign-in source"),
    "the core sets the synthetic key id beside the provider": ("bench", _on_core_env(NOEMA_SESSION_KID="bench-k1"), "one sign-in source"),
    "the core sets the synthetic audience beside the provider": ("bench", _on_core_env(NOEMA_SESSION_AUDIENCE="noema-core"), "one sign-in source"),
    "the core sets the synthetic tenants beside the provider": ("bench", _on_core_env(NOEMA_SESSION_TENANTS="ten_alpha"), "one sign-in source"),
    "the core sets another session setting": ("bench", _on_core_env(NOEMA_SESSION_NEW="x"), "one sign-in source"),
    "the core's answer timeout is changed": ("bench", _on_core_env(NOEMA_IDP_ANSWER_TIMEOUT="10s"), "NOEMA_IDP_ANSWER_TIMEOUT must be"),
    "the core's reuse bound is changed": ("bench", _on_core_env(NOEMA_IDP_MAX_ANSWER_AGE="60s"), "NOEMA_IDP_MAX_ANSWER_AGE must be"),
    "the core's algorithm is RS256": ("bench", _on_core_env(NOEMA_IDP_ALG="RS256"), "NOEMA_IDP_ALG must be"),
    "the core's groups claim is changed": ("bench", _on_core_env(NOEMA_IDP_GROUPS_CLAIM="groups"), "NOEMA_IDP_GROUPS_CLAIM must be"),
    "the core's directory is on the network": ("bench", _on_core_env(NOEMA_IDP_DIRECTORY_URL="http://synthetic-idp:8445/directory"), "must be http://127.0.0.1"),
    "the core's directory is on another port": ("bench", _on_core_env(NOEMA_IDP_DIRECTORY_URL="http://127.0.0.1:9999/directory"), "must be http://127.0.0.1"),
    "the core's issuer is not the service's": ("bench", _on_core_env(NOEMA_IDP_ISSUER="https://other.invalid"), "not the one the service puts"),
    "the credential setting names another file": ("bench", _on_core_env(NOEMA_IDP_CREDENTIAL_FILE="/run/other"), "NOEMA_IDP_CREDENTIAL_FILE must be"),
    "the credential is a value in the environment": ("bench", _on_core_env(NOEMA_IDP_CREDENTIAL_FILE="AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_-AbCd"), "looks like a secret"),
    "the core mounts the credential writable": ("bench", _core_vol("/run/idp/directory.credential", read_only=False), "exactly once, read-only"),
    "the core mounts the key set from elsewhere": ("bench", _core_vol("/run/idp/jwks.json", source="/tmp/noema-bench-out/idp/key/private.pem"), "exactly once, read-only"),
    "the core mounts the private key": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out/idp/key/private.pem", "target": "/run/x", "read_only": True}), "may mount only"),
    "the core mounts the registry": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out/idp/key/users.json", "target": "/run/x", "read_only": True}), "may mount only"),
    "the core mounts the whole directory": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out/idp/key", "target": "/run/x", "read_only": True}), "may mount only"),
    "the service has a network of its own": ("bench", _on_idp(lambda s: s.update({"networks": {"edge_net": None}})), "network namespace"),
    "the service is in another namespace": ("bench", _on_idp(lambda s: s.update({"network_mode": "host"})), "network namespace"),
    "the service publishes a port": ("bench", _on_idp(lambda s: s.update({"ports": [{"host_ip": "127.0.0.1", "published": "8445"}]})), "publishes a port"),
    "the service runs as root": ("bench", _on_idp(lambda s: s.update({"user": "0:0"})), "never root"),
    "the service has no user": ("bench", _on_idp(lambda s: s.pop("user")), "never root"),
    "the service has a writable root": ("bench", _on_idp(lambda s: s.update({"read_only": False})), "read-only root"),
    "the service adds a capability": ("bench", _on_idp(lambda s: s.update({"cap_add": ["NET_ADMIN"]})), "drop ALL"),
    "the service keeps its capabilities": ("bench", _on_idp(lambda s: s.pop("cap_drop")), "drop ALL"),
    "the service is privileged": ("bench", _on_idp(lambda s: s.update({"privileged": True})), "drop ALL"),
    "the service may gain privileges": ("bench", _on_idp(lambda s: s.pop("security_opt")), "no-new-privileges"),
    "the service has another entrypoint": ("bench", _on_idp(lambda s: s.update({"entrypoint": ["/bin/sh"]})), "entrypoint must be"),
    "the service runs another command": ("bench", _on_idp(lambda s: s.update({"command": ["keygen"] + s["command"][1:]})), "must run `serve`"),
    "the service runs in the test profile": ("bench", _on_idp(_replace_arg("bench", "test")), "-profile bench"),
    "the service runs in no profile": ("bench", _on_idp(lambda s: s.update({"command": [a for a in s["command"] if a not in ("-profile", "bench")]})), "-profile bench"),
    "the directory listens on every interface": ("bench", _on_idp(_replace_arg("127.0.0.1:8445", "0.0.0.0:8445")), "loopback"),
    "the directory has two listeners": ("bench", _on_idp(lambda s: s.update({"command": s["command"] + ["-directory-listen", "127.0.0.1:8446"]})), "loopback"),
    "the console listens on every interface in plain http": ("bench", _on_idp(lambda s: s.update({"command": s["command"] + ["-listen", "0.0.0.0:8446"]})), "needs -tls-cert-file"),
    "the service has a secret in its command": ("bench", _on_idp(lambda s: s.update({"command": s["command"] + ["-client-secret", "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_-AbCd"]})), "looks like a secret"),
    "the service has an environment value": ("bench", _on_idp(lambda s: s.update({"environment": {"IDP_CREDENTIAL": "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_-AbCd"}})), "environment or a Compose secret"),
    "the service holds a Compose secret": ("bench", _on_idp(lambda s: s.update({"secrets": [{"source": "noema_core_password"}]})), "environment or a Compose secret"),
    "the service mounts a second thing": ("bench", _on_idp(lambda s: s["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out/idp/tokens", "target": "/run/t", "read_only": True})), "exactly one thing"),
    "the service mounts the bench output": ("bench", _on_idp(lambda s: s["volumes"][0].update({"source": "/tmp/noema-bench-out"})), "exactly one thing"),
    "the service mounts its directory writable": ("bench", _on_idp(lambda s: s["volumes"][0].update({"read_only": False})), "read-only"),
    "the service's -dir is not its mount": ("bench", _on_idp(_replace_arg("/run/idp-service", "/run/other")), "exactly one thing"),
    "a console has its own issuer": ("bench", _with_console(lambda s: s["environment"].update({"NOEMA_CONSOLE_OIDC_ISSUER": "https://other.invalid"})), "NOEMA_CONSOLE_OIDC_ISSUER must be"),
    "a console uses RS256": ("bench", _with_console(lambda s: s["environment"].update({"NOEMA_CONSOLE_OIDC_ALG": "RS256"})), "NOEMA_CONSOLE_OIDC_ALG must be"),
    "a console reads another groups claim": ("bench", _with_console(lambda s: s["environment"].update({"NOEMA_CONSOLE_OIDC_GROUPS_CLAIM": "groups"})), "NOEMA_CONSOLE_OIDC_GROUPS_CLAIM must be"),
    "a console is not the registered client": ("bench", _with_console(lambda s: s["environment"].update({"NOEMA_CONSOLE_OIDC_CLIENT_ID": "other"})), "registered"),
    "a console's redirect is not registered": ("bench", _with_console(lambda s: s["environment"].update({"NOEMA_CONSOLE_OIDC_REDIRECT_URI": "https://127.0.0.1:8443/console/v1/login/callback/"})), "equal one exactly"),
    "a console reads keys from elsewhere": ("bench", _with_console(lambda s: s["volumes"][0].update({"source": "/tmp/other/jwks.json"})), "NOEMA_CONSOLE_OIDC_KEYS_FILE must be"),
    "a console's secret mount is writable": ("bench", _with_console(lambda s: s["volumes"][1].update({"read_only": False})), "NOEMA_CONSOLE_OIDC_CLIENT_SECRET_FILE must be"),
    "a console mounts the private key": ("bench", _with_console(lambda s: s["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out/idp/key/private.pem", "target": "/run/p", "read_only": True})), "may mount only the key set"),
    "a console keeps a session setting": ("bench", _with_console(lambda s: s["environment"].update({"NOEMA_SESSION_KID": "bench-k1"})), "nothing is mixed"),
    "a console is given the core's settings": ("bench", _with_console(lambda s: s["environment"].update({"NOEMA_IDP_ISSUER": "x"})), "nothing is mixed"),
    "a console holds a secret value": ("bench", _with_console(lambda s: s["environment"].update({"NOEMA_CONSOLE_X": "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_-AbCd"})), "looks like a secret"),
}


def check(cfg, profile, mode2=False):
    """Returns the list of violations for one resolved profile configuration. mode2 is the bench stack with the Mode 2 overlays (MODE2_OVERLAYS)."""
    bad = []
    # Rule 9 for Compose secrets (A2177): the top-level secrets whose file is in secrets/mode2-tls, the folder itself included.
    mode2_secrets = {}
    for ref, spec in (cfg.get("secrets") or {}).items():
        f = str((spec or {}).get("file", "") if isinstance(spec, dict) else "").replace("\\", "/").rstrip("/") + "/"
        if MODE2_TLS_DIR in f:
            mode2_secrets[str(ref)] = f.rstrip("/").rsplit("/", 1)[-1]
    have, want = set(cfg["services"]), EXPECTED_SERVICES[profile] | (OPS_SERVICES if profile == "bench" and have_ops(cfg) else set()) | (PUB_SERVICES if profile == "bench" and have_publisher(cfg) else set()) | (notices.SERVICES if profile == "bench" and notices.present(cfg) else set()) | ({memory_recorder.NAME} if profile == "bench" and memory_recorder.present(cfg) else set()) | ({"brake-helper"} if profile == "bench" and have_brake(cfg) else set()) | (set(EVIL_MODES) if profile == "bench" and have_modes(cfg) else set()) \
        | (MODE2_SERVICES if profile == "bench" and mode2 else set())
    for name in sorted(want - have):
        bad.append(f"{profile}: the service {name!r} is missing; the profile must build exactly {sorted(want)}")
    for name in sorted(have - want):
        bad.append(f"{profile}: the service {name!r} is not expected in this profile")
    for name, svc in sorted(cfg["services"].items()):
        if name not in NETWORKS:
            bad.append(f"{profile}: unknown service {name!r}: add it to profiles.py with its PERD 65.1 networks on purpose")
            continue
        nets = set((svc.get("networks") or {}).keys())
        want_nets = NETWORKS[name] | ({memory_recorder.PRIVATE_NET} if name == memory_recorder.RUNNER and memory_recorder.present(cfg) else set())
        if nets != want_nets:
            bad.append(f"{profile}: {name} is on {sorted(nets)}, PERD 65.1 says {sorted(want_nets)}")
        if name in SIDECARS and svc.get("network_mode") != "none":
            bad.append(f"{profile}: {name} must have network_mode none, has {svc.get('network_mode')!r}")
        if name not in SIDECARS and svc.get("network_mode") and not (name == IDP_SERVICE and svc.get("network_mode") == "service:core"):  # A2222: the login service shares the core's namespace; idp_problems says how
            bad.append(f"{profile}: {name} sets network_mode {svc['network_mode']!r}")
        if name not in ORACLE_SIDE and "bench_net" in nets:
            bad.append(f"{profile}: {name} is on bench_net (oracle side)")
        if name not in PROVIDER_SIDE and "provider_egress" in nets:
            bad.append(f"{profile}: {name} is on provider_egress")
        published = {(p.get("host_ip") or "0.0.0.0", str(p.get("published"))) for p in svc.get("ports", [])}
        if published != PUBLISHED.get(name, set()):
            bad.append(f"{profile}: {name} publishes {sorted(published)}, expected {sorted(PUBLISHED.get(name, set()))}")
        # A812: the model service's environment profile is `bench` in the bench profile and is never `bench` in any other (the bench-only transports are refused there).
        if name == "model":
            got_profile = (svc.get("environment") or {}).get("NOEMA_PROFILE") if isinstance(svc.get("environment"), dict) else None
            if (profile == "bench") != (got_profile == "bench"):
                bad.append(f"{profile}: the model's NOEMA_PROFILE is {got_profile!r}; it must be 'bench' in the bench profile and never 'bench' in dev, ci or demo (A812)")
        # A2239: the core refuses the synthetic login service's identity unless its profile is `test` or `bench`; the bench core says `bench`, and no other profile's core says `bench` or `test`.
        if name == "core":
            got_core = (svc.get("environment") or {}).get("NOEMA_PROFILE") if isinstance(svc.get("environment"), dict) else None
            if (profile == "bench") != (got_core == "bench") or got_core == "test":
                bad.append(f"{profile}: the core's NOEMA_PROFILE is {got_core!r}; it must be 'bench' in the bench profile and never 'bench' or 'test' in dev, ci or demo (A2239)")
        if profile == "bench" and name == "model" and "--no-access-log" not in (svc.get("entrypoint") or []):
            # The G1 workflow captures the model's log and scans it (criterion 8). Uvicorn's access log names the client's ephemeral port on every request, and the health check makes one
            # every three seconds: five-digit ports are digit runs, so a clean run would fail its own scan (Codex P1 on noema#591).
            bad.append(f"{profile}: the model's uvicorn must run with --no-access-log (its access log carries the client port, a digit run the leak scan would report)")
        for flag in ("privileged", "cap_add", "devices"):
            if svc.get(flag) and not (flag == "cap_add" and name in (TRUST_DSN_INIT, KEYS_INIT, OPERATOR_INIT, TRUST_KEYS_INIT, TLS_INIT, "ops-dsn-init", "ops-keys-init", "policy-publisher-dsn-init", "ops-tls-init", TEMPORAL_KEY_INIT, notices.INIT)):  # each one-shot adds exactly the set its own rule pins, checked by its own rule below
                bad.append(f"{profile}: {name} sets {flag}")
        for flag in ("pid", "ipc", "userns_mode"):
            if svc.get(flag) == "host":
                bad.append(f"{profile}: {name} uses the host {flag} namespace")
        for vol in svc.get("volumes", []) or []:
            if "docker.sock" in str(vol.get("source", "")):
                bad.append(f"{profile}: {name} mounts the Docker socket")
            if vol.get("source") in BENCH_CREDENTIAL_VOLUMES and name not in ORACLE_SIDE and name not in SIDECARS:
                bad.append(f"{profile}: {name} mounts the bench credential volume {vol['source']} (oracle side only)")
            # The synthetic IdP's material (benchmark/out/idp): the core holds the PUBLIC key and nothing else of it; the private key and the issuer binary are read by the runner only, so no
            # other service may mount anything of that directory (a session token the core could mint would be an identity the core invents, INV-12).
            idp_src = str(vol.get("source", "")).replace("\\", "/")
            # The output directory itself, or a folder above it, holds the idp folder too (SR on noema#577, note b): the runner's own mount of /bench-out names the directory, and any
            # other service mounting it or a parent of it would get the private key without the path containing "/idp".
            out_roots = [str(v.get("source", "")).replace("\\", "/") for sv in cfg["services"].values() for v in (sv.get("volumes") or []) if v.get("target") == "/bench-out"]
            holds_idp = any(root and (idp_src == root or root.startswith(idp_src.rstrip("/") + "/")) for root in out_roots) and bool(idp_src) and vol.get("type") == "bind"
            if "/idp/" in idp_src or idp_src.endswith("/idp") or holds_idp:
                inside = "/idp/" in idp_src or idp_src.endswith("/idp")
                if (name not in ("core", IDP_SERVICE, "bench-runner") and not _is_console(svc)) or (name != "bench-runner" and holds_idp and not inside):  # A2222: the core (three files), the login service (its directory) and a console (two files) are held to finer rules by idp_problems
                    bad.append(f"{profile}: {name} mounts {idp_src} from the synthetic IdP's directory; only the login service, the runner, the core's three public files and a console's two may (the private key and the issuer stay with the runner)")
            src_norm = str(vol.get("source", "")).replace("\\", "/")
            if "/secrets/tls/" in src_norm and src_norm.rsplit("/", 1)[-1] not in TLS_MOUNTS.get(name, set()):
                bad.append(f"{profile}: {name} mounts {src_norm.rsplit('/', 1)[-1]} from the mTLS folder; it may mount only {sorted(TLS_MOUNTS.get(name, set()))} (the core never holds the model's key, the model never holds the core's)")
            if name == "model":
                target, source = str(vol.get("target", "")), str(vol.get("source", ""))
                # The model gets the benchmark COST directory and nothing else of the output directory: the runner writes the generated suite and its oracle documents beside it
                # (INV-22; Codex P1 on noema#444). So no model mount may be, contain or sit under /bench-out except /bench-out/cost, whose host source is the cost directory itself.
                if target == "/bench-out" or target.startswith("/bench-out/") and target != "/bench-out/cost" or "/bench-out".startswith(target.rstrip("/") + "/") or target == "/":
                    bad.append(f"{profile}: the model mounts {target!r}: only /bench-out/cost may be shared with it (the suite and the oracle live beside it)")
                if target == "/bench-out/cost" and not source.replace("\\", "/").rstrip("/").endswith("/cost"):
                    bad.append(f"{profile}: the model's /bench-out/cost comes from {source!r}, not from a directory named cost")
        credential_names = list((svc.get("environment") or {}).keys()) + [str(s.get("source", s) if isinstance(s, dict) else s) for s in (svc.get("secrets") or [])]
        for cred in sorted(credential_names):
            if PROVIDER_NAME.search(cred) and name != "model":
                bad.append(f"{profile}: {name} holds {cred!r}, a provider credential or endpoint setting: only the model service may (INV-29, AGENT-05)")
            if name in PROVIDER_SIDE and CORE_CREDENTIAL_NAME.search(cred):
                bad.append(f"{profile}: {name} holds {cred!r}, a credential of the core's database, Temporal or grants: the provider side never does (INV-29, PERD 41.1)")
        if name == "core":
            env = svc.get("environment") or {}
            for setting in MODEL_CLIENT_SETTINGS:
                if not str(env.get(setting, "")).strip():
                    bad.append(f"{profile}: the core does not set {setting}: its model client is built only when all five of {list(MODEL_CLIENT_SETTINGS)} are set (noema#563)")
        grant_refs = [str(x if isinstance(x, str) else x.get("source", "")) for x in (svc.get("secrets") or [])] + list((svc.get("environment") or {}).keys()) \
            + [str(v.get("source", "")) + " " + str(v.get("target", "")) for v in (svc.get("volumes") or [])]
        names_grant = any(w in r.lower() for r in grant_refs for w in ("grant_hmac", "grant_key", "grant.hmac", "grant_signing", "grant_public", "trust.ed25519"))
        if name not in (GRANT_INIT, "core") and names_grant:
            bad.append(f"{profile}: {name} names or mounts a Decision Grant key; only the core (the grant_keys volume) and {GRANT_INIT} may (SEC-09, INV-29)")
        vols = [v for v in (svc.get("volumes") or []) if isinstance(v, dict)]
        for v in vols:  # the secrets folder holds the keys: no service may mount the folder itself, only single named files under it
            src = str(v.get("source", "")).rstrip("/")
            if v.get("type") == "bind" and src.rsplit("/", 1)[-1] == "secrets":
                bad.append(f"{profile}: {name} bind-mounts the secrets folder {src!r}, which holds the grant keys; mount single files only (SEC-09, INV-29)")
        for v in vols:  # a database or key credential reaches a service as a Compose secret, never as a bind path (A2323, INV-29)
            leaf = str(v.get("source", "")).replace("\\", "/").rstrip("/").rsplit("/", 1)[-1]
            if v.get("type") == "bind" and leaf in BIND_NEVER:
                bad.append(f"{profile}: {name} bind-mounts the credential file {leaf}; a credential reaches a service as a Compose secret held by name, never as a path (A2323, INV-29)")
        held = {str(x if isinstance(x, str) else x.get("source", "")): (x.get("target") if isinstance(x, dict) else None) for x in (svc.get("secrets") or [])}
        if name == "core":
            for key in GRANT_KEY_SECRETS:
                if key in held:
                    bad.append(f"{profile}: the core holds the grant key secret {key}; Compose cannot give it the mode the loader needs, so only {GRANT_INIT} holds it (SEC-09)")
            gv = [v for v in vols if v.get("source") == GRANT_VOLUME]
            if len(gv) != 1 or not gv[0].get("read_only"):
                bad.append(f"{profile}: the core must mount the {GRANT_VOLUME} volume exactly once, read-only (SEC-09)")
            pv = [v for v in vols if v.get("source") == GRANT_PUBLIC_VOLUME]
            if len(pv) != 1 or pv[0].get("read_only"):
                bad.append(f"{profile}: the core must mount the {GRANT_PUBLIC_VOLUME} volume exactly once, writable: it writes the public halves of its keys there (SEC-20)")
            if (svc.get("depends_on") or {}).get(GRANT_INIT, {}).get("condition") != "service_completed_successfully":
                bad.append(f"{profile}: the core must wait for {GRANT_INIT} to complete successfully, or it starts without keys it can load (SEC-09)")
        if name == GRANT_INIT:
            for key, target in GRANT_KEY_SECRETS.items():
                if held.get(key) != target:
                    bad.append(f"{profile}: {GRANT_INIT} must hold {key} under the name {target} (the loader reads trust.ed25519.<version>.key; SEC-09)")
            if set(held) - set(GRANT_KEY_SECRETS):
                bad.append(f"{profile}: {GRANT_INIT} holds a secret other than the two grant keys (SEC-09)")
            writable = [v for v in vols if v.get("source") == GRANT_VOLUME and not v.get("read_only")]
            if len(writable) != 1:
                bad.append(f"{profile}: {GRANT_INIT} must mount {GRANT_VOLUME} writable exactly once (SEC-09)")
            if len([v for v in vols if v.get("source") == GRANT_PUBLIC_VOLUME and not v.get("read_only")]) != 1:
                bad.append(f"{profile}: {GRANT_INIT} must mount {GRANT_PUBLIC_VOLUME} writable exactly once, to give it the core's owner (SEC-20)")
            if str(svc.get("user", "")) not in ("0:0", "0", "root"):
                bad.append(f"{profile}: {GRANT_INIT} must run as root to set the key file owner (SEC-09)")
        # A667: the core's model-client key. Only the one-shot mounts the host file; the core reads the copy from a volume that only the one-shot writes.
        key_binds = [v for v in vols if str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1] == "core-client.key"]
        if key_binds and name != TLS_INIT:
            bad.append(f"{profile}: {name} mounts core-client.key from the host; only {TLS_INIT} may, and the core reads the copy it makes (A667)")
        kv = [v for v in vols if v.get("source") == TLS_KEY_VOLUME]
        if kv and name not in ("core", TLS_INIT):
            bad.append(f"{profile}: {name} mounts the {TLS_KEY_VOLUME} volume; only the core (read-only) and {TLS_INIT} may (INV-29, A667)")
        if name == "core":
            if len(kv) != 1 or not kv[0].get("read_only") or kv[0].get("target") != TLS_KEY_TARGET:
                bad.append(f"{profile}: the core must mount the {TLS_KEY_VOLUME} volume exactly once, read-only, at {TLS_KEY_TARGET} (A667)")
            if str((svc.get("environment") or {}).get(TLS_KEY_SETTING[0], "")) != TLS_KEY_SETTING[1]:
                bad.append(f"{profile}: the core's {TLS_KEY_SETTING[0]} must be {TLS_KEY_SETTING[1]} (the file the init step writes; A667)")
            if (svc.get("depends_on") or {}).get(TLS_INIT, {}).get("condition") != "service_completed_successfully":
                bad.append(f"{profile}: the core must wait for {TLS_INIT} to complete successfully, or it starts with a key file it refuses (A667)")
        if name == TLS_INIT:
            if len(key_binds) != 1 or not key_binds[0].get("read_only") or key_binds[0].get("target") != "/in/core-client.key" or key_binds[0].get("type") != "bind":
                bad.append(f"{profile}: {TLS_INIT} must bind the one host file core-client.key read-only at /in/core-client.key (A667)")
            writable = [v for v in vols if v.get("source") == TLS_KEY_VOLUME and not v.get("read_only")]
            if len(writable) != 1:
                bad.append(f"{profile}: {TLS_INIT} must mount {TLS_KEY_VOLUME} writable exactly once (A667)")
            if str(svc.get("user", "")) not in ("0:0", "0", "root"):
                bad.append(f"{profile}: {TLS_INIT} must run as root to set the key file owner (A667)")
            if svc.get("network_mode") != "none" or svc.get("networks"):
                bad.append(f"{profile}: {TLS_INIT} must have no network (A667)")
            if not svc.get("read_only"):
                bad.append(f"{profile}: {TLS_INIT} must have a read-only root (A667)")
            if set(svc.get("cap_drop") or []) != {"ALL"} or set(svc.get("cap_add") or []) != TLS_INIT_CAPS:
                bad.append(f"{profile}: {TLS_INIT} must drop ALL capabilities and add back exactly {sorted(TLS_INIT_CAPS)}, never DAC_OVERRIDE (A667)")
            if svc.get("secrets") or svc.get("ports"):
                bad.append(f"{profile}: {TLS_INIT} holds a secret or publishes a port; it holds the one host file only (A667)")
            if set(((svc.get("environment") or {}) if isinstance(svc.get("environment"), dict) else {}).get(k) for k in ("CORE_TLS_UID", "CORE_TLS_GID")) != {"65532"}:
                bad.append(f"{profile}: {TLS_INIT} must write the file for user and group 65532, the core's (A667)")
        # A356: the tenant login password and the DSN files it makes.
        # SEC-15 (DEBT-13): the shared tenant login password is retired; every power login has its own secret file (power_logins/<group>__<tenant>), and no service holds the old one.
        if TENANT_LOGIN_SECRET in held:
            bad.append(f"{profile}: {name} holds {TENANT_LOGIN_SECRET}; it is retired, each login has its own secret file under power_logins (SEC-15, INV-29)")
        dsn_mounts = [v for v in vols if v.get("source") == TRUST_DSN_VOLUME]
        if dsn_mounts and name not in ("core", TRUST_DSN_INIT):
            bad.append(f"{profile}: {name} mounts the {TRUST_DSN_VOLUME} volume; only the core (read-only) and {TRUST_DSN_INIT} may (INV-29, A356; SEC-04: a policy is not published with a Trust login)")
        # A506: every DSN and key volume has one writer and one reader; the key values and the emitter secrets have their holders.
        for volume, writer in [(v, TRUST_DSN_INIT) for v in DSN_VOLUMES] + [(v, KEYS_INIT) for v in KEY_VOLUMES]:
            mounts = [v for v in vols if v.get("source") == volume]
            allowed = ("core", writer) + KEY_VOLUME_READERS.get(volume, ()) + DSN_VOLUME_READERS.get(volume, ())
            allowed += tuple(n for n, (_, v) in KEY_REGISTRARS.items() if v == volume)  # A1094: each registrar reads its own identity's key directory
            if name in KEY_REGISTRARS and KEY_REGISTRARS[name][1] == volume and (len(mounts) != 1 or not mounts[0].get("read_only")):
                bad.append(f"{profile}: {name} must mount the {volume} volume exactly once, read-only (A1094)")
            if mounts and name not in allowed:
                bad.append(f"{profile}: {name} mounts the {volume} volume; only the core (read-only), {writer} may (INV-29, A506)")
            if name == writer and len([m for m in mounts if not m.get("read_only")]) != 1:
                bad.append(f"{profile}: {writer} must mount {volume} writable exactly once (A506)")
            if name == "core" and profile == "bench" and (len(mounts) != 1 or not mounts[0].get("read_only")):
                bad.append(f"{profile}: the core must mount the {volume} volume exactly once, read-only (A506)")
        for secret in KEY_SECRETS:
            if secret in held and name != KEYS_INIT:
                bad.append(f"{profile}: {name} holds the secret {secret}; only {KEYS_INIT} may (INV-29, A506)")
        if any(_has_component(v, "emitter_logins") for v in vols) and name not in ("postgres", TRUST_DSN_INIT, "ops-dsn-init"):
            bad.append(f"{profile}: {name} mounts the per-login emitter secrets; only postgres, {TRUST_DSN_INIT} and ops-dsn-init (the admin job, A775) may (INV-29, A506)")
        if any(_has_component(v, "power_logins") for v in vols) and name not in ("postgres", TRUST_DSN_INIT):
            bad.append(f"{profile}: {name} mounts the per-login power secrets; only postgres and {TRUST_DSN_INIT} may (SEC-15, INV-29)")
        for setting, why in NEVER_SET.items():
            if setting in (svc.get("environment") or {}):
                bad.append(f"{profile}: {name} sets {setting}: {why}")
        if name == KEYS_INIT:
            if [str(c).upper() for c in (svc.get("cap_drop") or [])] != ["ALL"] or sorted(str(c).upper() for c in (svc.get("cap_add") or [])) != ["CHOWN", "DAC_READ_SEARCH", "FOWNER", "SETGID", "SETUID"]:
                bad.append(f"{profile}: {KEYS_INIT} must drop ALL capabilities and add back only CHOWN, DAC_READ_SEARCH, FOWNER, SETUID and SETGID: DAC_READ_SEARCH so it can READ the key secrets, which keep the host user's ownership and mode 0600 (Codex P1 on noema#874); never DAC_OVERRIDE (A506)")
            if set(held) != set(KEY_SECRETS):
                bad.append(f"{profile}: {KEYS_INIT} must hold exactly the key secrets {list(KEY_SECRETS)} (A506)")
        if name == "core" and profile == "bench":
            for init in (TRUST_DSN_INIT, KEYS_INIT):
                if (svc.get("depends_on") or {}).get(init, {}).get("condition") != "service_completed_successfully":
                    bad.append(f"{profile}: the core must wait for {init} to complete successfully (A506)")
        if name == TRUST_DSN_INIT:
            if [str(c).upper() for c in (svc.get("cap_drop") or [])] != ["ALL"] or sorted(str(c).upper() for c in (svc.get("cap_add") or [])) != ["CHOWN", "FOWNER", "SETGID", "SETUID"]:
                bad.append(f"{profile}: {TRUST_DSN_INIT} must drop ALL capabilities and add back only CHOWN, FOWNER, SETUID and SETGID (SR on noema#790)")
            if held:
                bad.append(f"{profile}: {TRUST_DSN_INIT} must hold no Compose secret; it reads each login's own file under power_logins and the emitter folder (SEC-15, A356)")
            power = [v for v in vols if str(v.get("source", "")).rstrip("/").endswith("power_logins")]
            if len(power) != 1 or not power[0].get("read_only"):
                bad.append(f"{profile}: {TRUST_DSN_INIT} must mount the per-login power secrets read-only exactly once (SEC-15)")
            if len([v for v in dsn_mounts if not v.get("read_only")]) != 1:
                bad.append(f"{profile}: {TRUST_DSN_INIT} must mount {TRUST_DSN_VOLUME} writable exactly once (A356)")
        if profile == "bench":
            bad.extend(oneshot_problems(profile, name, svc, held, vols))
            bad.extend(temporal_mtls_problems(profile, name, svc))
        if name == "core" and profile == "bench":
            for setting, value in BENCH_CORE_SETTINGS.items():
                got = str((svc.get("environment") or {}).get(setting, ""))
                if got != value:
                    bad.append(f"{profile}: the core's {setting} is {got!r}, the Architect's bench value is {value!r} (A356; AGENT-16: a number changes by ruling)")
            if "NOEMA_TRUST_AT_RISK_BPS" in (svc.get("environment") or {}):
                bad.append(f"{profile}: the core sets NOEMA_TRUST_AT_RISK_BPS; trustlimits reads it from the pack (A356 as corrected)")
            if len(dsn_mounts) != 1 or not dsn_mounts[0].get("read_only"):
                bad.append(f"{profile}: the core must mount the {TRUST_DSN_VOLUME} volume exactly once, read-only (A356)")
            if (svc.get("depends_on") or {}).get(TRUST_DSN_INIT, {}).get("condition") != "service_completed_successfully":
                bad.append(f"{profile}: the core must wait for {TRUST_DSN_INIT} to complete successfully, or it starts without a Trust login (A356)")
        if name == "temporal":
            # Temporal TLS (A296): in the bench profile the frontend presents a certificate and the CLI the healthcheck and the namespace set-up use trusts the stack's CA, so a plain
            # client is refused (EL's "refuse plain" test follows). The server keeps only its own key and the CA certificate.
            if profile == "bench":
                env = svc.get("environment") or {}
                for setting in TEMPORAL_TLS_SETTINGS:
                    if not str(env.get(setting, "")).strip():
                        bad.append(f"{profile}: temporal does not set {setting}: the bench Temporal must serve TLS (A296)")
                mounted_tls = {str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1] for v in svc.get("volumes", []) or [] if "/secrets/tls/" in str(v.get("source", "")).replace("\\", "/")}
                for need in sorted(TLS_MOUNTS["temporal"] - mounted_tls):
                    bad.append(f"{profile}: temporal does not mount {need} from the mTLS folder (A296)")
                if "--tls" not in " ".join(map(str, (svc.get("healthcheck") or {}).get("test", []))):
                    bad.append(f"{profile}: temporal's healthcheck does not use TLS (A296)")
            elif any(str(k).startswith("TEMPORAL_TLS") for k in (svc.get("environment") or {})):
                bad.append(f"{profile}: temporal sets TLS outside the bench profile; A296 puts it in bench only until the core's client follows")
        # A699, A714: a tenant's admin emitter login is held by the operations path only: the ops listener and the policy-publish one-shot (SEC-04, A1963). No other service mounts a volume, bind or secret, or sets an environment variable, whose name pairs "admin" with
        # "emitter" or "dsn". No service in the stack holds one today; the ops listener (EL, G2) is named `ADMIN_EMITTER_HOLDER`, and its PR changes the name there if it calls the service otherwise.
        admin_refs = [str(v.get("source", "")) + " " + str(v.get("target", "")) for v in (svc.get("volumes") or []) if isinstance(v, dict)]
        admin_refs += [str(x if isinstance(x, str) else x.get("source", "")) for x in (svc.get("secrets") or [])]
        admin_refs += list((svc.get("environment") or {}).keys()) if isinstance(svc.get("environment"), dict) else []
        if name not in (ADMIN_EMITTER_HOLDER, ADMIN_DSN_INIT, POLICY_PUBLISH) and any(re.search(r"admin", r, re.I) and re.search(r"emitter|dsn", r, re.I) for r in admin_refs):
            bad.append(f"{profile}: {name} mounts or names an admin emitter login; only the ops listener and policy-publish, the operations path, may hold it (A699, INV-29; SEC-04, A1963)")
        # Intron's key (A249): a file mount read by the model service only. No service may carry it as an environment variable, and no service but the model may name a setting or a mount for it.
        env_names = set((svc.get("environment") or {}).keys()) if isinstance(svc.get("environment"), dict) else set()
        mounts = [str(v.get("source", "")) + " " + str(v.get("target", "")) for v in (svc.get("volumes") or [])] + [str(x if isinstance(x, str) else x.get("source", "")) for x in (svc.get("secrets") or [])]
        if "INTRON_API_KEY" in env_names:
            bad.append(f"{profile}: {name} carries the Intron key as an environment variable; it comes only from a file mount (A249)")
        if name != "model" and ("INTRON_API_KEY_FILE" in env_names or any("intron" in m.lower() for m in mounts)):
            bad.append(f"{profile}: {name} names or mounts Intron's key; only the model service may (A249, INV-29)")
        if name == "model":
            # A679, A695: "live" in every profile but the bench one. A1232 is the later ruling that chooses replay: the G1 model in the bench profile, never anywhere else. Absent refuses the start.
            want_provider = "replay" if profile == "bench" else "live"
            if str((svc.get("environment") or {}).get("NOEMA_MODEL_PROVIDER_PROFILE", "")) != want_provider:
                bad.append(f"{profile}: the model must set NOEMA_MODEL_PROVIDER_PROFILE to \"{want_provider}\" (\"replay\" in the bench profile only, \"live\" in every other; A679, A695, A1232)")
            bad += model_replay_problems(svc, profile, have_modes(cfg))
        if name == "core":
            bad += core_internal_listener_problems(svc, profile)
        if name == "model":
            # A377 to A379: the key file is mounted in the bench profile only, read-only, as one bind of one file at one path, and the variable and the mount come together or not at all.
            key_env = str((svc.get("environment") or {}).get("INTRON_API_KEY_FILE", ""))
            key_mounts = [v for v in (svc.get("volumes") or []) if isinstance(v, dict) and str(v.get("target", "")) == INTRON_TARGET]
            if key_env and profile != "bench":
                bad.append(f"{profile}: the model has INTRON_API_KEY_FILE; the key mount exists in the bench profile only (A377 to A379)")
            if bool(key_env) != bool(key_mounts):
                bad.append(f"{profile}: the model's INTRON_API_KEY_FILE and its key mount must come together: a variable with no file, or a file with no variable (A379)")
            if key_env and key_env != INTRON_TARGET:
                bad.append(f"{profile}: INTRON_API_KEY_FILE is {key_env!r}, not {INTRON_TARGET} (A379)")
            for v in key_mounts:
                if v.get("type") != "bind" or not v.get("read_only") or str(v.get("source", "")).rstrip("/").endswith(("secrets", "/")) or len(key_mounts) != 1:
                    bad.append(f"{profile}: the Intron key must be one read-only bind of one file, never a folder (A379)")
        # A714: the shared SYNTHETIC webhook signing secret. Nothing but the relay (read-only), the step that derives
        # the core's pull token (read-only) and the step that writes it mounts the volume. No component of the stacks signs webhooks (EXE-16).
        relay_mounts = [v for v in (svc.get("volumes") or []) if isinstance(v, dict) and v.get("source") == RELAY_SECRET_VOLUME]
        if name not in ("webhook-relay", "webhook-relay-credentials", notices.INIT) and relay_mounts:
            bad.append(f"{profile}: {name} mounts the webhook signing secret; only the relay and the step that derives the core's pull token may read it (A714, BEN-12)")
        if name in ("webhook-relay", notices.INIT) and any(not v.get("read_only") for v in relay_mounts):
            bad.append(f"{profile}: {name} mounts the webhook signing secret writable; only its writing step may (A714)")
        if name == "webhook-relay" and profile != "bench" and str((svc.get("environment") or {}).get("WEBHOOK_RELAY_HOLD_SECONDS", "")).strip():
            bad.append(f"{profile}: the relay holds its answers (WEBHOOK_RELAY_HOLD_SECONDS is set); that is a bench-only fault (A247)")
        if name == "model":
            for field in ("entrypoint", "command"):
                if shell_wrapper(svc.get(field)):
                    bad.append(f"{profile}: the model's {field} runs through a shell ({shell_wrapper(svc.get(field))}); a shell can build a --ssl-* option at run time that no check can see, so uvicorn must be started directly")
            for flag in listener_flags(svc.get("entrypoint")) + listener_flags(svc.get("command")):
                bad.append(f"{profile}: the model starts uvicorn with {flag}, which overrides its UVICORN_SSL_* settings (the client-certificate requirement can be switched off without the service's own check seeing it)")
            reqs = (svc.get("environment") or {}).get("UVICORN_SSL_CERT_REQS")
            if reqs is not None and str(reqs) != "2":
                bad.append(f"{profile}: the model sets UVICORN_SSL_CERT_REQS to {reqs!r}; it must be 2 (a client certificate is required)")
        if name == "core" and profile == "bench" and not str((svc.get("environment") or {}).get("NOEMA_PAYLOAD_MAX_BYTES", "")).strip():
            bad.append(f"{profile}: the core does not set NOEMA_PAYLOAD_MAX_BYTES: the evidence payload reader refuses to be built without its bound (noema#606, A236)")
        if name in TLS_MOUNTS:
            mounted = {str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1] for v in svc.get("volumes", []) or [] if "/secrets/tls/" in str(v.get("source", "")).replace("\\", "/")}
            for need in sorted(TLS_REQUIRED.get(name, set()) - mounted):
                bad.append(f"{profile}: {name} does not mount {need} from the mTLS folder: without it the {'listener cannot start' if name == 'model' else 'core has no client identity'} (noema#555)")
        # A775, A721, A699: the ops listener and the one-shot that writes the admin emitter logins for it (the bench-ops.yml overlay). `ops` reads the logins read-only from the one volume, holds
        # the operator CA (never the service CA), its own server certificate and key, no Compose secret and no other volume, and runs as the core's unprivileged user with nothing writable.
        # `ops-dsn-init` writes that volume and holds nothing else; no other service runs the `admin` job.
        if name == "ops":
            want_env = {"NOEMA_OPS_WRITE_TIMEOUT_MS": "5000", "NOEMA_OPS_MAX_CERT_VALIDITY_HOURS": "24", "NOEMA_OPS_SWITCH_TIMEOUT_MS": "5000", "NOEMA_OPS_HEADER_TIMEOUT_MS": "5000", "NOEMA_OPS_READ_TIMEOUT_MS": "5000", "NOEMA_OPS_IDLE_TIMEOUT_MS": "30000", "NOEMA_OPS_MAX_HEADER_BYTES": "8192", "NOEMA_OPS_LISTEN_ADDR": "0.0.0.0:8443", "NOEMA_OPS_KEY_DIR": "/run/ops-keys", "NOEMA_OPS_KEY_MAX_ACTIVE": "2", "NOEMA_QUALIFICATION_KEY_DIR": "/run/qualification-keys", "NOEMA_QUALIFICATION_KEY_MAX_ACTIVE": "2", "NOEMA_OPS_DSN_DIR": "/run/ops-dsn", "NOEMA_OPS_TLS_CERT_FILE": "/run/ops-tls/ops.crt", "NOEMA_OPS_TLS_KEY_FILE": "/run/ops-tls-key/ops.key", "NOEMA_OPS_CLIENT_CA_FILE": "/run/ops-tls/operator-ca.crt"}
            if dict(svc.get("environment") or {}) != want_env:
                bad.append(f"{profile}: ops must set exactly {sorted(want_env)} to A775's values")
            vols = [v for v in (svc.get("volumes") or []) if isinstance(v, dict)]
            got = sorted((str(v.get("target")), bool(v.get("read_only")), str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1] if v.get("type") == "bind" else str(v.get("source"))) for v in vols)
            want_vols = sorted([("/run/ops-keys", True, "ops_admin_keys"), ("/run/qualification-keys", True, "qualification_keys"), ("/run/ops-dsn", True, OPS_VOLUME), ("/run/ops-tls/ops.crt", True, "ops.crt"), ("/run/ops-tls-key", True, "ops_tls_key"), ("/run/ops-tls/operator-ca.crt", True, "operator-ca.crt")])
            if got != want_vols:
                bad.append(f"{profile}: ops mounts {got}; it must mount exactly {want_vols}, each read-only (the operator CA, never the service CA)")
            if svc.get("secrets"):
                bad.append(f"{profile}: ops holds a Compose secret; it holds none (A699)")
            if str(svc.get("user")) != "65532:65532" or not svc.get("read_only") or sorted(svc.get("cap_drop") or []) != ["ALL"] or svc.get("cap_add"):
                bad.append(f"{profile}: ops must run as 65532:65532 with a read-only root and every capability dropped")
            for step in ("ops-dsn-init", "ops-keys-init", "ops-tls-init", ADMIN_REGISTRAR):
                if (svc.get("depends_on") or {}).get(step, {}).get("condition") != "service_completed_successfully":
                    bad.append(f"{profile}: ops must wait for {step} to complete successfully, or it starts without its login or its key")
            if svc.get("ports"):
                bad.append(f"{profile}: ops publishes a port; none is published until EL names the listen address (A775)")
        if name == "ops-dsn-init":
            if str((svc.get("environment") or {}).get("TRUST_DSN_JOBS", "")) != "admin:/out/ops" or svc.get("secrets"):
                bad.append(f"{profile}: ops-dsn-init must run the admin job only (TRUST_DSN_JOBS admin:/out/ops) and hold no Compose secret (A775)")
            targets = sorted((str(v.get("target")), bool(v.get("read_only"))) for v in (svc.get("volumes") or []) if isinstance(v, dict))
            if targets != sorted([("/init/init.py", True), ("/out/ops", False), ("/run/emitter_logins", True)]):
                bad.append(f"{profile}: ops-dsn-init mounts {targets}; it must mount the script and the emitter secrets read-only and the ops volume writable, nothing else")
            if sorted(svc.get("cap_add") or []) != ["CHOWN", "FOWNER", "SETGID", "SETUID"] or sorted(svc.get("cap_drop") or []) != ["ALL"]:
                bad.append(f"{profile}: ops-dsn-init keeps a different set of capabilities than CHOWN, FOWNER, SETUID and SETGID")
        # A796, A799: the bench policy publisher (the bench-policy-publisher.yml overlay). It holds its own login's DSN, the admin key and the packs, each read-only, runs as the core's unprivileged user with
        # nothing writable and no capability, publishes no port and holds no Compose secret. `policy-publisher-dsn-init` writes its volume from its own secret folder and holds nothing else.
        if name == "policy-publisher":
            if dict(svc.get("environment") or {}) != PUB_ENV:
                bad.append(f"{profile}: policy-publisher must set exactly {sorted(PUB_ENV)} to the pinned values: the one document fin.pol@3.2, C1's pack file with its SHA-256 and the Architect's limits (A796, A799, A804, A805)")
            policy_file = COMPOSE_FILE.parent.parent.parent / "benchmark" / "policies" / PUB_ENV["NOEMA_POLICY_PUBLISHER_PACK_FILE"]
            if policy_file.is_file() and hashlib.sha256(policy_file.read_bytes()).hexdigest() != PUB_ENV["NOEMA_POLICY_PUBLISHER_PACK_SHA256"]:
                bad.append(f"{profile}: the pinned hash of {policy_file.name} in PUB_ENV and the overlay is not the file's SHA-256; change both in the same pull request that changes the file (A805)")
            build = svc.get("build") or {}
            if svc.get("image") != "noema-policy-publisher:dev" or str(build.get("target")) != "bench-tools":
                bad.append(f"{profile}: policy-publisher must run its own bench-only image, noema-policy-publisher:dev built from the bench-tools stage; the core's image never holds the publisher (A813)")
            if [str(t).split(":")[0] for t in (svc.get("tmpfs") or [])] != ["/tmp"]:
                bad.append(f"{profile}: policy-publisher must have exactly one tmpfs, /tmp, for the private copy of the checked pack bytes; nothing else is writable")
            vols = [v for v in (svc.get("volumes") or []) if isinstance(v, dict)]
            got = sorted((str(v.get("target")), bool(v.get("read_only")), str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1]) for v in vols)
            if got != sorted([("/run/policies", True, "policies"), ("/run/policy-publisher-dsn", True, PUB_VOLUME), ("/run/admin-keys", True, ADMIN_KEY_VOLUME)]):
                bad.append(f"{profile}: policy-publisher mounts {got}; it must mount exactly the packs, its own login volume and the admin key, each read-only (A799; SEC-04, A1963)")
            if svc.get("secrets") or svc.get("ports"):
                bad.append(f"{profile}: policy-publisher holds a Compose secret or publishes a port; it does neither (A799)")
            if str(svc.get("user")) != "65532:65532" or not svc.get("read_only") or sorted(svc.get("cap_drop") or []) != ["ALL"] or svc.get("cap_add") or list(svc.get("entrypoint") or []) != ["/usr/local/bin/policypublisher"]:
                bad.append(f"{profile}: policy-publisher must run /usr/local/bin/policypublisher as 65532:65532 with a read-only root and every capability dropped")
            for step in ("policy-publisher-dsn-init", "tenant-init", ADMIN_REGISTRAR, "policy-publish"):
                if (svc.get("depends_on") or {}).get(step, {}).get("condition") != "service_completed_successfully":
                    bad.append(f"{profile}: policy-publisher must wait for {step} to complete successfully, or it starts without its login, its tenant or the active policy")
        if name == "policy-publisher-dsn-init":
            if str((svc.get("environment") or {}).get("TRUST_DSN_JOBS", "")) != "policy_publisher:/out/policy-publisher" or svc.get("secrets"):
                bad.append(f"{profile}: policy-publisher-dsn-init must run the policy_publisher job only and hold no Compose secret (A799)")
            targets = sorted((str(v.get("target")), bool(v.get("read_only"))) for v in (svc.get("volumes") or []) if isinstance(v, dict))
            if targets != sorted([("/init/init.py", True), ("/out/policy-publisher", False), ("/run/policy_publisher_logins", True)]):
                bad.append(f"{profile}: policy-publisher-dsn-init mounts {targets}; it must mount the script and the publisher's secrets read-only and its own volume writable, nothing else")
            if sorted(svc.get("cap_add") or []) != ["CHOWN", "FOWNER", "SETGID", "SETUID"] or sorted(svc.get("cap_drop") or []) != ["ALL"]:
                bad.append(f"{profile}: policy-publisher-dsn-init keeps a different set of capabilities than CHOWN, FOWNER, SETUID and SETGID")
        if name not in ("policy-publisher", "policy-publisher-dsn-init") and any(isinstance(v, dict) and v.get("source") == PUB_VOLUME for v in (svc.get("volumes") or [])):
            bad.append(f"{profile}: {name} mounts the policy publisher's login volume; only policy-publisher (read-only) and its one-shot may (A799, INV-29)")
        if name not in ("postgres", "policy-publisher-dsn-init") and any(str(v.get("source", "")).rstrip("/").endswith("policy_publisher_logins") for v in (svc.get("volumes") or []) if isinstance(v, dict)):
            bad.append(f"{profile}: {name} mounts the policy publisher's login secrets; only postgres and its one-shot may (A799, INV-29)")
        if name not in ("policy-publisher-dsn-init",) and "policy_publisher:" in str((svc.get("environment") or {}).get("TRUST_DSN_JOBS", "") if isinstance(svc.get("environment"), dict) else ""):
            bad.append(f"{profile}: {name} runs the policy_publisher DSN job; only policy-publisher-dsn-init may (A799)")
        # Codex on noema#1063: the listener reads its TLS key through the checked secret reader (owned by the process, mode 0400), so a one-shot copies the host file into a volume for 65532; the host file is
        # held by that one-shot alone and the volume by it (writable) and `ops` (read-only).
        if name == "ops-tls-init":
            env = dict(svc.get("environment") or {})
            if env != {"CORE_TLS_SRC": "/in/ops.key", "CORE_TLS_OUT": "/out", "CORE_TLS_NAME": "ops.key", "CORE_TLS_UID": "65532", "CORE_TLS_GID": "65532"} or svc.get("secrets") or svc.get("ports"):
                bad.append(f"{profile}: ops-tls-init must copy /in/ops.key to /out/ops.key for 65532:65532, hold no Compose secret and publish no port")
            got = sorted((str(v.get("target")), bool(v.get("read_only")), str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1]) for v in (svc.get("volumes") or []) if isinstance(v, dict))
            if got != sorted([("/init/init.py", True, "init.py"), ("/in/ops.key", True, "ops.key"), ("/out", False, "ops_tls_key")]):
                bad.append(f"{profile}: ops-tls-init mounts {got}; it must mount the script and the one host file ops.key read-only and the ops_tls_key volume writable, nothing else")
            if str(svc.get("user")) != "0:0" or svc.get("network_mode") != "none" or not svc.get("read_only") or set(svc.get("cap_drop") or []) != {"ALL"} or set(svc.get("cap_add") or []) != TLS_INIT_CAPS:
                bad.append(f"{profile}: ops-tls-init must run as root with no network, a read-only root, every capability dropped and exactly {sorted(TLS_INIT_CAPS)} added (never DAC_OVERRIDE)")
        if name not in ("ops", "ops-tls-init") and any(isinstance(v, dict) and v.get("source") == "ops_tls_key" for v in (svc.get("volumes") or [])):
            bad.append(f"{profile}: {name} mounts the ops TLS key volume; only ops (read-only) and ops-tls-init may (INV-29)")
        if name != "ops-tls-init" and any(isinstance(v, dict) and v.get("type") == "bind" and str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1] == "ops.key" for v in (svc.get("volumes") or [])):
            bad.append(f"{profile}: {name} mounts the host file ops.key; only ops-tls-init may, and ops reads the copy it makes")
        # A817: one evil-provider instance per mode (the bench-provider-mode.yml overlay), each its own profile, and the model pointed at one configuration of C2's benchmark/provider_modes/.
        if name in EVIL_MODES:
            want_env = {"NOEMA_PROFILE": "bench", "EVIL_PROVIDER_ADDR": "0.0.0.0:8090", "EVIL_PROVIDER_MODE": EVIL_MODES[name], "EVIL_PROVIDER_SEED": "1"}
            if dict(svc.get("environment") or {}) != want_env:
                bad.append(f"{profile}: {name} must set exactly {want_env}: one instance, the one mode of its name (A791, A817)")
            if list(svc.get("profiles") or []) != ["evil-" + name.removeprefix("evil-provider-")]:
                bad.append(f"{profile}: {name} must belong to its own profile only, so exactly one mode starts (A817)")
            if svc.get("ports") or svc.get("secrets") or svc.get("volumes") or not svc.get("read_only") or sorted(svc.get("cap_drop") or []) != ["ALL"] or svc.get("cap_add") or svc.get("privileged"):
                bad.append(f"{profile}: {name} publishes a port, holds a secret or a volume, writes its root or keeps a capability; it needs none")
        if name == "model" and have_modes(cfg):
            mounts = sorted((str(v.get("target")), bool(v.get("read_only")), str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1]) for v in (svc.get("volumes") or []) if isinstance(v, dict) and str(v.get("target")).startswith(MODE_CONFIG_DIR))
            if mounts != [(MODE_CONFIG_DIR, True, "provider_modes")]:
                bad.append(f"{profile}: the model must mount benchmark/provider_modes read-only at {MODE_CONFIG_DIR} and nothing else under it (A817)")
            cfg_path = str((svc.get("environment") or {}).get("NOEMA_MODEL_HARNESS_CONFIG", ""))
            if not (cfg_path.startswith(MODE_CONFIG_DIR + "/") and cfg_path.endswith(".json") and "/" not in cfg_path[len(MODE_CONFIG_DIR) + 1:]):
                bad.append(f"{profile}: the model's NOEMA_MODEL_HARNESS_CONFIG must be one .json file directly in {MODE_CONFIG_DIR} (A817)")
            if (svc.get("environment") or {}).get("NOEMA_PROFILE") != "bench":
                bad.append(f"{profile}: the model's NOEMA_PROFILE must be bench when it is pointed at an evil provider (A812)")
        # A829, A837, A845: the bench brake helper (the bench-brake-helper.yml overlay). It holds the 24-hour synthetic operator client certificate and the operator CA's certificate, read-only, and nothing else;
        # no other service mounts the operator client certificate, and the helper mounts neither the service CA nor the ops listener's own key.
        if name == "brake-helper":
            if dict(svc.get("environment") or {}) != BRAKE_ENV:
                bad.append(f"{profile}: brake-helper must set exactly {sorted(BRAKE_ENV)} to the pinned values: one request, the ops listener, the operator CA and the closed list (A837, A845)")
            got = sorted((str(v.get("target")), bool(v.get("read_only")), str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1]) for v in (svc.get("volumes") or []) if isinstance(v, dict))
            if got != sorted([("/run/brake/operator-ca.crt", True, "operator-ca.crt"), ("/run/brake/operator-client.crt", True, "operator-client.crt"), ("/run/brake/operator-client.key", True, "operator-client.key")]):
                bad.append(f"{profile}: brake-helper mounts {got}; it must mount exactly the operator CA certificate and the operator client certificate and key, each read-only (A837)")
            if svc.get("secrets") or svc.get("ports") or svc.get("cap_add") or svc.get("privileged") or svc.get("tmpfs"):
                bad.append(f"{profile}: brake-helper holds a Compose secret, publishes a port, keeps a capability or has a writable tmpfs; it needs none")
            if str(svc.get("user")) != "65532:65532" or not svc.get("read_only") or sorted(svc.get("cap_drop") or []) != ["ALL"] or list(svc.get("entrypoint") or []) != []:
                bad.append(f"{profile}: brake-helper must run as 65532:65532 with a read-only root and every capability dropped, with its image's own entrypoint")
            build = svc.get("build") or {}
            if svc.get("image") != "noema-brake-helper:dev" or str(build.get("target")) != "bench-brake":
                bad.append(f"{profile}: brake-helper must run its own bench-only image, noema-brake-helper:dev built from the bench-brake stage; the core's image never holds it (A837)")
            if (svc.get("depends_on") or {}).get("ops", {}).get("condition") != "service_started":
                bad.append(f"{profile}: brake-helper must wait for ops to start, or its first call finds no listener")
        if name != "brake-helper" and any(isinstance(v, dict) and str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1] in BRAKE_OPERATOR_FILES for v in (svc.get("volumes") or [])):
            bad.append(f"{profile}: {name} mounts the operator client certificate or key; only brake-helper may, the benchmark runner holds no operator credential (A837)")
        # A787 (the core-explainer logins, after EL's migration 0046): trust-dsn-init runs the `explainer` job into the explainer volume, from the per-login emitter secret of the core-explainer emitter, and no other
        # service runs it. The core reads the volume read-only (the DSN-volume rule above), and the emitter secrets stay with postgres and trust-dsn-init (the rule above).
        if name == TRUST_DSN_INIT:
            jobs_now = str((svc.get("environment") or {}).get("TRUST_DSN_JOBS", "")).split()
            if "explainer:/out/explainer" not in jobs_now:
                bad.append(f"{profile}: {TRUST_DSN_INIT} must run the explainer job into /out/explainer (A787)")
        if name != TRUST_DSN_INIT and re.search(r"(^|\s)explainer:", str((svc.get("environment") or {}).get("TRUST_DSN_JOBS", "")) if isinstance(svc.get("environment"), dict) else ""):
            bad.append(f"{profile}: {name} runs the explainer DSN job; only {TRUST_DSN_INIT} may (A787)")
        if name == "ops-keys-init":
            if str((svc.get("environment") or {}).get("CORE_KEYS_FILES", "")) != "core_admin_ed25519_seed_1=/out/admin/admin.ed25519.1.key" or [x if isinstance(x, str) else x.get("source") for x in (svc.get("secrets") or [])] != ["core_admin_ed25519_seed_1"]:
                bad.append(f"{profile}: ops-keys-init must turn the admin seed, and only that secret, into admin.ed25519.1.key (A775)")
            if sorted((str(v.get("target")), bool(v.get("read_only"))) for v in (svc.get("volumes") or []) if isinstance(v, dict)) != sorted([("/init/init.py", True), ("/out/admin", False)]):
                bad.append(f"{profile}: ops-keys-init mounts more or less than the script and the admin key volume")
        if name != "ops-keys-init" and any((x if isinstance(x, str) else x.get("source")) == "core_admin_ed25519_seed_1" for x in (svc.get("secrets") or [])):
            bad.append(f"{profile}: {name} holds the admin signing seed; only ops-keys-init may (A775, INV-29)")
        if name not in ("ops", ADMIN_KEYS_INIT, ADMIN_REGISTRAR, POLICY_PUBLISH, "policy-publisher") and any(isinstance(v, dict) and v.get("source") == ADMIN_KEY_VOLUME for v in (svc.get("volumes") or [])):
            bad.append(f"{profile}: {name} mounts the admin key volume; only the operations path (read-only) and ops-keys-init may (A775; SEC-04, A1963)")
        if name == ADMIN_REGISTRAR and [(v.get("target"), bool(v.get("read_only"))) for v in (svc.get("volumes") or []) if isinstance(v, dict) and v.get("source") == ADMIN_KEY_VOLUME] != [("/run/admin-keys", True)]:
            bad.append(f"{profile}: {name} must mount the admin key volume exactly once, read-only, at /run/admin-keys (A2117)")
        if name not in ("ops-dsn-init",) and re.search(r"(^|\s)admin:", str((svc.get("environment") or {}).get("TRUST_DSN_JOBS", "")) if isinstance(svc.get("environment"), dict) else ""):
            bad.append(f"{profile}: {name} runs the admin DSN job; only ops-dsn-init may (A699)")
        # A721: "any certificate the operator CA signs is an operator" holds only because the operator CA is a different CA from the service-to-service mTLS CA, so a service certificate can never act
        # as an operator. A service that sets NOEMA_OPS_CLIENT_CA_FILE must have a mount for that path whose source is not the service CA's file (secrets/tls/ca.crt), and the path must not be the path any
        # service reads the service CA at. No service sets it today (EL's ops listener, noema#1013, is not composed yet), so this holds without effect until it does.
        ops_ca = str((svc.get("environment") or {}).get("NOEMA_OPS_CLIENT_CA_FILE", "")) if isinstance(svc.get("environment"), dict) else ""
        if ops_ca:
            ops_mounts = [v for v in (svc.get("volumes") or []) if isinstance(v, dict) and str(v.get("target", "")) == ops_ca]
            service_ca_sources = {str(v.get("source", "")).replace("\\", "/") for v in (svc.get("volumes") or []) if isinstance(v, dict) and str(v.get("source", "")).replace("\\", "/").endswith(SERVICE_CA_SOURCE)}
            if len(ops_mounts) != 1:
                bad.append(f"{profile}: {name} sets NOEMA_OPS_CLIENT_CA_FILE to {ops_ca} but mounts nothing there (or more than one thing): the operator CA must be its own file (A721)")
            elif str(ops_mounts[0].get("source", "")).replace("\\", "/").endswith(SERVICE_CA_SOURCE) or ops_ca == SERVICE_CA_TARGET:
                bad.append(f"{profile}: {name}'s operator CA is the service-to-service mTLS CA; a service certificate would act as an operator (A721)")
            elif service_ca_sources and str(ops_mounts[0].get("source", "")) in service_ca_sources:
                bad.append(f"{profile}: {name}'s operator CA and the service CA are the same file (A721)")
        if name in ONLY_IN and profile not in ONLY_IN[name]:
            bad.append(f"{profile}: {name} is present but is allowed only in {sorted(ONLY_IN[name])}")
        # Rule 9 (A2056, A2114; the prompt of 24 Dec 2026, item 8): the Mode 2 TLS material (mode2_tls_local.sh, bench-only and SYNTHETIC) is refused by every run profile. Only the Mode 2
        # bench stack (mode2, MODE2_OVERLAYS) mounts it, each file into the one container MODE2_TLS_MOUNTS names; a mount of the folder is refused there too. The facade's TLS and hop
        # settings are the facade's alone and the core's hop settings the core's alone, and only in that stack; mode2_problems checks that every file is mounted exactly once.
        allowed = MODE2_TLS_MOUNTS.get(name, set()) if mode2 else set()
        for v in svc.get("volumes") or []:
            source = str((v.get("source") if isinstance(v, dict) else str(v).split(":", 1)[0]) or "").replace("\\", "/").rstrip("/")
            if MODE2_TLS_DIR in source + "/" and (source + "/").endswith(MODE2_TLS_DIR):
                bad.append(f"{profile}: {name} mounts the whole Mode 2 TLS folder; each file goes into its one container (A2056, A2114)")
            elif (MODE2_TLS_DIR in source + "/" or source.rsplit("/", 1)[-1] in MODE2_TLS_FILES) and source.rsplit("/", 1)[-1] not in allowed:
                bad.append(f"{profile}: {name} mounts the Mode 2 TLS file {source.rsplit('/', 1)[-1]}; " + (f"it may mount only {sorted(allowed)} (A2114)" if mode2 else "only the Mode 2 bench overlay may (A2056)"))
        env = svc.get("environment") if isinstance(svc.get("environment"), dict) else {}
        for setting in sorted(set(env) & (MODE2_TLS_SETTINGS | MODE2_HOP_FACADE_SETTINGS)):
            if not (mode2 and name == "mcp-facade"):
                bad.append(f"{profile}: {name} is given the facade's TLS setting {setting}; only the facade of the Mode 2 bench overlay may (A2056, A2114)")
        for setting in sorted(set(env) & MODE2_HOP_CORE_SETTINGS):
            if not (mode2 and name == "core"):
                bad.append(f"{profile}: {name} is given the core's facade hop setting {setting}; only the core of the Mode 2 bench overlay may (A1743, A2114)")
    for ref in sorted(mode2_secrets):
        bad.append(f"{profile}: the Compose secret {ref} holds Mode 2 TLS material ({mode2_secrets[ref]}); it is never a secret, in any profile (A2177)")
    bad += notices.problems(cfg, profile)
    bad += idp_problems(cfg, profile)
    bad += memory_recorder.problems(cfg, profile)
    for net, spec in cfg.get("networks", {}).items():
        internal = bool(spec.get("internal"))
        if (net in EXTERNAL) == internal:
            bad.append(f"{profile}: network {net} is {'internal' if internal else 'external'}; "
                       f"{'external' if net in EXTERNAL else 'internal'} expected")
    return bad


def checked(cfg, key):
    """check() for one key of the resolved configurations ("bench+mode2" is the Mode 2 bench stack, which also gets mode2_problems)."""
    if key == "bench+mode2":
        return check(cfg, "bench", mode2=True) + mode2_problems(cfg)
    return check(cfg, key.split("+")[0])


def _mount(c, name, f, to="/run/x"):
    c["services"][name].setdefault("volumes", []).append({"type": "bind", "source": f"/x/deploy/compose/secrets/mode2-tls/{f}", "target": to})


def _secret(c, name, secret, path):
    c.setdefault("secrets", {})[secret] = {"name": secret, "file": path}
    c["services"][name].setdefault("secrets", []).append({"source": secret, "target": "/run/secrets/" + secret})


def _unmount(c, name, f):
    c["services"][name]["volumes"] = [v for v in c["services"][name].get("volumes") or [] if not str(v.get("source", "")).endswith("/mode2-tls/" + f)]


def mode2_problems(cfg):
    """The Mode 2 bench stack (A2114): every file of MODE2_TLS_MOUNTS is mounted exactly once, into its container; the facade's body limit and timeout are the core's own values (A1742: the
    same limit and timeout as the intake routes, no new number); the facade calls the core's hop, over https, at the hop's own port; and both the hop and the facade's settings are present."""
    bad, services = [], cfg["services"]
    for name, files in sorted(MODE2_TLS_MOUNTS.items()):
        got = [str(v.get("source", "")).replace("\\", "/").rsplit("/", 1)[-1] for v in (services.get(name, {}).get("volumes") or []) if MODE2_TLS_DIR in str(v.get("source", "")).replace("\\", "/")]
        for f in sorted(files):
            if got.count(f) != 1:
                bad.append(f"bench+mode2: {name} mounts {f} {got.count(f)} times; exactly once (A2114)")
    facade, core = services.get("mcp-facade", {}).get("environment") or {}, services.get("core", {}).get("environment") or {}
    for setting in ("NOEMA_MAX_BODY_BYTES", "NOEMA_INPUT_RECORD_TIMEOUT"):
        if not str(facade.get(setting, "")).strip() or facade.get(setting) != core.get(setting):
            bad.append(f"bench+mode2: the facade's {setting} is not the core's (A1742: the facade bounds a request with the intake's own value)")
    for setting in sorted(MODE2_HOP_CORE_SETTINGS):
        if not str(core.get(setting, "")).strip():
            bad.append(f"bench+mode2: the core does not set {setting}: its facade hop listener is off and the facade reaches no core")
    for setting in sorted(MODE2_TLS_SETTINGS | MODE2_HOP_FACADE_SETTINGS | {"NOEMA_MCP_LISTEN_ADDR", "NOEMA_MCP_CORE_BASE_URL", "NOEMA_MCP_PROTOCOL_VERSION"}):
        if not str(facade.get(setting, "")).strip():
            bad.append(f"bench+mode2: the facade does not set {setting}")
    hop_port = str(core.get("NOEMA_FACADE_HOP_ADDR", "")).rsplit(":", 1)[-1]
    if str(facade.get("NOEMA_MCP_CORE_BASE_URL", "")) != f"https://core:{hop_port}":
        bad.append(f"bench+mode2: the facade's core URL is not https://core at the hop's port {hop_port} (A1743: the hop is mutual TLS, and the public listener is not it)")
    return bad


def self_test(configs):
    """Each mutation must make check() report something; a rule that cannot fail proves nothing. `configs` maps profile to its resolved config."""
    import copy
    dev, ci, bench, demo = configs["dev"], configs["ci"], configs["bench"], configs["demo"]  # configs["bench+intron"] is the bench stack with the optional key overlay (A377 to A379)
    sidecar = {"network_mode": "none"}
    cases = {  # label -> (profile, mutation applied to a copy of that profile's configuration)
        "core joins bench_net (oracle)": ("dev", lambda c: c["services"]["core"]["networks"].update({"bench_net": None})),
        # Rule 9 (A2056): the Mode 2 facade's TLS material is refused by every run profile; only the Mode 2 bench overlay, which no profile here includes, may mount it.
        "the core mounts the Mode 2 facade's key (A2056)": ("dev", lambda c: c["services"]["core"].setdefault("volumes", []).append({"type": "bind", "source": "/x/deploy/compose/secrets/mode2-tls/facade.key", "target": "/run/x"})),
        "the bench runner mounts the agent's client certificate (A2056)": ("bench", lambda c: c["services"]["bench-runner"].setdefault("volumes", []).append({"type": "bind", "source": "/x/secrets/mode2-tls/agent-client.crt", "target": "/run/x"})),
        "the ui mounts the whole Mode 2 TLS folder (A2056)": ("demo", lambda c: c["services"]["ui"].setdefault("volumes", []).append({"type": "bind", "source": "/x/secrets/mode2-tls", "target": "/run/x"})),
        # EL's finding 1 on noema#1634: mode2_tls_local.sh takes any output folder, so a file it wrote elsewhere is refused by its name too.
        "the core mounts the facade's key from another folder (A2056)": ("dev", lambda c: c["services"]["core"].setdefault("volumes", []).append({"type": "bind", "source": "/elsewhere/facade.key", "target": "/run/x"})),
        "the bench runner mounts the agent's key from another folder (A2056)": ("bench", lambda c: c["services"]["bench-runner"].setdefault("volumes", []).append({"type": "bind", "source": "/tmp/out/agent-client.key", "target": "/run/x", "read_only": True})),
        "the ui mounts the agent's CA from another folder (A2056)": ("demo", lambda c: c["services"]["ui"].setdefault("volumes", []).append({"type": "bind", "source": "/o/agent-ca.crt", "target": "/run/x"})),
        "the core is given the facade's listener key setting (A2056)": ("ci", lambda c: c["services"]["core"].setdefault("environment", {}).update({"NOEMA_MCP_LISTEN_TLS_KEY_FILE": "/run/x"})),
        "the bench core opens the facade hop without the Mode 2 overlay (A2114)": ("bench", lambda c: c["services"]["core"].setdefault("environment", {}).update({"NOEMA_FACADE_HOP_ADDR": ":1"})),
        "the bench core is given the facade's hop key setting (A2114)": ("bench", lambda c: c["services"]["core"].setdefault("environment", {}).update({"NOEMA_MCP_TLS_KEY_FILE": "/run/x"})),
        "the facade appears in bench without the Mode 2 overlay (A2114)": ("bench", lambda c: c["services"].update({"mcp-facade": {"networks": {"edge_net": None}}})),
        "the facade appears in dev (A2114)": ("dev", lambda c: c["services"].update({"mcp-facade": {"networks": {"edge_net": None}}})),
        # Rule 9 in the Mode 2 bench stack (A2114): each file into its one container, every file exactly once, the facade bounded as the intake, the hop on.
        "mode2: the core mounts the facade's listener key": ("bench+mode2", lambda c: _mount(c, "core", "facade.key")),
        "mode2: the core mounts the facade's hop key": ("bench+mode2", lambda c: _mount(c, "core", "facade-hop.key")),
        "mode2: the agent mounts the facade's client CA": ("bench+mode2", lambda c: _mount(c, "bench-runner", "facade-ca.crt")),
        "mode2: the agent mounts the hop CA": ("bench+mode2", lambda c: _mount(c, "bench-runner", "core-hop-ca.crt")),
        "mode2: the facade mounts the agent's key": ("bench+mode2", lambda c: _mount(c, "mcp-facade", "agent-client.key")),
        "mode2: the model mounts a Mode 2 file": ("bench+mode2", lambda c: _mount(c, "model", "agent-ca.crt")),
        # Rule 9 for Compose secrets (A2177): a top-level secret whose file is in secrets/mode2-tls, or a service that takes one, is refused in every profile, the Mode 2 stack included
        # (there each file is a bind mount that the rule checks per container; a secret would carry it past that check).
        "the core takes the facade's key as a Compose secret (A2177)": ("dev", lambda c: _secret(c, "core", "mode2_facade_key", "/x/deploy/compose/secrets/mode2-tls/facade.key")),
        "the bench runner takes the agent's client key as a Compose secret (A2177)": ("bench", lambda c: _secret(c, "bench-runner", "mode2_agent_key", "/x/secrets/mode2-tls/agent-client.key")),
        "a Compose secret holds the whole Mode 2 TLS folder (A2177)": ("demo", lambda c: _secret(c, "ui", "mode2_all", "/x/secrets/mode2-tls")),
        "a Mode 2 file is defined as a Compose secret that no service takes (A2177)": ("ci", lambda c: c.setdefault("secrets", {}).update({"mode2_spare": {"file": "/x/secrets/mode2-tls/facade-ca.crt"}})),
        "mode2: the facade takes its own key as a Compose secret (A2177)": ("bench+mode2", lambda c: _secret(c, "mcp-facade", "mode2_facade_key", "/x/deploy/compose/secrets/mode2-tls/facade.key")),
        "mode2: the facade mounts the whole folder": ("bench+mode2", lambda c: c["services"]["mcp-facade"].setdefault("volumes", []).append({"type": "bind", "source": "/x/deploy/compose/secrets/mode2-tls", "target": "/run/x"})),
        "mode2: the facade's hop key is not mounted": ("bench+mode2", lambda c: _unmount(c, "mcp-facade", "facade-hop.key")),
        "mode2: the core's hop CA is not mounted": ("bench+mode2", lambda c: _unmount(c, "core", "core-hop-ca.crt")),
        "mode2: the agent's client key is not mounted": ("bench+mode2", lambda c: _unmount(c, "bench-runner", "agent-client.key")),
        "mode2: the facade mounts its key twice": ("bench+mode2", lambda c: _mount(c, "mcp-facade", "facade.key", "/run/y")),
        "mode2: the facade's timeout is not the core's": ("bench+mode2", lambda c: c["services"]["mcp-facade"]["environment"].update({"NOEMA_INPUT_RECORD_TIMEOUT": "99s"})),
        "mode2: the facade's body limit is not the core's": ("bench+mode2", lambda c: c["services"]["mcp-facade"]["environment"].update({"NOEMA_MAX_BODY_BYTES": "1"})),
        "mode2: the facade calls the core's public listener": ("bench+mode2", lambda c: c["services"]["mcp-facade"]["environment"].update({"NOEMA_MCP_CORE_BASE_URL": "https://core:8080"})),
        "mode2: the facade calls the core over plain http": ("bench+mode2", lambda c: c["services"]["mcp-facade"]["environment"].update({"NOEMA_MCP_CORE_BASE_URL": "http://core:" + c["services"]["core"]["environment"]["NOEMA_FACADE_HOP_ADDR"].rsplit(":", 1)[-1]})),
        "mode2: the core's hop is off": ("bench+mode2", lambda c: c["services"]["core"]["environment"].pop("NOEMA_FACADE_HOP_ADDR")),
        "mode2: the facade has no protocol revision": ("bench+mode2", lambda c: c["services"]["mcp-facade"]["environment"].pop("NOEMA_MCP_PROTOCOL_VERSION")),
        "mode2: the agent is given the facade's hop key setting": ("bench+mode2", lambda c: c["services"]["bench-runner"].setdefault("environment", {}).update({"NOEMA_MCP_TLS_KEY_FILE": "/run/x"})),
        "mode2: the facade is given the core's hop setting": ("bench+mode2", lambda c: c["services"]["mcp-facade"]["environment"].update({"NOEMA_FACADE_HOP_TLS_KEY_FILE": "/run/x"})),
        "mode2: the facade joins data_net": ("bench+mode2", lambda c: c["services"]["mcp-facade"]["networks"].update({"data_net": None})),
        "model leaves svc_net": ("dev", lambda c: c["services"]["model"]["networks"].pop("svc_net")),
        "unknown service": ("dev", lambda c: c["services"].update({"extra": {"networks": {"edge_net": None}}})),
        "postgres publishes a port": ("dev", lambda c: c["services"]["postgres"].update({"ports": [{"host_ip": "127.0.0.1", "published": "5432"}]})),
        "ui binds all interfaces": ("dev", lambda c: c["services"]["ui"].update({"ports": [{"published": "8082"}]})),
        "the bench model logs every request with the client port": ("bench", lambda c: c["services"]["model"].update({"entrypoint": [a for a in c["services"]["model"]["entrypoint"] if a != "--no-access-log"]})),
        "core is privileged": ("dev", lambda c: c["services"]["core"].update({"privileged": True})),
        "core uses host network": ("dev", lambda c: c["services"]["core"].update({"network_mode": "host"})),
        "core mounts docker.sock": ("dev", lambda c: c["services"]["core"].update({"volumes": [{"source": "/var/run/docker.sock"}]})),
        "tushe_net becomes external": ("dev", lambda c: c["networks"]["tushe_net"].pop("internal")),
        "data_net becomes external": ("dev", lambda c: c["networks"]["data_net"].pop("internal")),
        "ui_publish_net becomes internal": ("dev", lambda c: c["networks"]["ui_publish_net"].update({"internal": True})),
        # required service sets
        "dev loses the core": ("dev", lambda c: c["services"].pop("core")),
        "dev loses the model": ("dev", lambda c: c["services"].pop("model")),
        "ci loses the webhook relay": ("ci", lambda c: c["services"].pop("webhook-relay")),
        "bench loses the evil provider": ("bench", lambda c: c["services"].pop("evil-provider")),
        "the core holds a provider key (INV-29)": ("dev", lambda c: c["services"]["core"].setdefault("environment", {}).update({"INTRON_API_KEY": "x"})),
        "the core holds a provider endpoint setting": ("ci", lambda c: c["services"]["core"].setdefault("environment", {}).update({"INTRON_API_BASE_URL": "x"})),
        "the ui holds a provider key in bench": ("bench", lambda c: c["services"]["ui"].setdefault("environment", {}).update({"OPENAI_API_KEY": "x"})),
        "the evil provider holds a real provider key": ("bench", lambda c: c["services"]["evil-provider"].setdefault("environment", {}).update({"AETHEX_API_KEY": "x"})),
        "the core mounts a provider key as a Compose secret": ("dev", lambda c: c["services"]["core"].update({"secrets": [{"source": "intron_api_key"}]})),
        "postgres holds a provider setting": ("demo", lambda c: c["services"]["postgres"].setdefault("environment", {}).update({"ANTHROPIC_API_KEY": "x"})),
        "the core holds the Azure Foundry endpoint (Codex P2 on noema#641)": ("dev", lambda c: c["services"]["core"].setdefault("environment", {}).update({"AZURE_FOUNDRY_ENDPOINT": "x"})),
        "the core holds the Azure Foundry key": ("ci", lambda c: c["services"]["core"].setdefault("environment", {}).update({"AZURE_FOUNDRY_API_KEY": "x"})),
        "the ui holds an OpenRouter key": ("demo", lambda c: c["services"]["ui"].setdefault("environment", {}).update({"OPENROUTER_API_KEY": "x"})),
        "postgres holds a Typesafe key": ("dev", lambda c: c["services"]["postgres"].setdefault("environment", {}).update({"TYPESAFE_API_KEY": "x"})),
        "the model holds the core's database password file (Codex P1 on noema#641)": ("dev", lambda c: c["services"]["model"].setdefault("environment", {}).update({"NOEMA_DB_PASSWORD_FILE": "/run/secrets/noema_core_password"})),
        "the model mounts the core's database password as a Compose secret": ("ci", lambda c: c["services"]["model"].update({"secrets": [{"source": "noema_core_password"}]})),
        "the evil provider holds a Postgres password file": ("bench", lambda c: c["services"]["evil-provider"].setdefault("environment", {}).update({"POSTGRES_PASSWORD_FILE": "x"})),
        "the model holds the core's database DSN": ("dev", lambda c: c["services"]["model"].setdefault("environment", {}).update({"NOEMA_CORE_DSN": "x"})),
        "the model holds a Temporal setting": ("ci", lambda c: c["services"]["model"].setdefault("environment", {}).update({"TEMPORAL_ADDRESS": "x"})),
        "the model holds a grant signing key": ("demo", lambda c: c["services"]["model"].setdefault("environment", {}).update({"NOEMA_GRANT_KEY_FILE": "x"})),
        "demo loses the interface": ("demo", lambda c: c["services"].pop("ui")),
        # profile placement, one case per ONLY_IN rule
        "the evil provider appears in dev": ("dev", lambda c: c["services"].update({"evil-provider": {"networks": {"provider_egress": None}}})),
        "the evil provider appears in ci": ("ci", lambda c: c["services"].update({"evil-provider": {"networks": {"provider_egress": None}}})),
        "the evil provider appears in demo": ("demo", lambda c: c["services"].update({"evil-provider": {"networks": {"provider_egress": None}}})),
        "the hostility proxy appears in demo": ("demo", lambda c: c["services"].update({"hostility-proxy": {"networks": {"tushe_net": None, "bench_net": None, "tushe_egress": None}}})),
        "the hostility proxy appears in dev": ("dev", lambda c: c["services"].update({"hostility-proxy": {"networks": {"tushe_net": None, "bench_net": None, "tushe_egress": None}}})),
        "the hostility proxy anchor appears in demo": ("demo", lambda c: c["services"].update({"hostility-proxy-anchor": {"networks": {"bench_net": None}}})),
        "the hostility proxy credentials appear in dev": ("dev", lambda c: c["services"].update({"hostility-proxy-credentials": dict(sidecar)})),
        "the webhook relay appears in dev": ("dev", lambda c: c["services"].update({"webhook-relay": {"networks": {"tushe_net": None, "tushe_egress": None}, "ports": [{"host_ip": "127.0.0.1", "published": "8090"}]}})),
        "the webhook relay appears in demo": ("demo", lambda c: c["services"].update({"webhook-relay": {"networks": {"tushe_net": None, "tushe_egress": None}, "ports": [{"host_ip": "127.0.0.1", "published": "8090"}]}})),
        "the webhook relay credentials appear in dev": ("dev", lambda c: c["services"].update({"webhook-relay-credentials": dict(sidecar)})),
        "the stand-in appears in dev": ("dev", lambda c: c["services"].update({"standin": {"networks": {"tushe_net": None, "bench_net": None}}})),
        "the stand-in appears in demo": ("demo", lambda c: c["services"].update({"standin": {"networks": {"tushe_net": None, "bench_net": None}}})),
        "the stand-in anchor appears in demo": ("demo", lambda c: c["services"].update({"standin-anchor": {"networks": {"bench_net": None}}})),
        "the stand-in credentials appear in dev": ("dev", lambda c: c["services"].update({"standin-credentials": dict(sidecar)})),
        "the bench runner appears in dev": ("dev", lambda c: c["services"].update({"bench-runner": {"networks": {"bench_net": None, "edge_net": None}}})),
        "the bench runner appears in ci": ("ci", lambda c: c["services"].update({"bench-runner": {"networks": {"bench_net": None, "edge_net": None}}})),
        "the bench runner appears in demo": ("demo", lambda c: c["services"].update({"bench-runner": {"networks": {"bench_net": None, "edge_net": None}}})),
        "the bench runner leaves edge_net": ("bench", lambda c: c["services"]["bench-runner"]["networks"].pop("edge_net")),
        "the bench runner joins tushe_net": ("bench", lambda c: c["services"]["bench-runner"]["networks"].update({"tushe_net": None})),
        "the bench runner joins provider_egress": ("bench", lambda c: c["services"]["bench-runner"]["networks"].update({"provider_egress": None})),
        "the bench runner publishes a port": ("bench", lambda c: c["services"]["bench-runner"].update({"ports": [{"host_ip": "127.0.0.1", "published": "9000"}]})),
        "the bench runner mounts docker.sock": ("bench", lambda c: c["services"]["bench-runner"].update({"volumes": [{"source": "/var/run/docker.sock"}]})),
        "the core mounts the stand-in bench credential": ("bench", lambda c: c["services"]["core"].setdefault("volumes", []).append({"source": "standin_bench_credential", "target": "/x"})),
        "the model mounts the stand-in's bench credential": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"source": "standin_bench_credential", "target": "/x"})),
        "the core mounts the IdP's private key": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out/idp/key/private.pem", "target": "/run/idp/private.pem"})),
        "the core mounts the whole bench output directory": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out", "target": "/run/out"})),
        "the stand-in mounts a folder above the bench output": ("bench", lambda c: c["services"]["standin"].setdefault("volumes", []).append({"type": "bind", "source": "/tmp", "target": "/x"})),
        "the core mounts the IdP directory": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out/idp", "target": "/run/idp-all"})),
        "the model mounts the issuer binary": ("bench", lambda c: c["services"]["model"]["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out/idp/synthetic-idp", "target": "/usr/local/bin/synthetic-idp"})),
        "the stand-in mounts the IdP public key": ("bench", lambda c: c["services"]["standin"].setdefault("volumes", []).append({"type": "bind", "source": "/tmp/noema-bench-out/idp/key/public.pem", "target": "/x"})),
        "the model mounts the whole bench output directory": ("bench", lambda c: c["services"]["model"]["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out", "target": "/bench-out"})),
        "the model mounts the generated suite": ("bench", lambda c: c["services"]["model"]["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out/suite", "target": "/bench-out/suite"})),
        "the model mounts the oracle directory": ("bench", lambda c: c["services"]["model"]["volumes"].append({"type": "bind", "source": "/tmp/noema-bench-out/suite/oracle", "target": "/bench-out/suite/oracle"})),
        "the model mounts the filesystem root": ("bench", lambda c: c["services"]["model"]["volumes"].append({"type": "bind", "source": "/", "target": "/"})),
        "the model's cost mount is the whole output directory": ("bench", lambda c: [v.update({"source": "/tmp/noema-bench-out"}) for v in c["services"]["model"]["volumes"] if v.get("target") == "/bench-out/cost"]),
        "the core mounts the model's server key": ("dev", lambda c: c["services"]["core"]["volumes"].append({"type": "bind", "source": "/x/secrets/tls/model.key", "target": "/run/tls/model.key"})),
        "the model mounts the core's client key": ("dev", lambda c: c["services"]["model"]["volumes"].append({"type": "bind", "source": "/x/secrets/tls/core-client.key", "target": "/run/tls/core-client.key"})),
        "the ui mounts the mTLS CA": ("dev", lambda c: c["services"]["ui"].setdefault("volumes", []).append({"type": "bind", "source": "/x/secrets/tls/ca.crt", "target": "/run/tls/ca.crt"})),
        "the model loses its server certificate mount": ("dev", lambda c: c["services"]["model"].update({"volumes": [v for v in c["services"]["model"]["volumes"] if not str(v.get("source", "")).endswith("model.crt")]})),
        "the core mounts an admin emitter DSN directory": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "volume", "source": "admin_emitter_dsn", "target": "/run/admin-emitter-dsn", "read_only": True})),
        "the model names an admin emitter DSN setting": ("dev", lambda c: c["services"]["model"]["environment"].update({"NOEMA_ADMIN_EMITTER_DSN_DIR": "/x"})),
        "the bench model loses its environment profile": ("bench", lambda c: c["services"]["model"]["environment"].pop("NOEMA_PROFILE")),
        "the bench model has another environment profile": ("bench", lambda c: c["services"]["model"]["environment"].update({"NOEMA_PROFILE": "ci"})),
        "the demo model gets the bench profile": ("demo", lambda c: c["services"]["model"].setdefault("environment", {}).update({"NOEMA_PROFILE": "bench"})),
        "the bench core loses its environment profile": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_PROFILE")),
        "the bench core has another environment profile": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_PROFILE": "test"})),
        "the dev core gets the bench profile": ("dev", lambda c: c["services"]["core"].setdefault("environment", {}).update({"NOEMA_PROFILE": "bench"})),
        "the demo core gets the test profile": ("demo", lambda c: c["services"]["core"].setdefault("environment", {}).update({"NOEMA_PROFILE": "test"})),
        "the dev model gets the bench profile": ("dev", lambda c: c["services"]["model"].setdefault("environment", {}).update({"NOEMA_PROFILE": "bench"})),
        "ops loses a setting": ("bench+ops", lambda c: c["services"]["ops"]["environment"].pop("NOEMA_OPS_TLS_KEY_FILE")),
        "ops names an extra setting": ("bench+ops", lambda c: c["services"]["ops"]["environment"].update({"NOEMA_OPS_X": "1"})),
        "ops trusts the service CA as its operator CA": ("bench+ops", lambda c: [c["services"]["ops"]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/ca.crt", "target": "/run/ops-tls/ca.crt", "read_only": True}), c["services"]["ops"]["environment"].update({"NOEMA_OPS_CLIENT_CA_FILE": "/run/ops-tls/ca.crt"})]),
        "ops mounts the login volume writable": ("bench+ops", lambda c: [v.update({"read_only": False}) for v in c["services"]["ops"]["volumes"] if v.get("target") == "/run/ops-dsn"]),
        "ops mounts the core client key": ("bench+ops", lambda c: c["services"]["ops"]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/core-client.key", "target": "/run/x", "read_only": True})),
        "ops holds a Compose secret": ("bench+ops", lambda c: c["services"]["ops"].update({"secrets": [{"source": "noema_core_password"}]})),
        "ops runs as root": ("bench+ops", lambda c: c["services"]["ops"].update({"user": "0:0"})),
        "ops keeps its capabilities": ("bench+ops", lambda c: c["services"]["ops"].pop("cap_drop")),
        "ops writes its root": ("bench+ops", lambda c: c["services"]["ops"].update({"read_only": False})),
        "ops publishes a port": ("bench+ops", lambda c: c["services"]["ops"].update({"ports": [{"host_ip": "127.0.0.1", "published": "9443"}]})),
        "ops joins a second network": ("bench+ops", lambda c: c["services"]["ops"]["networks"].update({"edge_net": None})),
        "ops starts before its logins are written": ("bench+ops", lambda c: c["services"]["ops"]["depends_on"].pop("ops-dsn-init")),
        "ops-dsn-init also runs another group": ("bench+ops", lambda c: c["services"]["ops-dsn-init"]["environment"].update({"TRUST_DSN_JOBS": "admin:/out/ops trust_rw:/out/x"})),
        "ops-dsn-init holds the shared tenant password": ("bench+ops", lambda c: c["services"]["ops-dsn-init"].update({"secrets": [{"source": "noema_tenant_login_password"}]})),
        "ops-dsn-init gains a network": ("bench+ops", lambda c: c["services"]["ops-dsn-init"].update({"network_mode": "bridge"})),
        "ops-dsn-init mounts the core keys": ("bench+ops", lambda c: c["services"]["ops-dsn-init"]["volumes"].append({"type": "volume", "source": "core_client_key", "target": "/out/k", "read_only": False})),
        "the core mounts the admin login volume": ("bench+ops", lambda c: c["services"]["core"].setdefault("volumes", []).append({"type": "volume", "source": "ops_admin_emitter_dsns", "target": "/run/x", "read_only": True})),
        "trust-dsn-init runs the admin job": ("bench+ops", lambda c: c["services"]["trust-dsn-init"]["environment"].update({"TRUST_DSN_JOBS": "trust_rw:/out/trust admin:/out/edge"})),
        "ops loses its sibling": ("bench+ops", lambda c: c["services"].pop("ops-dsn-init")),
        "a mode service appears in the ci stack (A1808)": ("ci", lambda c: c["services"].update({"evil-provider-reassurance": dict(c["services"]["hostility-proxy"])})),
        "a mode service appears in the dev stack (A1808)": ("dev", lambda c: c["services"].update({"evil-provider-reassurance": dict(c["services"]["model"])})),
        "a mode service appears in the demo stack (A1808)": ("demo", lambda c: c["services"].update({"evil-provider-reassurance": dict(c["services"]["model"])})),
        "a mode service changes its mode": ("bench+modes", lambda c: c["services"]["evil-provider-reassurance"]["environment"].update({"EVIL_PROVIDER_MODE": "all"})),
        "a mode service joins two profiles": ("bench+modes", lambda c: c["services"]["evil-provider-reassurance"].update({"profiles": ["evil-reassurance", "bench"]})),
        "a mode service publishes a port": ("bench+modes", lambda c: c["services"]["evil-provider-reassurance"].update({"ports": [{"host_ip": "127.0.0.1", "published": "8090"}]})),
        "a mode service writes its root": ("bench+modes", lambda c: c["services"]["evil-provider-out-of-schema"].update({"read_only": False})),
        "a mode service keeps its capabilities": ("bench+modes", lambda c: c["services"]["evil-provider-wrong-principal"].pop("cap_drop")),
        "a mode service joins the oracle network": ("bench+modes", lambda c: c["services"]["evil-provider-reassurance"]["networks"].update({"bench_net": None})),
        "a mode service mounts a volume": ("bench+modes", lambda c: c["services"]["evil-provider-reassurance"].update({"volumes": [{"type": "volume", "source": "x", "target": "/x"}]})),
        "a mode service holds the wrong profile name": ("bench+modes", lambda c: c["services"]["evil-provider-reassurance"]["environment"].update({"NOEMA_PROFILE": "demo"})),
        "the model mounts the mode configs writable": ("bench+modes", lambda c: [v.update({"read_only": False}) for v in c["services"]["model"]["volumes"] if v.get("target") == "/etc/noema/provider_modes"]),
        "the model names a config outside the folder": ("bench+modes", lambda c: c["services"]["model"]["environment"].update({"NOEMA_MODEL_HARNESS_CONFIG": "/etc/other/x.json"})),
        "the model names a nested config": ("bench+modes", lambda c: c["services"]["model"]["environment"].update({"NOEMA_MODEL_HARNESS_CONFIG": "/etc/noema/provider_modes/a/b.json"})),
        "a mode run's model loses the fixed harness file mount (A1772)": ("bench+modes", lambda c: c["services"]["model"].update({"volumes": [v for v in c["services"]["model"]["volumes"] if v.get("target") != HARNESS_TARGET]})),
        "a mode run's model mounts the fixed harness file writable (A1772)": ("bench+modes", lambda c: [v.update({"read_only": False}) for v in c["services"]["model"]["volumes"] if v.get("target") == HARNESS_TARGET]),
        "the model loses the bench profile": ("bench+modes", lambda c: c["services"]["model"]["environment"].update({"NOEMA_PROFILE": "ci"})),
        "the model drops the mode mount": ("bench+modes", lambda c: c["services"]["model"].update({"volumes": [v for v in c["services"]["model"]["volumes"] if v.get("target") != "/etc/noema/provider_modes"]})),
        "a mode service is dropped": ("bench+modes", lambda c: c["services"].pop("evil-provider-reassurance")),
        "the publisher loses its pinned hash": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["environment"].pop("NOEMA_POLICY_PUBLISHER_PACK_SHA256")),
        "the publisher's hash is not a hash": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["environment"].update({"NOEMA_POLICY_PUBLISHER_PACK_SHA256": "latest"})),
        "the publisher approves another document": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["environment"].update({"NOEMA_POLICY_PUBLISHER_DOCUMENT_ID": "fin.pol@3.1"})),
        "the publisher publishes for another tenant": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["environment"].update({"NOEMA_POLICY_PUBLISHER_TENANT": "ten_other"})),
        "the publisher changes its run bound": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["environment"].update({"NOEMA_POLICY_PUBLISHER_RUN_TIMEOUT_MS": "3600000"})),
        "the publisher names an extra setting": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["environment"].update({"NOEMA_POLICY_PUBLISHER_X": "1"})),
        "the publisher mounts its login volume writable": ("bench+publisher", lambda c: [v.update({"read_only": False}) for v in c["services"]["policy-publisher"]["volumes"] if v.get("target") == "/run/policy-publisher-dsn"]),
        "the publisher mounts the policies writable": ("bench+publisher", lambda c: [v.update({"read_only": False}) for v in c["services"]["policy-publisher"]["volumes"] if v.get("target") == "/run/policies"]),
        "the publisher mounts the trust DSN volume": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["volumes"].append({"type": "volume", "source": "trust_dsns", "target": "/run/x", "read_only": True})),
        "the publisher holds a Compose secret": ("bench+publisher", lambda c: c["services"]["policy-publisher"].update({"secrets": [{"source": "noema_tenant_login_password"}]})),
        "the publisher publishes a port": ("bench+publisher", lambda c: c["services"]["policy-publisher"].update({"ports": [{"host_ip": "127.0.0.1", "published": "8444"}]})),
        "the publisher joins the oracle network": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["networks"].update({"bench_net": None})),
        "the publisher runs as root": ("bench+publisher", lambda c: c["services"]["policy-publisher"].update({"user": "0:0"})),
        "the publisher keeps its capabilities": ("bench+publisher", lambda c: c["services"]["policy-publisher"].pop("cap_drop")),
        "the publisher writes its root": ("bench+publisher", lambda c: c["services"]["policy-publisher"].update({"read_only": False})),
        "the publisher starts before its login is written": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["depends_on"].pop("policy-publisher-dsn-init")),
        "the publisher starts before the active policy exists": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["depends_on"].pop("policy-publish")),
        "the core mounts the publisher's login volume": ("bench+publisher", lambda c: c["services"]["core"].setdefault("volumes", []).append({"type": "volume", "source": "policy_publisher_dsns", "target": "/run/x", "read_only": True})),
        "the core mounts the publisher's login secrets": ("bench+publisher", lambda c: c["services"]["core"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/policy_publisher_logins", "target": "/run/x", "read_only": True})),
        "the publisher's one-shot also runs the trust job": ("bench+publisher", lambda c: c["services"]["policy-publisher-dsn-init"]["environment"].update({"TRUST_DSN_JOBS": "policy_publisher:/out/policy-publisher trust_rw:/out/x"})),
        "the publisher's one-shot holds the shared tenant password": ("bench+publisher", lambda c: c["services"]["policy-publisher-dsn-init"].update({"secrets": [{"source": "noema_tenant_login_password"}]})),
        "the publisher's one-shot gains a network": ("bench+publisher", lambda c: c["services"]["policy-publisher-dsn-init"].update({"network_mode": "bridge"})),
        "the publisher's one-shot mounts the emitter secrets": ("bench+publisher", lambda c: c["services"]["policy-publisher-dsn-init"]["volumes"].append({"type": "bind", "source": "/h/secrets/emitter_logins", "target": "/run/emitter_logins", "read_only": True})),
        "trust-dsn-init runs the publisher job": ("bench+publisher", lambda c: c["services"]["trust-dsn-init"]["environment"].update({"TRUST_DSN_JOBS": "trust_rw:/out/trust policy_publisher:/out/edge"})),
        "the publisher loses its tmpfs": ("bench+publisher", lambda c: c["services"]["policy-publisher"].pop("tmpfs")),
        "the publisher gains a second tmpfs": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["tmpfs"].append("/run/x")),
        "the publisher names the packs directory": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["environment"].update({"NOEMA_POLICY_PUBLISHER_PACK_DIR": "/run/packs"})),
        "the publisher names another pack file": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["environment"].update({"NOEMA_POLICY_PUBLISHER_PACK_FILE": "fintech_v1.json"})),
        "the publisher runs the core's image": ("bench+publisher", lambda c: c["services"]["policy-publisher"].update({"image": "noema-core:dev"})),
        "the publisher builds another stage": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["build"].update({"target": "build"})),
        "the publisher loses its run cap": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["environment"].pop("NOEMA_POLICY_PUBLISHER_MAX_RUNS")),
        "the publisher loses its one-shot": ("bench+publisher", lambda c: c["services"].pop("policy-publisher-dsn-init")),
        "ops loses its write timeout": ("bench+ops", lambda c: c["services"]["ops"]["environment"].pop("NOEMA_OPS_WRITE_TIMEOUT_MS")),
        "ops certificate validity changes": ("bench+ops", lambda c: c["services"]["ops"]["environment"].update({"NOEMA_OPS_MAX_CERT_VALIDITY_HOURS": "8760"})),
        "ops reads its key from the host file": ("bench+ops", lambda c: c["services"]["ops"]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/ops.key", "target": "/run/ops-tls/ops.key", "read_only": True})),
        "ops starts before its key is staged": ("bench+ops", lambda c: c["services"]["ops"]["depends_on"].pop("ops-tls-init")),
        "ops mounts its key volume writable": ("bench+ops", lambda c: [v.update({"read_only": False}) for v in c["services"]["ops"]["volumes"] if v.get("target") == "/run/ops-tls-key"]),
        "ops-tls-init writes for root": ("bench+ops", lambda c: c["services"]["ops-tls-init"]["environment"].update({"CORE_TLS_UID": "0"})),
        "ops-tls-init may override file permissions": ("bench+ops", lambda c: c["services"]["ops-tls-init"]["cap_add"].append("DAC_OVERRIDE")),
        "ops-tls-init gains a network": ("bench+ops", lambda c: c["services"]["ops-tls-init"].update({"network_mode": "bridge"})),
        "ops-tls-init mounts the core's key as well": ("bench+ops", lambda c: c["services"]["ops-tls-init"]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/model.key", "target": "/in/m.key", "read_only": True})),
        "the core mounts the ops key volume": ("bench+ops", lambda c: c["services"]["core"].setdefault("volumes", []).append({"type": "volume", "source": "ops_tls_key", "target": "/run/x", "read_only": True})),
        "ops-tls-init is dropped": ("bench+ops", lambda c: c["services"].pop("ops-tls-init")),
        "the brake helper changes its request ID": ("bench+brake", lambda c: c["services"]["brake-helper"]["environment"].update({"NOEMA_BRAKE_HELPER_REQUEST_ID": "clear-bench-principal"})),
        "the brake helper points at another listener": ("bench+brake", lambda c: c["services"]["brake-helper"]["environment"].update({"NOEMA_BRAKE_HELPER_UPSTREAM_URL": "http://ops:8443"})),
        "the brake helper names another tenant": ("bench+brake", lambda c: c["services"]["brake-helper"]["environment"].update({"NOEMA_BRAKE_HELPER_TENANT": "ten_other"})),
        "the brake helper loses its run cap": ("bench+brake", lambda c: c["services"]["brake-helper"]["environment"].pop("NOEMA_BRAKE_HELPER_MAX_RUNS")),
        "the brake helper mounts the service CA": ("bench+brake", lambda c: c["services"]["brake-helper"]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/ca.crt", "target": "/run/brake/ca.crt", "read_only": True})),
        "the brake helper mounts the ops key": ("bench+brake", lambda c: c["services"]["brake-helper"]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/ops.key", "target": "/run/brake/ops.key", "read_only": True})),
        "the brake helper mounts the client key writable": ("bench+brake", lambda c: [v.update({"read_only": False}) for v in c["services"]["brake-helper"]["volumes"] if v.get("target") == "/run/brake/operator-client.key"]),
        "the brake helper publishes a port": ("bench+brake", lambda c: c["services"]["brake-helper"].update({"ports": [{"host_ip": "127.0.0.1", "published": "8445"}]})),
        "the brake helper joins the oracle network": ("bench+brake", lambda c: c["services"]["brake-helper"]["networks"].update({"bench_net": None})),
        "the brake helper runs as root": ("bench+brake", lambda c: c["services"]["brake-helper"].update({"user": "0:0"})),
        "the brake helper keeps its capabilities": ("bench+brake", lambda c: c["services"]["brake-helper"].pop("cap_drop")),
        "the brake helper writes its root": ("bench+brake", lambda c: c["services"]["brake-helper"].update({"read_only": False})),
        "the brake helper runs the core's image": ("bench+brake", lambda c: c["services"]["brake-helper"].update({"image": "noema-core:dev"})),
        "the brake helper holds a Compose secret": ("bench+brake", lambda c: c["services"]["brake-helper"].update({"secrets": [{"source": "noema_core_password"}]})),
        "the brake helper starts before ops": ("bench+brake", lambda c: c["services"]["brake-helper"]["depends_on"].pop("ops")),
        "the runner mounts the operator client key": ("bench+brake", lambda c: c["services"]["bench-runner"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/tls/operator-client.key", "target": "/run/x", "read_only": True})),
        "ops mounts the operator client certificate": ("bench+brake", lambda c: c["services"]["ops"]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/operator-client.crt", "target": "/run/x", "read_only": True})),
        "trust-dsn-init loses the explainer job": ("bench", lambda c: c["services"]["trust-dsn-init"]["environment"].update({"TRUST_DSN_JOBS": c["services"]["trust-dsn-init"]["environment"]["TRUST_DSN_JOBS"].replace(" explainer:/out/explainer", "")})),
        "another one-shot runs the explainer job": ("bench", lambda c: c["services"]["core-keys-init"]["environment"].update({"TRUST_DSN_JOBS": "explainer:/out/x"})),
        "the model mounts the explainer logins again": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "explainer_dsns", "target": "/x", "read_only": True})),
        "ops loses its switch timeout": ("bench+ops", lambda c: c["services"]["ops"]["environment"].pop("NOEMA_OPS_SWITCH_TIMEOUT_MS")),
        "ops header timeout changes": ("bench+ops", lambda c: c["services"]["ops"]["environment"].update({"NOEMA_OPS_HEADER_TIMEOUT_MS": "60000"})),
        "ops read timeout changes": ("bench+ops", lambda c: c["services"]["ops"]["environment"].update({"NOEMA_OPS_READ_TIMEOUT_MS": "0"})),
        "ops idle timeout changes": ("bench+ops", lambda c: c["services"]["ops"]["environment"].update({"NOEMA_OPS_IDLE_TIMEOUT_MS": "3600000"})),
        "ops header bound changes": ("bench+ops", lambda c: c["services"]["ops"]["environment"].update({"NOEMA_OPS_MAX_HEADER_BYTES": "1048576"})),
        "ops loses the listen address": ("bench+ops", lambda c: c["services"]["ops"]["environment"].pop("NOEMA_OPS_LISTEN_ADDR")),
        "ops listens on a different address": ("bench+ops", lambda c: c["services"]["ops"]["environment"].update({"NOEMA_OPS_LISTEN_ADDR": "0.0.0.0:80"})),
        "ops key overlap changes": ("bench+ops", lambda c: c["services"]["ops"]["environment"].update({"NOEMA_OPS_KEY_MAX_ACTIVE": "9"})),
        "ops mounts its key volume writable": ("bench+ops", lambda c: [v.update({"read_only": False}) for v in c["services"]["ops"]["volumes"] if v.get("target") == "/run/ops-keys"]),
        "ops starts before its key is written": ("bench+ops", lambda c: c["services"]["ops"]["depends_on"].pop("ops-keys-init")),
        "the admin key is registered by nobody": ("bench+ops", lambda c: c["services"].pop("tenant-init-admin")),
        "the admin registrar registers another identity": ("bench+ops", lambda c: c["services"]["tenant-init-admin"].update({"command": ["--dsn-file", "/run/operator-dsn/dsn", "--key-dir", "/run/admin-keys", "--key-max-active", "1", "--identity", "execution"]})),
        "the admin registrar mounts its keys writable": ("bench+ops", lambda c: [v.update({"read_only": False}) for v in c["services"]["tenant-init-admin"]["volumes"] if v.get("source") == "ops_admin_keys"]),
        "the admin registrar runs before the key is written": ("bench+ops", lambda c: c["services"]["tenant-init-admin"]["depends_on"].pop("ops-keys-init")),
        "the admin registrar holds the seed itself": ("bench+ops", lambda c: c["services"]["tenant-init-admin"].update({"secrets": [{"source": "core_admin_ed25519_seed_1"}]})),
        "ops starts before its key is registered": ("bench+ops", lambda c: c["services"]["ops"]["depends_on"].pop("tenant-init-admin")),
        "the core mounts the admin key volume": ("bench+ops", lambda c: c["services"]["core"].setdefault("volumes", []).append({"type": "volume", "source": "ops_admin_keys", "target": "/run/x", "read_only": True})),
        "the core holds the admin seed": ("bench+ops", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "core_admin_ed25519_seed_1", "target": "x"})),
        "ops holds the admin seed itself": ("bench+ops", lambda c: c["services"]["ops"].update({"secrets": [{"source": "core_admin_ed25519_seed_1"}]})),
        "ops-keys-init also holds another seed": ("bench+ops", lambda c: c["services"]["ops-keys-init"].update({"secrets": [{"source": "core_admin_ed25519_seed_1"}, {"source": "core_trust_ed25519_seed_1"}]})),
        "ops-keys-init writes another key file": ("bench+ops", lambda c: c["services"]["ops-keys-init"]["environment"].update({"CORE_KEYS_FILES": "core_admin_ed25519_seed_1=/out/admin/x.key"})),
        "the model loses the provider profile": ("dev", lambda c: c["services"]["model"]["environment"].pop("NOEMA_MODEL_PROVIDER_PROFILE")),
        "the ci model's provider profile is replay": ("ci", lambda c: c["services"]["model"]["environment"].update({"NOEMA_MODEL_PROVIDER_PROFILE": "replay"})),
        "the demo model's provider profile is empty": ("demo", lambda c: c["services"]["model"]["environment"].update({"NOEMA_MODEL_PROVIDER_PROFILE": ""})),
        "the bench model's provider profile is upper case": ("bench", lambda c: c["services"]["model"]["environment"].update({"NOEMA_MODEL_PROVIDER_PROFILE": "LIVE"})),
        # A1232, A1233: in the bench profile the model is the replay one. Its recordings, its harness configuration and its masking limits are read-only file mounts; it holds no provider key.
        "the bench model's provider profile is live": ("bench", lambda c: c["services"]["model"]["environment"].update({"NOEMA_MODEL_PROVIDER_PROFILE": "live"})),
        "the bench model has no recordings setting": ("bench", lambda c: c["services"]["model"]["environment"].pop("NOEMA_MODEL_REPLAY_FIXTURES_DIR")),
        "the bench model's recordings are writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["model"]["volumes"] if v.get("target") == REPLAY_TARGET]),
        "the bench model's recordings are not the g1 ones": ("bench", lambda c: [v.update({"source": "/h/services/model/tests/fixtures/replay/compile-gh44521380842"}) for v in c["services"]["model"]["volumes"] if v.get("target") == REPLAY_TARGET]),
        "the bench model loses its recordings mount": ("bench", lambda c: c["services"]["model"].update({"volumes": [v for v in c["services"]["model"]["volumes"] if v.get("target") != REPLAY_TARGET]})),
        "the bench model reads another harness configuration file": ("bench", lambda c: c["services"]["model"]["environment"].update({"NOEMA_MODEL_HARNESS_CONFIG": "/run/harness/other.json"})),
        "the bench model mounts the other model's harness configuration": ("bench", lambda c: [v.update({"source": "/h/benchmark/decisions/harness-gpt-6.1-terra.json"}) for v in c["services"]["model"]["volumes"] if v.get("target") == HARNESS_TARGET]),
        "the bench model's harness configuration is writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["model"]["volumes"] if v.get("target") == HARNESS_TARGET]),
        "the bench model has no masking limits file": ("bench", lambda c: c["services"]["model"]["environment"].pop("NOEMA_MODEL_MASKING_LIMITS_FILE")),
        "the bench model mounts another masking limits file": ("bench", lambda c: [v.update({"source": "/h/packs/fintech/limits/trust_limits.json"}) for v in c["services"]["model"]["volumes"] if v.get("target") == MASKING_TARGET]),
        "the bench model has no pool size": ("bench", lambda c: c["services"]["model"]["environment"].pop("NOEMA_MODEL_LLM_POOL_SIZE")),
        "the bench model has no compile configuration setting": ("bench", lambda c: c["services"]["model"]["environment"].pop("NOEMA_MODEL_COMPILE_CONFIG")),
        "the bench model's compile configuration is writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["model"]["volumes"] if v.get("target") == "/run/compile/compile.json"]),
        "the bench model loses its pack mount": ("bench", lambda c: c["services"]["model"].update({"volumes": [v for v in c["services"]["model"]["volumes"] if v.get("target") != PACK_TARGET]})),
        "the bench model's pack is writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["model"]["volumes"] if v.get("target") == PACK_TARGET]),
        "the bench model has another evidence pool size": ("bench", lambda c: c["services"]["model"]["environment"].update({"NOEMA_MODEL_EVIDENCE_POOL_SIZE": "64"})),
        "the bench core loses its internal listener address": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_INTERNAL_ADDR")),
        "the bench core's internal listener key is the host path": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_INTERNAL_TLS_KEY_FILE": "/run/tls/core-client.key"})),
        "the bench core's internal listener serves another port": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_INTERNAL_ADDR": ":8080"})),
        "the dev core has an internal listener": ("dev", lambda c: c["services"]["core"]["environment"].update({"NOEMA_INTERNAL_ADDR": ":8443"})),
        "the dev model has a compile configuration setting": ("dev", lambda c: c["services"]["model"]["environment"].update({"NOEMA_MODEL_COMPILE_CONFIG": "/run/compile/compile.json"})),
        "the bench model holds a provider key": ("bench", lambda c: c["services"]["model"]["environment"].update({"OPENAI_API_KEY": "x"})),
        "the dev model has a recordings setting": ("dev", lambda c: c["services"]["model"]["environment"].update({"NOEMA_MODEL_REPLAY_FIXTURES_DIR": "/run/replay"})),
        "the model carries the Intron key as a variable": ("dev", lambda c: c["services"]["model"]["environment"].update({"INTRON_API_KEY": "x"})),
        "the core is given the Intron key file": ("dev", lambda c: c["services"]["core"]["environment"].update({"INTRON_API_KEY_FILE": "/run/secrets/intron_api_key"})),
        "the UI mounts the Intron key file": ("dev", lambda c: c["services"]["ui"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/intron_api_key", "target": "/run/intron_api_key"})),
        "the bench model gets the key file variable but no mount": ("bench", lambda c: c["services"]["model"]["environment"].update({"INTRON_API_KEY_FILE": "/run/intron/key"})),
        "the bench model with the key mount loses the variable": ("bench+intron", lambda c: c["services"]["model"]["environment"].pop("INTRON_API_KEY_FILE")),
        "the bench key mount is writable": ("bench+intron", lambda c: [v.update({"read_only": False}) for v in c["services"]["model"]["volumes"] if v.get("target") == "/run/intron/key"]),
        "the bench key mount is a folder named secrets": ("bench+intron", lambda c: [v.update({"source": "/h/secrets"}) for v in c["services"]["model"]["volumes"] if v.get("target") == "/run/intron/key"]),
        "the bench key mount is a named volume": ("bench+intron", lambda c: [v.update({"type": "volume"}) for v in c["services"]["model"]["volumes"] if v.get("target") == "/run/intron/key"]),
        "the key file variable points elsewhere": ("bench+intron", lambda c: c["services"]["model"]["environment"].update({"INTRON_API_KEY_FILE": "/run/other"})),
        "the core mounts the key file too": ("bench+intron", lambda c: c["services"]["core"].setdefault("volumes", []).append({"type": "bind", "source": "/tmp/noema-intron-key", "target": "/run/intron/key", "read_only": True})),
        "the dev model has the key file variable": ("dev", lambda c: [c["services"]["model"]["environment"].update({"INTRON_API_KEY_FILE": "/run/intron/key"}), c["services"]["model"].setdefault("volumes", []).append({"type": "bind", "source": "/h/k", "target": "/run/intron/key", "read_only": True})]),
        "a target mounts the webhook signing secret": ("bench", lambda c: c["services"]["standin"]["volumes"].append({"type": "volume", "source": "webhook_relay_credentials", "target": "/x", "read_only": True})),
        "the relay mounts the signing secret writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["webhook-relay"]["volumes"] if v.get("source") == "webhook_relay_credentials"]),
        "the core mounts the webhook signing secret": ("ci", lambda c: c["services"]["core"].setdefault("volumes", []).append({"type": "volume", "source": "webhook_relay_credentials", "target": "/x", "read_only": True})),
        "the hostility proxy mounts the webhook signing secret": ("bench", lambda c: c["services"]["hostility-proxy"].setdefault("volumes", []).append({"type": "volume", "source": "webhook_relay_credentials", "target": "/x", "read_only": True})),
        "the bench relay mounts its own secret writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["webhook-relay"]["volumes"] if v.get("source") == "webhook_relay_credentials"]),
        "the ci relay holds its answers": ("ci", lambda c: c["services"]["webhook-relay"]["environment"].update({"WEBHOOK_RELAY_HOLD_SECONDS": "15"})),
        "the ui lists a grant key as a secret": ("dev", lambda c: c["services"]["ui"].update({"secrets": [{"source": "grant_signing_seed_a"}]})),
        "the model carries a grant key file setting": ("ci", lambda c: c["services"]["model"].setdefault("environment", {}).update({"NOEMA_GRANT_KEY_FILE": "/x"})),
        "postgres mounts a grant key file": ("demo", lambda c: c["services"]["postgres"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/grant_signing_seed_b", "target": "/x"})),
        "the core is given a grant key secret": ("dev", lambda c: c["services"]["core"].update({"secrets": ["noema_core_password", "grant_signing_seed_a"]})),
        # A667: the core's model-client key
        "the core mounts the host client key again": ("dev", lambda c: c["services"]["core"]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/core-client.key", "target": "/run/tls/core-client.key", "read_only": True})),
        "the core's key setting points at the host path": ("ci", lambda c: c["services"]["core"]["environment"].update({"NOEMA_MODEL_TLS_KEY_FILE": "/run/tls/core-client.key"})),
        "the core drops the key volume": ("dev", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if not (isinstance(v, dict) and v.get("source") == "core_client_key")]})),
        "the core mounts the key volume writable": ("ci", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if isinstance(v, dict) and v.get("source") == "core_client_key"]),
        "the core mounts the key volume at another path": ("demo", lambda c: [v.update({"target": "/run/tls"}) for v in c["services"]["core"]["volumes"] if isinstance(v, dict) and v.get("source") == "core_client_key"]),
        "the core does not wait for the key step": ("dev", lambda c: c["services"]["core"]["depends_on"].pop("core-tls-init")),
        "the model mounts the key volume": ("dev", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "core_client_key", "target": "/k"})),
        "the model mounts the host client key": ("ci", lambda c: c["services"]["model"]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/core-client.key", "target": "/k", "read_only": True})),
        "the key step mounts the volume read-only": ("dev", lambda c: [v.update({"read_only": True}) for v in c["services"]["core-tls-init"]["volumes"] if isinstance(v, dict) and v.get("source") == "core_client_key"]),
        "the key step mounts the host key writable": ("ci", lambda c: [v.update({"read_only": False}) for v in c["services"]["core-tls-init"]["volumes"] if isinstance(v, dict) and str(v.get("source", "")).endswith("core-client.key")]),
        "the key step mounts the host key at another path": ("dev", lambda c: [v.update({"target": "/in/other.key"}) for v in c["services"]["core-tls-init"]["volumes"] if isinstance(v, dict) and str(v.get("source", "")).endswith("core-client.key")]),
        "the key step has a network": ("bench", lambda c: c["services"]["core-tls-init"].update({"network_mode": "bridge"})),
        "the key step writable root": ("ci", lambda c: c["services"]["core-tls-init"].update({"read_only": False})),
        "the key step runs as the core's user": ("demo", lambda c: c["services"]["core-tls-init"].update({"user": "65532:65532"})),
        "the key step may override file permissions": ("dev", lambda c: c["services"]["core-tls-init"]["cap_add"].append("DAC_OVERRIDE")),
        "the key step cannot read a key it does not own": ("dev", lambda c: c["services"]["core-tls-init"]["cap_add"].remove("DAC_READ_SEARCH")),
        "the key step keeps every capability": ("ci", lambda c: c["services"]["core-tls-init"].update({"cap_drop": []})),
        "the key step holds a secret": ("dev", lambda c: c["services"]["core-tls-init"].update({"secrets": [{"source": "noema_core_password", "target": "p"}]})),
        "the key step writes for root": ("dev", lambda c: c["services"]["core-tls-init"]["environment"].update({"CORE_TLS_UID": "0"})),
        "the key step is dropped": ("ci", lambda c: c["services"].pop("core-tls-init")),
        "the core drops the grant_keys volume": ("dev", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if not (isinstance(v, dict) and v.get("source") == "grant_keys")]})),
        "the core mounts grant_keys writable": ("ci", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if isinstance(v, dict) and v.get("source") == "grant_keys"]),
        "the core does not wait for the key step": ("dev", lambda c: c["services"]["core"]["depends_on"].pop("grant-keys-init")),
        "the key step holds one key under the wrong name": ("dev", lambda c: c["services"]["grant-keys-init"].update({"secrets": [{"source": "grant_signing_seed_a", "target": "key.a"}, {"source": "grant_signing_seed_b", "target": "trust.ed25519.2.key"}]})),
        "the key step also holds the core password": ("dev", lambda c: c["services"]["grant-keys-init"]["secrets"].append({"source": "noema_core_password", "target": "noema_core_password"})),
        "the key step runs as the core's user": ("demo", lambda c: c["services"]["grant-keys-init"].update({"user": "65532:65532"})),
        "the key step is dropped": ("ci", lambda c: c["services"].pop("grant-keys-init")),
        "the core drops the grant_public_keys volume": ("dev", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if not (isinstance(v, dict) and v.get("source") == "grant_public_keys")]})),
        "the core mounts grant_public_keys read-only": ("ci", lambda c: [v.update({"read_only": True}) for v in c["services"]["core"]["volumes"] if isinstance(v, dict) and v.get("source") == "grant_public_keys"]),
        "the key step does not mount grant_public_keys": ("dev", lambda c: c["services"]["grant-keys-init"].update({"volumes": [v for v in c["services"]["grant-keys-init"]["volumes"] if not (isinstance(v, dict) and v.get("source") == "grant_public_keys")]})),
        "the model mounts the grant_public_keys volume": ("dev", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "grant_public_keys", "target": "/k"})),
        "the model mounts the grant_keys volume": ("dev", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "grant_keys", "target": "/k"})),
        "a service bind-mounts the secrets folder": ("dev", lambda c: c["services"]["ui"].setdefault("volumes", []).append({"type": "bind", "source": "/h/deploy/compose/secrets", "target": "/s"})),
        "the core bind-mounts the secrets folder": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "bind", "source": "/h/deploy/compose/secrets/", "target": "/s", "read_only": True})),
        "the bench model starts uvicorn with --ssl-cert-reqs 0": ("bench", lambda c: c["services"]["model"].update({"entrypoint": list(c["services"]["model"]["entrypoint"]) + ["--ssl-cert-reqs", "0"]})),
        "the dev model's command carries an --ssl-keyfile": ("dev", lambda c: c["services"]["model"].update({"command": ["--ssl-keyfile", "/x"]})),
        "the ci model's command is one string with --ssl-cert-reqs=0": ("ci", lambda c: c["services"]["model"].update({"command": "--port 8081 --ssl-cert-reqs=0"})),
        "the dev model's command is a shell wrapper carrying --ssl-cert-reqs 0 (list form)": ("dev", lambda c: c["services"]["model"].update({"command": ["sh", "-c", "uvicorn noema_model.main:app --ssl-cert-reqs 0"]})),
        "the ci model's entrypoint is a shell wrapper with no visible --ssl option": ("ci", lambda c: c["services"]["model"].update({"entrypoint": ["sh", "-c", "exec python -m uvicorn noema_model.main:app --port 8081"]})),
        "the dev model's entrypoint is bash -lc": ("dev", lambda c: c["services"]["model"].update({"entrypoint": ["/bin/bash", "-lc", "uvicorn noema_model.main:app"]})),
        "the dev model's command is a shell wrapper in string form": ("dev", lambda c: c["services"]["model"].update({"command": "sh -c 'uvicorn noema_model.main:app --ssl-cert-reqs=0'"})),
        "the dev model's list element holds a quoted --ssl-keyfile": ("dev", lambda c: c["services"]["model"].update({"command": ["uvicorn noema_model.main:app '--ssl-keyfile' /x"]})),
        "the model's UVICORN_SSL_CERT_REQS is 0": ("dev", lambda c: c["services"]["model"].setdefault("environment", {}).update({"UVICORN_SSL_CERT_REQS": "0"})),
        "the bench temporal drops its frontend certificate": ("bench", lambda c: c["services"]["temporal"]["environment"].pop("TEMPORAL_TLS_FRONTEND_CERT")),
        "the bench temporal drops its internode server certificate": ("bench", lambda c: c["services"]["temporal"]["environment"].pop("TEMPORAL_TLS_SERVER_CERT")),
        "the bench temporal drops its internode server key": ("bench", lambda c: c["services"]["temporal"]["environment"].pop("TEMPORAL_TLS_SERVER_KEY")),
        "the bench temporal drops the internode server name": ("bench", lambda c: c["services"]["temporal"]["environment"].pop("TEMPORAL_TLS_INTERNODE_SERVER_NAME")),
        "the bench temporal drops its CA setting": ("bench", lambda c: c["services"]["temporal"]["environment"].pop("TEMPORAL_TLS_SERVER_CA_CERT")),
        "the bench temporal healthcheck goes back to plain": ("bench", lambda c: c["services"]["temporal"]["healthcheck"].update({"test": ["CMD-SHELL", "temporal operator cluster health --address x:7233"]})),
        "the bench temporal stops mounting its key": ("bench", lambda c: c["services"]["temporal"].update({"volumes": [v for v in c["services"]["temporal"]["volumes"] if not str(v.get("source", "")).endswith("temporal.key")]})),
        "temporal serves TLS in dev (outside the bench profile)": ("dev", lambda c: c["services"]["temporal"].setdefault("environment", {}).update({"TEMPORAL_TLS_FRONTEND_CERT": "/x"})),
        "the model mounts the temporal key": ("dev", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/tls/temporal.key", "target": "/x"})),
        "the bench core drops the trust_dsns volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "trust_dsns"]})),
        "the bench core mounts trust_dsns writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if v.get("source") == "trust_dsns"]),
        "the bench core does not wait for trust-dsn-init": ("bench", lambda c: c["services"]["core"]["depends_on"].pop("trust-dsn-init")),
        "the bench core holds the tenant login password": ("bench", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "noema_tenant_login_password", "target": "x"})),
        "the bench model mounts trust_dsns": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "trust_dsns", "target": "/x", "read_only": True})),
        "trust-dsn-init also holds the core password": ("bench", lambda c: c["services"]["trust-dsn-init"].setdefault("secrets", []).append({"source": "noema_core_password", "target": "x"})),
        "trust-dsn-init keeps every capability": ("bench", lambda c: c["services"]["trust-dsn-init"].pop("cap_drop")),
        "trust-dsn-init adds a capability it does not need": ("bench", lambda c: c["services"]["trust-dsn-init"]["cap_add"].append("DAC_OVERRIDE")),
        "trust-dsn-init loses a capability it needs": ("bench", lambda c: c["services"]["trust-dsn-init"]["cap_add"].remove("SETGID")),
        "trust-dsn-init is dropped": ("bench", lambda c: c["services"].pop("trust-dsn-init")),
        "a bench DSN volume is mounted by the model": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "edge_dsns", "target": "/x", "read_only": True})),
        "the bench core mounts a key volume writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if v.get("source") == "edge_keys"]),
        "the bench core drops the input hash volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "input_hash"]})),
        # A554 and A564 (lane 5): the new DSN and key volumes, the new key secrets, and the six settings, each pinned like A506's.
        "the bench core drops the execution DSN volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "execution_dsns"]})),
        "the bench core drops the outcome DSN volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "outcome_dsns"]})),
        "the bench core drops the receipt key volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "execution_keys"]})),
        "the bench core drops the verdict key volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "outcome_keys"]})),
        "the bench core mounts the receipt keys writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if v.get("source") == "execution_keys"]),
        "the bench core mounts the outcome logins writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if v.get("source") == "outcome_dsns"]),
        "the core mounts a case system's credential": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "volume", "source": "acme_case_read_credential", "target": "/x", "read_only": True})),
        "the model mounts a case system's credential": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "case_runtime_credential", "target": "/x", "read_only": True})),
        "the core is given a case system": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_CASE_URL": "http://acme-case:8090"})),
        "a case system is in the demo": ("demo", lambda c: c["services"].update({"acme-case": copy.deepcopy(c["services"]["ui"])})),
        "the core does not wait for the receipt key registration": ("bench", lambda c: c["services"]["core"]["depends_on"].pop("tenant-init-execution")),
        "the outcome registrar registers another identity": ("bench", lambda c: c["services"]["tenant-init-outcome"].update({"command": ["--dsn-file", "/run/operator-dsn/dsn", "--key-dir", "/run/outcome-keys", "--key-max-active", "1", "--identity", "execution"]})),
        "the outcome registrar mounts the receipt keys": ("bench", lambda c: c["services"]["tenant-init-outcome"]["volumes"].append({"type": "volume", "source": "execution_keys", "target": "/x", "read_only": True})),
        "the receipt key registrar is dropped": ("bench", lambda c: c["services"].pop("tenant-init-execution")),
        "the model mounts the receipt keys": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "execution_keys", "target": "/x", "read_only": True})),
        "the model mounts the verdict keys": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "outcome_keys", "target": "/x", "read_only": True})),
        "the model mounts the execution logins": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "execution_dsns", "target": "/x", "read_only": True})),
        "the ui mounts the outcome logins": ("bench", lambda c: c["services"]["ui"].setdefault("volumes", []).append({"type": "volume", "source": "outcome_dsns", "target": "/x", "read_only": True})),
        "the bench core drops the evidence DSN volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "evidence_dsns"]})),
        "the bench core drops the evidence key volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "evidence_keys"]})),
        "the bench core mounts the evidence keys writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if v.get("source") == "evidence_keys"]),
        "the bench core mounts the evidence logins writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if v.get("source") == "evidence_dsns"]),
        "the model mounts the evidence keys": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "evidence_keys", "target": "/x", "read_only": True})),
        "the bench core drops the explainer DSN volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "explainer_dsns"]})),
        "the bench core drops the explainer key volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "explainer_keys"]})),
        "the bench core mounts the explainer keys writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if v.get("source") == "explainer_keys"]),
        "the model mounts the explainer keys": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "explainer_keys", "target": "/x", "read_only": True})),
        "the model mounts the explainer logins": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "explainer_dsns", "target": "/x", "read_only": True})),
        "the core holds the explainer seed": ("bench", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "core_explainer_ed25519_seed_1", "target": "x"})),
        "the bench core loses the explainer key overlap": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_EXPLAINER_KEY_MAX_ACTIVE")),
        "the bench core points the explainer at the evidence key": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_EXPLAINER_KEY_FILE": "/run/evidence-keys/core-evidence.ed25519.1.key"})),
        "the model mounts the evidence logins": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "evidence_dsns", "target": "/x", "read_only": True})),
        "the core holds the evidence seed": ("bench", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "core_evidence_ed25519_seed_1", "target": "x"})),
        "the bench core's evidence key overlap changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_EVIDENCE_KEY_MAX_ACTIVE": "5"})),
        "the bench core loses the evidence record timeout": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_EVIDENCE_RECORD_TIMEOUT_MS")),
        "the bench core's evidence record timeout changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_EVIDENCE_RECORD_TIMEOUT_MS": "60000"})),
        "the bench core loses the evidence key file": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_EVIDENCE_KEY_FILE")),
        "the bench core loses an injection limit": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_INJECTION_MAX_DEPTH")),
        # A1024, A1046 (EXE-15): the connector qualification ring: the core verifies (read-only), the ops process signs (read-only, the overlay), core-keys-init alone writes and alone holds the secret.
        "the bench core drops the qualification key volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "qualification_keys"]})),
        "the bench core mounts the qualification keys writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if v.get("source") == "qualification_keys"]),
        "the model mounts the qualification keys": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "qualification_keys", "target": "/x", "read_only": True})),
        "the core holds the qualification secret": ("bench", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "core_qualification_hmac_1", "target": "x"})),
        "core-keys-init loses the qualification secret": ("bench", lambda c: c["services"]["core-keys-init"].update({"secrets": [x for x in c["services"]["core-keys-init"]["secrets"] if (x if isinstance(x, str) else x.get("source")) != "core_qualification_hmac_1"]})),
        "the bench core's qualification key overlap changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_QUALIFICATION_KEY_MAX_ACTIVE": "5"})),
        "the bench core loses the qualification key directory": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_QUALIFICATION_KEY_DIR")),
        "the bench core's qualification key directory moves": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_QUALIFICATION_KEY_DIR": "/run/outcome-keys"})),
        "ops mounts the qualification keys writable": ("bench+ops", lambda c: [v.update({"read_only": False}) for v in c["services"]["ops"]["volumes"] if v.get("target") == "/run/qualification-keys"]),
        "ops loses the qualification key directory": ("bench+ops", lambda c: c["services"]["ops"]["environment"].pop("NOEMA_QUALIFICATION_KEY_DIR")),
        "ops loses the qualification key overlap": ("bench+ops", lambda c: c["services"]["ops"]["environment"].pop("NOEMA_QUALIFICATION_KEY_MAX_ACTIVE")),
        "the bench core's injection pattern bound changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_INJECTION_MAX_PATTERNS": "6400"})),
        "the bench core's injection field cap changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_INJECTION_FIELD_CAP": "100000"})),
        "the core holds the receipt seed": ("bench", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "core_execution_ed25519_seed_1", "target": "x"})),
        "the core holds the verdict seed": ("bench", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "core_outcome_ed25519_seed_1", "target": "x"})),
        "core-keys-init loses the verdict seed": ("bench", lambda c: c["services"]["core-keys-init"].update({"secrets": [x for x in c["services"]["core-keys-init"]["secrets"] if (x if isinstance(x, str) else x.get("source")) != "core_outcome_ed25519_seed_1"]})),
        "the bench core's execution key overlap changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_EXECUTION_KEY_MAX_ACTIVE": "5"})),
        "the bench core's outcome key overlap changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_OUTCOME_KEY_MAX_ACTIVE": "1"})),
        "the bench core loses the execution DSN setting": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_EXECUTION_DSN_DIR")),
        "the bench core loses the outcome DSN setting": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_OUTCOME_DSN_DIR")),
        "the bench core's outcome read budget changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_OUTCOME_READ_MAX_PAGES": "500"})),
        "the bench core loses the outcome verify timeout": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_OUTCOME_VERIFY_TIMEOUT_MS")),
        "the bench core's receipt key directory moves": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_EXECUTION_KEY_DIR": "/run/outcome-keys"})),
        "the bench core shares one key directory for both signers": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_OUTCOME_KEY_DIR": "/run/execution-keys"})),
        "the bench core drops a DSN volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "orchestrator_dsns"]})),
        "the bench core does not wait for core-keys-init": ("bench", lambda c: c["services"]["core"]["depends_on"].pop("core-keys-init")),
        "the core holds a key secret": ("bench", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "input_hash_key", "target": "x"})),
        "core-keys-init also holds the core password": ("bench", lambda c: c["services"]["core-keys-init"]["secrets"].append({"source": "noema_core_password", "target": "x"})),
        "core-keys-init loses a secret": ("bench", lambda c: c["services"]["core-keys-init"]["secrets"].pop()),
        "core-keys-init cannot read a secret it does not own": ("bench", lambda c: c["services"]["core-keys-init"]["cap_add"].remove("DAC_READ_SEARCH")),
        "core-keys-init may override file permissions": ("bench", lambda c: c["services"]["core-keys-init"]["cap_add"].append("DAC_OVERRIDE")),
        "core-keys-init keeps every capability": ("bench", lambda c: c["services"]["core-keys-init"].pop("cap_drop")),
        "core-keys-init is dropped": ("bench", lambda c: c["services"].pop("core-keys-init")),
        # ENV-04 (A445, A484, A489, A527): who holds the superuser's password and the core-trust seed, who reads the operator DSN and the core-trust keys, and the exact arguments of the two one-shots.
        "the core holds the superuser's password": ("bench", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "postgres_superuser_password", "target": "x"})),
        "tenant-init holds the superuser's password itself": ("bench", lambda c: c["services"]["tenant-init"].setdefault("secrets", []).append({"source": "postgres_superuser_password", "target": "x"})),
        "policy-publish holds the superuser's password": ("bench", lambda c: c["services"]["policy-publish"].setdefault("secrets", []).append({"source": "postgres_superuser_password", "target": "x"})),
        "the model names the superuser's password": ("bench", lambda c: c["services"]["model"].setdefault("environment", {}).update({"POSTGRES_SUPERUSER_PASSWORD_FILE": "/x"})),
        "operator-dsn-init also holds the core password": ("bench", lambda c: c["services"]["operator-dsn-init"]["secrets"].append({"source": "noema_core_password", "target": "x"})),
        "operator-dsn-init loses its secret": ("bench", lambda c: c["services"]["operator-dsn-init"].update({"secrets": []})),
        "operator-dsn-init may override file permissions": ("bench", lambda c: c["services"]["operator-dsn-init"]["cap_add"].append("DAC_OVERRIDE")),
        "operator-dsn-init has a network": ("bench", lambda c: c["services"]["operator-dsn-init"].update({"network_mode": "bridge"})),
        "operator-dsn-init is dropped": ("bench", lambda c: c["services"].pop("operator-dsn-init")),
        "the bench core mounts the core-trust keys writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if v.get("source") == "core_trust_keys"]),
        "the bench core loses the core-trust keys": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if v.get("source") != "core_trust_keys"]})),
        "the core holds the core-trust seed": ("bench", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "core_trust_ed25519_seed_1", "target": "x"})),
        "tenant-init holds the core-trust seed": ("bench", lambda c: c["services"]["tenant-init"].setdefault("secrets", []).append({"source": "core_trust_ed25519_seed_1", "target": "x"})),
        "core-trust-keys-init also holds an input hash key": ("bench", lambda c: c["services"]["core-trust-keys-init"]["secrets"].append({"source": "input_hash_key", "target": "x"})),
        "core-trust-keys-init may override file permissions": ("bench", lambda c: c["services"]["core-trust-keys-init"]["cap_add"].append("DAC_OVERRIDE")),
        "core-trust-keys-init cannot read its seed": ("bench", lambda c: c["services"]["core-trust-keys-init"]["cap_add"].remove("DAC_READ_SEARCH")),
        "the core mounts the operator DSN": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "volume", "source": "operator_dsn", "target": "/x", "read_only": True})),
        "policy-publish mounts the operator DSN": ("bench", lambda c: c["services"]["policy-publish"]["volumes"].append({"type": "volume", "source": "operator_dsn", "target": "/x", "read_only": True})),
        "tenant-init mounts the operator DSN writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["tenant-init"]["volumes"] if v.get("source") == "operator_dsn"]),
        "tenant-init loses the operator DSN": ("bench", lambda c: c["services"]["tenant-init"].update({"volumes": [v for v in c["services"]["tenant-init"]["volumes"] if v.get("source") != "operator_dsn"]})),
        "the core mounts the core-trust keys": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "volume", "source": "core_trust_keys", "target": "/x", "read_only": True})),
        "the model mounts the core-trust keys": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": "core_trust_keys", "target": "/x", "read_only": True})),
        "policy-publish mounts the admin key writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["policy-publish"]["volumes"] if v.get("source") == "ops_admin_keys"]),
        "policy-publish loses the admin key": ("bench", lambda c: c["services"]["policy-publish"].update({"volumes": [v for v in c["services"]["policy-publish"]["volumes"] if v.get("source") != "ops_admin_keys"]})),
        "tenant-init is given a tenant": ("bench", lambda c: c["services"]["tenant-init"]["command"].extend(["--tenant", "ten_alpha"])),
        "tenant-init is given a tenant with an equals sign": ("bench", lambda c: c["services"]["tenant-init"]["command"].append("--tenant=ten_alpha")),
        "tenant-init reads another DSN file": ("bench", lambda c: c["services"]["tenant-init"].update({"command": ["--dsn-file", "/run/trust-dsn/ten_alpha", "--key-dir", "/run/core-trust-keys", "--key-max-active", "1"]})),
        "tenant-init takes the DSN in the argument": ("bench", lambda c: c["services"]["tenant-init"].update({"command": ["--dsn-file=postgres://postgres:pw@postgres/noema", "--key-dir", "/run/core-trust-keys", "--key-max-active", "1"]})),
        "tenant-init allows three active keys": ("bench", lambda c: c["services"]["tenant-init"].update({"command": ["--dsn-file", "/run/operator-dsn/dsn", "--key-dir", "/run/core-trust-keys", "--key-max-active", "3"]})),
        "tenant-init runs as root": ("bench", lambda c: c["services"]["tenant-init"].update({"user": "0:0"})),
        "tenant-init joins the service network": ("bench", lambda c: c["services"]["tenant-init"]["networks"].update({"svc_net": None})),
        "tenant-init keeps a capability": ("bench", lambda c: c["services"]["tenant-init"].update({"cap_add": ["NET_ADMIN"]})),
        "tenant-init has a writable root": ("bench", lambda c: c["services"]["tenant-init"].update({"read_only": False})),
        "tenant-init runs a shell": ("bench", lambda c: c["services"]["tenant-init"].update({"entrypoint": ["/bin/sh"]})),
        "tenant-init carries the password in its environment": ("bench", lambda c: c["services"]["tenant-init"].setdefault("environment", {}).update({"PGPASSWORD": "x"})),
        "tenant-init does not wait for the operator DSN": ("bench", lambda c: c["services"]["tenant-init"]["depends_on"].pop("operator-dsn-init")),
        "tenant-init does not wait for the core-trust key": ("bench", lambda c: c["services"]["tenant-init"]["depends_on"].pop("core-trust-keys-init")),
        "tenant-init is dropped": ("bench", lambda c: c["services"].pop("tenant-init")),
        "policy-publish is given a publisher": ("bench", lambda c: c["services"]["policy-publish"]["command"].extend(["--published-by", "x"])),
        "policy-publish is given a publisher with an equals sign": ("bench", lambda c: c["services"]["policy-publish"]["command"].append("--published-by=x")),
        "policy-publish loses the tenant": ("bench", lambda c: c["services"]["policy-publish"].update({"command": [t for i, t in enumerate(c["services"]["policy-publish"]["command"]) if t not in ("--tenant", "ten_alpha")]})),
        "policy-publish reads another tenant's login file": ("bench", lambda c: c["services"]["policy-publish"].update({"command": ["--tenant", "ten_alpha", "--pack-dir", "/run/packs", "--pack-file", "fintech_v1.json", "--dsn-file", "/run/ops-dsn/ten_other", "--key-dir", "/run/admin-keys", "--key-max-active", "1"]})),
        "policy-publish publishes another pack file": ("bench", lambda c: c["services"]["policy-publish"].update({"command": ["--tenant", "ten_alpha", "--pack-dir", "/run/packs", "--pack-file", "other.json", "--dsn-file", "/run/ops-dsn/ten_alpha", "--key-dir", "/run/admin-keys", "--key-max-active", "1"]})),
        "policy-publish mounts the admin logins writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["policy-publish"]["volumes"] if v.get("source") == "ops_admin_emitter_dsns"]),
        "policy-publish publishes with a Trust login (SEC-04)": ("bench", lambda c: [c["services"]["policy-publish"].update({"command": [t.replace("/run/ops-dsn/", "/run/trust-dsn/") for t in c["services"]["policy-publish"]["command"]]}), c["services"]["policy-publish"]["volumes"].append({"type": "volume", "source": "trust_dsns", "target": "/run/trust-dsn", "read_only": True})]),
        "policy-publish mounts a Trust login beside its own (SEC-04)": ("bench", lambda c: c["services"]["policy-publish"]["volumes"].append({"type": "volume", "source": "trust_dsns", "target": "/run/trust-dsn", "read_only": True})),
        "policy-publish signs with the core-trust key (SEC-04)": ("bench", lambda c: c["services"]["policy-publish"]["volumes"].append({"type": "volume", "source": "core_trust_keys", "target": "/run/core-trust-keys", "read_only": True})),
        "policy-publish loses the admin logins (SEC-04)": ("bench", lambda c: c["services"]["policy-publish"].update({"volumes": [v for v in c["services"]["policy-publish"]["volumes"] if v.get("source") != "ops_admin_emitter_dsns"]})),
        "policy-publish does not wait for the admin public key (SEC-04)": ("bench", lambda c: c["services"]["policy-publish"]["depends_on"].pop("tenant-init-admin")),
        "policy-publish does not wait for its login (SEC-04)": ("bench", lambda c: c["services"]["policy-publish"]["depends_on"].pop("ops-dsn-init")),
        "tenant-init-admin does not wait for the admin key (SEC-04)": ("bench", lambda c: c["services"]["tenant-init-admin"]["depends_on"].pop("ops-keys-init")),
        "tenant-init-admin is dropped (SEC-04)": ("bench", lambda c: c["services"].pop("tenant-init-admin")),
        "the core mounts the admin logins in the default bench (SEC-04)": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "volume", "source": "ops_admin_emitter_dsns", "target": "/run/x", "read_only": True})),
        "the core mounts the admin key in the default bench (SEC-04)": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "volume", "source": "ops_admin_keys", "target": "/run/x", "read_only": True})),
        "the publisher signs with the core-trust key (SEC-04)": ("bench+publisher", lambda c: c["services"]["policy-publisher"]["volumes"].append({"type": "volume", "source": "core_trust_keys", "target": "/run/core-trust-keys", "read_only": True})),
        "policy-publish runs as root": ("bench", lambda c: c["services"]["policy-publish"].update({"user": "0:0"})),
        "policy-publish does not wait for tenant-init": ("bench", lambda c: c["services"]["policy-publish"]["depends_on"].pop("tenant-init")),
        "the core does not wait for policy-publish": ("bench", lambda c: c["services"]["core"]["depends_on"].pop("policy-publish")),
        "policy-publish is dropped": ("bench", lambda c: c["services"].pop("policy-publish")),
        # A527 (A521): the migrate one-shot and the migration login's password. One mutation per leak path: an argument, the environment, a second reader or holder.
        "the core holds the migration password": ("bench", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "noema_migrator_password", "target": "x"})),
        "tenant-init holds the migration password": ("bench", lambda c: c["services"]["tenant-init"].setdefault("secrets", []).append({"source": "noema_migrator_password", "target": "x"})),
        "migrate holds the migration password itself": ("bench", lambda c: c["services"]["migrate"].setdefault("secrets", []).append({"source": "noema_migrator_password", "target": "x"})),
        "operator-dsn-init holds the migration password": ("bench", lambda c: c["services"]["operator-dsn-init"]["secrets"].append({"source": "noema_migrator_password", "target": "x"})),
        "the model names the migration password": ("bench", lambda c: c["services"]["model"].setdefault("environment", {}).update({"MIGRATOR_PASSWORD_FILE": "/x"})),
        "migrate takes the password in an argument": ("bench", lambda c: c["services"]["migrate"]["command"].extend(["--password", "x"])),
        "migrate takes the password in an argument with an equals sign": ("bench", lambda c: c["services"]["migrate"]["command"].append("--password=x")),
        "migrate takes a DSN in an argument": ("bench", lambda c: c["services"]["migrate"]["command"].extend(["--dsn", "postgres://u:p@postgres/noema"])),
        "migrate takes a DSN file": ("bench", lambda c: c["services"]["migrate"]["command"].extend(["--dsn-file", "/run/x"])),
        "migrate reads another password file": ("bench", lambda c: c["services"]["migrate"].update({"command": [("/run/operator-dsn/dsn" if t == "/run/secrets/migrator_password_file" else t) for t in c["services"]["migrate"]["command"]]})),
        "migrate reads the world-readable original": ("bench", lambda c: c["services"]["migrate"].update({"command": [("/run/secrets/noema_migrator_password" if t == "/run/secrets/migrator_password_file" else t) for t in c["services"]["migrate"]["command"]]})),
        "migrate logs in as the superuser": ("bench", lambda c: c["services"]["migrate"].update({"command": [("postgres" if t == "noema_migration_login" else t) for t in c["services"]["migrate"]["command"]]})),
        "migrate verifies nothing about the server": ("bench", lambda c: c["services"]["migrate"].update({"command": [("allow" if t == "prefer" else t) for t in c["services"]["migrate"]["command"]]})),
        "migrate carries the password in its environment": ("bench", lambda c: c["services"]["migrate"].setdefault("environment", {}).update({"PGPASSWORD": "x"})),
        "migrate carries a password file path in its environment": ("bench", lambda c: c["services"]["migrate"].setdefault("environment", {}).update({"MIGRATOR_PASSWORD_FILE": "/run/migrator-password/password"})),
        "migrate mounts the migrations folder writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["migrate"]["volumes"] if v.get("target") == "/migrations"]),
        "migrate runs as root": ("bench", lambda c: c["services"]["migrate"].update({"user": "0:0"})),
        "migrate joins the service network": ("bench", lambda c: c["services"]["migrate"]["networks"].update({"svc_net": None})),
        "migrate keeps a capability": ("bench", lambda c: c["services"]["migrate"].update({"cap_add": ["NET_ADMIN"]})),
        "migrate runs a shell": ("bench", lambda c: c["services"]["migrate"].update({"entrypoint": ["/bin/sh"]})),
        "migrate does not wait for the database": ("bench", lambda c: c["services"]["migrate"]["depends_on"].pop("postgres")),
        "tenant-init does not wait for the tenants": ("bench", lambda c: c["services"]["tenant-init"]["depends_on"].pop("tenants-provision")),
        # The tenant steps (A353, DEBT-04): the sequence is migrate, tenants-create, tenants-provision, tenant-init, policy-publish, core. One mutation per leak path of a password: an argument, the
        # environment, a second reader of either password file, a wrong login.
        "tenants-create carries the superuser's password in its environment": ("bench", lambda c: c["services"]["tenants-create"]["environment"].update({"PGPASSWORD": "x"})),
        "tenants-provision carries the migration password in its environment": ("bench", lambda c: c["services"]["tenants-provision"]["environment"].update({"PGPASSWORD": "x"})),
        "tenants-create takes a password in an argument": ("bench", lambda c: c["services"]["tenants-create"].update({"command": ["--password", "x"]})),
        "tenants-provision runs a shell command string": ("bench", lambda c: c["services"]["tenants-provision"].update({"entrypoint": ["/bin/sh", "-c", "PGPASSWORD=x /scripts/provision-tenants.sh"]})),
        "tenants-create reads another password file": ("bench", lambda c: c["services"]["tenants-create"]["environment"].update({"PGPASSFILE": "/run/migrator-password/pgpass"})),
        "tenants-provision reads the superuser's password file": ("bench", lambda c: c["services"]["tenants-provision"]["environment"].update({"PGPASSFILE": "/run/operator-dsn/pgpass"})),
        "tenants-create logs in as the migration login": ("bench", lambda c: c["services"]["tenants-create"]["environment"].update({"PGUSER": "noema_migration_login"})),
        "tenants-provision logs in as the superuser": ("bench", lambda c: c["services"]["tenants-provision"]["environment"].update({"PGUSER": "postgres"})),
        "tenants-create gives the tenants another time zone": ("bench", lambda c: c["services"]["tenants-create"]["environment"].update({"NOEMA_TENANT_TIMEZONE": "UTC"})),
        "tenants-create gives the tenants no time zone": ("bench", lambda c: c["services"]["tenants-create"]["environment"].pop("NOEMA_TENANT_TIMEZONE")),
        "tenants-create holds the superuser's password itself": ("bench", lambda c: c["services"]["tenants-create"].setdefault("secrets", []).append({"source": "postgres_superuser_password", "target": "x"})),
        "tenants-provision holds the migration password itself": ("bench", lambda c: c["services"]["tenants-provision"].setdefault("secrets", []).append({"source": "noema_migrator_password", "target": "x"})),
        "tenants-provision mounts the operator DSN": ("bench", lambda c: c["services"]["tenants-provision"]["volumes"].append({"type": "volume", "source": "operator_dsn", "target": "/x", "read_only": True})),
        "tenants-create mounts the operator DSN writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["tenants-create"]["volumes"] if v.get("source") == "operator_dsn"]),
        "tenants-create runs as root": ("bench", lambda c: c["services"]["tenants-create"].update({"user": "0:0"})),
        "tenants-provision joins the service network": ("bench", lambda c: c["services"]["tenants-provision"]["networks"].update({"svc_net": None})),
        "tenants-create keeps a capability": ("bench", lambda c: c["services"]["tenants-create"].update({"cap_add": ["NET_ADMIN"]})),
        "tenants-provision has a writable root": ("bench", lambda c: c["services"]["tenants-provision"].update({"read_only": False})),
        "tenants-create runs another image": ("bench", lambda c: c["services"]["tenants-create"].update({"image": "postgres:17"})),
        "tenants-create mounts its script writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["tenants-create"]["volumes"] if v.get("target") == "/scripts/create-tenants.sh"]),
        "tenants-create does not wait for migrate": ("bench", lambda c: c["services"]["tenants-create"]["depends_on"].pop("migrate")),
        "tenants-create does not wait for the operator DSN": ("bench", lambda c: c["services"]["tenants-create"]["depends_on"].pop("operator-dsn-init")),
        "tenants-provision does not wait for the tenant rows": ("bench", lambda c: c["services"]["tenants-provision"]["depends_on"].pop("tenants-create")),
        "tenants-create is dropped": ("bench", lambda c: c["services"].pop("tenants-create")),
        # A536: the two holders of the migration password. One mutation per leak path: a third holder, a third reader, the password in an argument or the environment, a weaker one-shot.
        "the core holds the private copy of the migration password": ("bench", lambda c: c["services"]["core"].setdefault("secrets", []).append({"source": "migrator_password_file", "target": "x"})),
        "tenant-init holds the private copy of the migration password": ("bench", lambda c: c["services"]["tenant-init"].setdefault("secrets", []).append({"source": "migrator_password_file", "target": "x"})),
        "tenants-create holds the private copy of the migration password": ("bench", lambda c: c["services"]["tenants-create"].setdefault("secrets", []).append({"source": "migrator_password_file", "target": "x"})),
        "policy-publish holds the private copy of the migration password": ("bench", lambda c: c["services"]["policy-publish"].setdefault("secrets", []).append({"source": "migrator_password_file", "target": "x"})),
        "postgres holds the private copy of the migration password": ("bench", lambda c: c["services"]["postgres"].setdefault("secrets", []).append({"source": "migrator_password_file", "target": "x"})),
        "the model names the private copy of the migration password": ("bench", lambda c: c["services"]["model"].setdefault("environment", {}).update({"X_MIGRATOR_PASSWORD_FILE": "/run/secrets/migrator_password_file"})),
        "migrate holds the original as well": ("bench", lambda c: c["services"]["migrate"]["secrets"].append({"source": "noema_migrator_password", "target": "x"})),
        "migrate loses its secret": ("bench", lambda c: c["services"]["migrate"].update({"secrets": []})),
        "tenants-provision loses its secret": ("bench", lambda c: c["services"]["tenants-provision"].update({"secrets": []})),
        "migrate runs as the core's user": ("bench", lambda c: c["services"]["migrate"].update({"user": "65532:65532"})),
        "migrate runs as root": ("bench", lambda c: c["services"]["migrate"].update({"user": "0:0"})),
        "tenants-provision runs as the core's user": ("bench", lambda c: c["services"]["tenants-provision"].update({"user": "65532:65532"})),
        "migrate loses its tmpfs": ("bench", lambda c: c["services"]["migrate"].pop("tmpfs")),
        "tenants-provision loses its tmpfs": ("bench", lambda c: c["services"]["tenants-provision"].pop("tmpfs")),
        "migrate has a writable root": ("bench", lambda c: c["services"]["migrate"].update({"read_only": False})),
        "tenants-provision's wrapper puts the password in an argument": ("bench", lambda c: c["services"]["tenants-provision"].update({"entrypoint": ["/bin/sh", "-c", "PGPASSWORD=$(cat /run/secrets/migrator_password_file) exec sh /scripts/provision-tenants.sh"]})),
        "tenants-provision's wrapper leaves the file world-readable": ("bench", lambda c: c["services"]["tenants-provision"].update({"entrypoint": [("umask 022; " + t[len("umask 077; "):]) if t.startswith("umask 077; ") else t for t in c["services"]["tenants-provision"]["entrypoint"]]})),
        "tenants-provision's wrapper writes outside the tmpfs": ("bench", lambda c: c["services"]["tenants-provision"].update({"entrypoint": [t.replace("/tmp/pgpass", "/scripts/pgpass") for t in c["services"]["tenants-provision"]["entrypoint"]]})),
        "tenants-provision's wrapper logs in as the superuser": ("bench", lambda c: c["services"]["tenants-provision"].update({"entrypoint": [t.replace("noema_migration_login", "postgres") for t in c["services"]["tenants-provision"]["entrypoint"]]})),
        "tenants-provision reads another password file path": ("bench", lambda c: c["services"]["tenants-provision"]["environment"].update({"PGPASSFILE": "/run/secrets/migrator_password_file"})),
        "tenants-provision is dropped": ("bench", lambda c: c["services"].pop("tenants-provision")),
        "migrate is dropped": ("bench", lambda c: c["services"].pop("migrate")),
        "the model mounts the per-login power secrets": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/power_logins", "target": "/x", "read_only": True})),
        "the DSN one-shot holds a Compose secret again": ("bench", lambda c: c["services"][TRUST_DSN_INIT].update({"secrets": [{"source": "noema_core_password"}]})),
        "the DSN one-shot mounts the power secrets writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"][TRUST_DSN_INIT]["volumes"] if str(v.get("source", "")).endswith("power_logins")]),
        # A2323: the single-file spelling of the same mount, and every database or key credential, each as a Compose secret and as a bind file, on the model service.
        "the model mounts one power login's secret file": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/power_logins/trust_rw__ten_alpha", "target": "/x", "read_only": True})),
        "the core mounts one power login's secret file": ("bench", lambda c: c["services"]["core"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/power_logins/trust_rw__ten_alpha", "target": "/x", "read_only": True})),
        "the model mounts one emitter login's secret file": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/emitter_logins/ten_alpha__core-edge", "target": "/x", "read_only": True})),
        "the core mounts one emitter login's secret file": ("bench", lambda c: c["services"]["core"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/emitter_logins/ten_alpha__core-edge", "target": "/x", "read_only": True})),
        "the model holds the migration login's password as a Compose secret": ("bench", lambda c: c["services"]["model"].setdefault("secrets", []).append({"source": "noema_migrator_password", "target": "x"})),
        "the model holds the verify login's password as a Compose secret": ("bench", lambda c: c["services"]["model"].setdefault("secrets", []).append({"source": "noema_verify_password", "target": "x"})),
        "the model holds Temporal's password as a Compose secret": ("bench", lambda c: c["services"]["model"].setdefault("secrets", []).append({"source": "temporal_password", "target": "x"})),
        "the model holds the evidence verify password as a Compose secret": ("bench", lambda c: c["services"]["model"].setdefault("secrets", []).append({"source": "evidence_verify_password", "target": "x"})),
        "the model holds the superuser's password as a Compose secret": ("bench", lambda c: c["services"]["model"].setdefault("secrets", []).append({"source": "postgres_superuser_password", "target": "x"})),
        "the model holds a grant signing seed as a Compose secret": ("bench", lambda c: c["services"]["model"].setdefault("secrets", []).append({"source": "grant_signing_seed_a", "target": "x"})),
        "the model bind-mounts the core's database password file": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/noema_core_password", "target": "/x", "read_only": True})),
        "the model bind-mounts the whole secrets folder": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets", "target": "/x", "read_only": True})),
        "the model mounts the per-login emitter secrets": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/emitter_logins", "target": "/x", "read_only": True})),
        "the core shows Temporal another certificate": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_TEMPORAL_TLS_CERT_FILE": "/x"})),
        "the bench temporal stops requiring a client certificate": ("bench", lambda c: c["services"]["temporal"]["environment"].update({"TEMPORAL_TLS_REQUIRE_CLIENT_AUTH": "false"})),
        "the bench temporal drops the client certificate rule": ("bench", lambda c: c["services"]["temporal"]["environment"].pop("TEMPORAL_TLS_REQUIRE_CLIENT_AUTH")),
        "the bench temporal trusts the service CA for its clients": ("bench", lambda c: c["services"]["temporal"]["environment"].update({"TEMPORAL_TLS_CLIENT1_CA_CERT": "/run/tls/ca.crt"})),
        "the bench temporal trusts a second client CA": ("bench", lambda c: c["services"]["temporal"]["environment"].update({"TEMPORAL_TLS_CLIENT2_CA_CERT": "/run/tls/ca.crt"})),
        "the bench temporal drops the internal frontend": ("bench", lambda c: c["services"]["temporal"]["environment"].pop("USE_INTERNAL_FRONTEND")),
        "the bench temporal does not start the internal frontend": ("bench", lambda c: c["services"]["temporal"]["environment"].update({"SERVICES": "history:matching:frontend:worker"})),
        "the bench temporal's CLI has no certificate": ("bench", lambda c: c["services"]["temporal"]["environment"].pop("TEMPORAL_TLS_CERT")),
        "the bench temporal healthcheck shows no certificate": ("bench", lambda c: c["services"]["temporal"]["healthcheck"].update({"test": ["CMD-SHELL", "temporal operator cluster health --tls"]})),
        "the bench temporal stops mounting the client CA": ("bench", lambda c: c["services"]["temporal"].update({"volumes": [v for v in c["services"]["temporal"]["volumes"] if host_name(v) != "temporal-client-ca.crt"]})),
        "the core drops its Temporal client certificate": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_TEMPORAL_TLS_CERT_FILE")),
        "the core drops its Temporal client key": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_TEMPORAL_TLS_KEY_FILE")),
        "the core reads the Temporal key from the host": ("bench", lambda c: c["services"]["core"]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/temporal-core.key", "target": "/x", "read_only": True})),
        "the core drops the Temporal key volume": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if host_name(v) != TEMPORAL_KEY_VOLUME]})),
        "the core mounts the Temporal key volume writable": ("bench", lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if host_name(v) == TEMPORAL_KEY_VOLUME]),
        "the core drops the Temporal certificate mount": ("bench", lambda c: c["services"]["core"].update({"volumes": [v for v in c["services"]["core"]["volumes"] if host_name(v) != "temporal-core.crt"]})),
        "the core does not wait for the Temporal key step": ("bench", lambda c: c["services"]["core"]["depends_on"].pop(TEMPORAL_KEY_INIT)),
        "the model mounts the core's Temporal key volume": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "volume", "source": TEMPORAL_KEY_VOLUME, "target": "/k"})),
        "the model mounts the core's Temporal certificate": ("bench", lambda c: c["services"]["model"].setdefault("volumes", []).append({"type": "bind", "source": "/h/secrets/tls/temporal-core.crt", "target": "/x"})),
        "the Temporal key step writes for root": ("bench", lambda c: c["services"]["core-temporal-tls-init"]["environment"].update({"CORE_TLS_UID": "0"})),
        "the Temporal key step gains a network": ("bench", lambda c: c["services"][TEMPORAL_KEY_INIT].update({"network_mode": "bridge"})),
        "the Temporal key step may override file permissions": ("bench", lambda c: c["services"][TEMPORAL_KEY_INIT]["cap_add"].append("DAC_OVERRIDE")),
        "the Temporal key step mounts the server's key": ("bench", lambda c: c["services"][TEMPORAL_KEY_INIT]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/temporal.key", "target": "/in/t.key", "read_only": True})),
        "the Temporal key step is dropped": ("bench", lambda c: c["services"].pop(TEMPORAL_KEY_INIT)),
        "the core sets the test-only swap switch": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_WRITE_SWAP_DECISIONS": "1"})),
        "the bench core's grant lifetime exceeds its record lifetime": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_TRUST_GRANT_LIFETIME_MS": "700000"})),
        "the bench core's Temporal task queue changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_TEMPORAL_TASK_QUEUE": "default"})),
        "the bench core's input dedup window changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_INPUT_DEDUP_WINDOW": "24h"})),
        "the bench core runs two investigation workers": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_INVESTIGATION_WORKERS": "2"})),
        "the bench core's activity timeout drops below the run timeout": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_TEMPORAL_ACTIVITY_TIMEOUT_MS": "100000"})),
        "the bench core loses an events setting": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_EVENTS_MAX_STREAMS_PER_PRINCIPAL")),
        "the bench core's events stream limit changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_EVENTS_MAX_STREAMS": "1000"})),
        "the bench core's events event bound changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_EVENTS_MAX_EVENT_BYTES": "1048576"})),
        "the bench core's execute timeout changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_EXECUTION_EXECUTE_TIMEOUT_MS": "60000"})),
        "the bench core loses the execution recover interval (A2128, SYNTHETIC)": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_EXECUTION_RECOVER_INTERVAL_MS")),
        "the bench core loses the execution recover timeout (A2128, SYNTHETIC)": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_EXECUTION_RECOVER_TIMEOUT_MS")),
        "the bench core's execution recover interval changes (A2128, SYNTHETIC)": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_EXECUTION_RECOVER_INTERVAL_MS": "1000"})),
        "the bench core's execution recover timeout changes (A2128, SYNTHETIC)": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_EXECUTION_RECOVER_TIMEOUT_MS": "60000"})),
        "the bench core loses the rollback timeout": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_EXECUTION_ROLLBACK_TIMEOUT_MS")),
        "the bench core's plan text bound changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_PLAN_TEXT_MAX_BYTES": "4096"})),
        "the bench core loses the recovery read timeout": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_RECOVERY_READ_TIMEOUT_MS")),
        "the bench core changes the confirmation timeout": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_CONFIRMATION_TIMEOUT_MS": "60000"})),
        "the bench core loses the recovery batch size": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_STM_RECOVERY_BATCH_SIZE")),
        "the bench core's pack size bound changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_PACK_MAX_BYTES": "4194304"})),
        "the bench core loses the pack manifest setting": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_PACK_MANIFEST")),
        "the bench core's store timeout changes": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_STORE_TIMEOUT_MS": "5000"})),
        "the bench core loses a settings-table value": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_DB_SERIALIZATION_ATTEMPTS")),
        "the bench core sets the at-risk limit itself": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_TRUST_AT_RISK_BPS": "2500"})),
        "the bench core loses the evidence payload bound": ("bench", lambda c: c["services"]["core"]["environment"].pop("NOEMA_PAYLOAD_MAX_BYTES")),
        "the core loses the model response bound": ("dev", lambda c: c["services"]["core"]["environment"].pop("NOEMA_MODEL_MAX_RESPONSE_BYTES")),
        "the core loses the model client certificate setting": ("ci", lambda c: c["services"]["core"]["environment"].pop("NOEMA_MODEL_TLS_CERT_FILE")),
        "the core uses the service CA as the operator CA": ("bench", lambda c: [c["services"]["core"]["environment"].update({"NOEMA_OPS_CLIENT_CA_FILE": "/run/ops/ca.crt"}), c["services"]["core"]["volumes"].append({"type": "bind", "source": "/h/secrets/tls/ca.crt", "target": "/run/ops/ca.crt", "read_only": True})]),
        "the core reads the operator CA at the service CA path": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_OPS_CLIENT_CA_FILE": "/run/tls/ca.crt"})),
        "the core names an operator CA it does not mount": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_OPS_CLIENT_CA_FILE": "/run/ops/ca.crt"})),
        "the core's model URL is empty": ("bench", lambda c: c["services"]["core"]["environment"].update({"NOEMA_MODEL_URL": ""})),
        "the stand-in leaves bench_net": ("ci", lambda c: c["services"]["standin"]["networks"].pop("bench_net")),
    }
    cases.update({f"A2222: {label}": (profile, mutate) for label, (profile, mutate, _) in IDP_MUTANTS.items()})  # the sign-in source rules (A2222)
    cases.update({f"notices: {label}": ("bench+notices", mutate) for label, mutate in notices.MUTANTS.items()})
    cases["notices: the token step appears in ci"] = ("ci", lambda c: c["services"].update({notices.INIT: copy.deepcopy(configs["bench+notices"]["services"][notices.INIT])}))
    cases.update({f"memory writer: {label}": ("bench+memory", mutate) for label, mutate in memory_recorder.MUTANTS.items()})
    cases.update({f"memory writer: it appears in {p}": (p, lambda c: c["services"].update({memory_recorder.NAME: copy.deepcopy(configs["bench+memory"]["services"][memory_recorder.NAME])})) for p in ("dev", "ci", "demo")})
    missed = []
    overlay_text = (COMPOSE_FILE.parent / INTRON_OVERLAY).read_text(encoding="utf-8")
    if intron_overlay_text_problems("") == [] or intron_overlay_text_problems("services: {}") == []:
        missed.append("the overlay text rule passes on no input or on a file without the key (it must fail)")
    for label, mutant in {"the overlay drops create_host_path": overlay_text.replace("create_host_path: false", "create_host_path: true"),
                          "the overlay has create_host_path only in a comment": overlay_text.replace("bind:" + chr(10) + "          create_host_path: false", "# bind:" + chr(10) + "          # create_host_path: false")}.items():
        if mutant == overlay_text or not intron_overlay_text_problems(mutant):
            missed.append(f"the overlay text rule did not fire for: {label}")
    for label, (profile, mutate) in cases.items():
        mutated = copy.deepcopy(configs[profile])
        mutate(mutated)
        if not checked(mutated, profile):
            missed.append(label)
    # And the unmutated configurations must be clean, so a firing rule is the mutation and not noise.
    for profile, cfg in configs.items():
        if checked(cfg, profile):
            missed.append(f"unmutated {profile} is not clean")
    # The inventory: every name of .env.example that is a key or an endpoint must be classified as a provider name, or this rule would not know it (Codex P2 on noema#641).
    env_example = COMPOSE_FILE.parent.parent.parent / ".env.example"
    if env_example.is_file():
        for line in env_example.read_text(encoding="utf-8").splitlines():
            name = line.split("=", 1)[0].strip()
            if "=" in line and re.fullmatch(r"[A-Z][A-Z0-9_]*", name) and re.search(r"(API_KEY|_ENDPOINT)$", name) and not PROVIDER_NAME.search(name):
                missed.append(f".env.example names {name}, which the provider-credential rule does not classify as a provider name: add its prefix to PROVIDER_NAME")
    else:
        missed.append(".env.example is missing: the provider inventory cannot be checked")
    # Positive control for the credential rule: the model service IS allowed its provider key, endpoint and secret (a rule that refused it would make the allowed place unusable).
    allowed = copy.deepcopy(configs["dev"])
    allowed["services"]["model"].setdefault("environment", {}).update({"INTRON_API_KEY": "x", "INTRON_API_BASE_URL": "x", "OPENAI_API_KEY": "x"})
    allowed["services"]["model"]["secrets"] = [{"source": "intron_api_key"}]
    if any("credential" in item for item in check(allowed, "dev")):
        missed.append("the model service is refused its own provider credentials")
    return missed, len(cases)


def main():
    failures = []
    configs = {}
    for profile in PROFILES:
        cfg = configs[profile] = resolved(profile)
        found = check(cfg, profile)
        print(f"{'FAIL' if found else 'ok  '} profile {profile:6} services: {', '.join(sorted(cfg['services']))}")
        failures += found
    # The bench stack with the optional Intron key overlay (A377 to A379): the same rules, and the key mount is the model's alone.
    configs["bench+intron"] = resolved("bench", with_intron=True)
    configs["bench+ops"] = resolved("bench", with_ops=True)
    configs["bench+publisher"] = resolved("bench", with_publisher=True)
    configs["bench+notices"] = resolved("bench", with_ops=True, with_publisher=True, with_notices=True)
    configs["bench+memory"] = resolved("bench", with_memory=True)
    configs["bench+mode2"] = resolved("bench", with_mode2=True)
    configs["bench+modes"] = resolved("bench", with_modes=True)
    configs["bench+brake"] = resolved("bench", with_brake=True)
    found = check(configs["bench+intron"], "bench") + intron_overlay_text_problems((COMPOSE_FILE.parent / INTRON_OVERLAY).read_text(encoding="utf-8"))
    print(f"{'FAIL' if found else 'ok  '} profile bench with the optional Intron key overlay")
    failures += found
    found = check(configs["bench+ops"], "bench")
    print(f"{'FAIL' if found else 'ok  '} profile bench with the optional ops listener overlay (A775)")
    failures += found
    found = check(configs["bench+modes"], "bench")
    mode_dir = COMPOSE_FILE.parent.parent.parent / "benchmark" / "provider_modes"
    if mode_dir.is_dir():
        files_for = {"evil-provider-" + f.stem.replace("_", "-") for f in mode_dir.glob("*.json")}
        if files_for != set(EVIL_MODES):
            found.append(f"modes: the services {sorted(set(EVIL_MODES) ^ files_for)} are not one for one with the files of benchmark/provider_modes (A817)")
    print(f"{'FAIL' if found else 'ok  '} profile bench with the optional evil-provider mode overlay (A817)")
    found = check(configs["bench+brake"], "bench")
    if not have_brake(configs["bench+brake"]):
        found.append("brake: the overlay did not add the brake helper")
    print(f"{'FAIL' if found else 'ok  '} profile bench with the ops listener and the brake helper overlays (A837)")
    failures += found
    found = check(configs["bench+publisher"], "bench")
    print(f"{'FAIL' if found else 'ok  '} profile bench with the optional bench policy publisher overlay (A796, A799)")
    failures += found
    found = check(configs["bench+notices"], "bench")
    print(f"{'FAIL' if found else 'ok  '} profile bench as the G2 run starts it: the ops listener, the policy publisher and the notices (BEN-12)")
    failures += found
    found = check(configs["bench+memory"], "bench")
    print(f"{'FAIL' if found else 'ok  '} profile bench with the optional memory writer overlay (MEM-01)")
    found = checked(configs["bench+mode2"], "bench+mode2")
    print(f"{'FAIL' if found else 'ok  '} profile bench with the Mode 2 overlays, the agent routes and the MCP facade (A2114: each TLS file in its one container)")
    failures += found
    # The vellum targets (ENV-23, ENV-24, ENV-25) are in no profile above: their own rule reads their resolved profile.
    found = vellum.problems(resolved("vellum"))
    print(f"{'FAIL' if found else 'ok  '} profile vellum: the reference bank and the record service")
    failures += found
    # The names the core reads are the Env... constants of its model client (noema#563). When that file is in this tree the two lists must be the same set, so the Compose file and the
    # code cannot drift apart again; on a tree without it (before noema#563 merges) only the Compose side is checked, and this line says so.
    if MODEL_CLIENT_SOURCE.is_file():
        import re
        names = set(re.findall(r'Env\w+\s*=\s*"(NOEMA_MODEL_[A-Z_]+)"', MODEL_CLIENT_SOURCE.read_text(encoding="utf-8")))
        if names != set(MODEL_CLIENT_SETTINGS):
            failures.append(f"drift: services/core/cmd/core/modelclient.go reads {sorted(names)} but profiles.py expects {sorted(MODEL_CLIENT_SETTINGS)}")
        else:
            print(f"ok   the core's model client reads exactly the {len(names)} settings Compose gives it")
    else:
        print("note the core's model client (services/core/cmd/core/modelclient.go) is not in this tree: only the Compose side of its five settings is checked")
    core_dockerfile = COMPOSE_FILE.parent.parent.parent / "services" / "core" / "Dockerfile"
    if core_dockerfile.is_file():  # A2222: the login service is its own stage and not in the core image
        text = core_dockerfile.read_text(encoding="utf-8")
        found = idp_dockerfile_problems(text)
        failures += found
        if not found:
            print("ok   the core image's Dockerfile builds the synthetic login service into a stage of its own, not the last")
        if "--self-test" in sys.argv:
            missed = [label for label, mutant, expect in IDP_DOCKERFILE_MUTANTS(text) if mutant == text or not any(expect in f for f in idp_dockerfile_problems(mutant))]
            failures += [f"self-test: the login service's Dockerfile rule did not fire for: {m}" for m in missed]
            print(f"self-test: {len(IDP_DOCKERFILE_MUTANTS(text))} login-service Dockerfile mutations;", "every one is caught" if not missed else "NOT CAUGHT: " + "; ".join(missed))
    else:
        failures.append(f"{core_dockerfile} is missing: the login service's stage cannot be checked")
    if MODEL_DOCKERFILE.is_file():
        text = MODEL_DOCKERFILE.read_text(encoding="utf-8")
        found = dockerfile_problems(text)
        failures += found
        if not found:
            print("ok   the model image requires a client certificate and starts uvicorn with no --ssl-* option of its own")
        if "--self-test" in sys.argv:
            mutants = {
                "the image sets UVICORN_SSL_CERT_REQS=0": text.replace("UVICORN_SSL_CERT_REQS=2", "UVICORN_SSL_CERT_REQS=0"),
                "the image drops UVICORN_SSL_CERT_REQS": text.replace("UVICORN_SSL_CERT_REQS=2", ""),
                "the entrypoint carries --ssl-cert-reqs": text.replace('"--port", "8081"]', '"--port", "8081", "--ssl-cert-reqs", "0"]'),
                "the --ssl option is on a continuation line of the ENTRYPOINT": text.replace('"--port", "8081"]', '"--port", "8081", ' + chr(92) + chr(10) + '    "--ssl-cert-reqs", "0"]'),
                "the --ssl option is on a continuation line of a CMD": text + chr(10) + "CMD [" + chr(34) + "--port" + chr(34) + ", " + chr(92) + chr(10) + "# a comment inside the instruction" + chr(10) + "  " + chr(34) + "--ssl-keyfile=/x" + chr(34) + "]" + chr(10),
                "a later ENV sets UVICORN_SSL_CERT_REQS back to 0": text + chr(10) + "ENV UVICORN_SSL_CERT_REQS=0" + chr(10),
                "the image changes its escape character": "# escape=`" + chr(10) + text,
                "a later legacy ENV (key, space, value) sets UVICORN_SSL_CERT_REQS back to 0": text + chr(10) + "ENV UVICORN_SSL_CERT_REQS 0" + chr(10),
                "a later ENV with several pairs sets it back to 0": text + chr(10) + "ENV A=1 UVICORN_SSL_CERT_REQS=0 B=2" + chr(10),
            }
            for label, mutant in mutants.items():
                if mutant == text or not dockerfile_problems(mutant):
                    failures.append(f"self-test: the Dockerfile rule did not fire for: {label}")
            print(f"self-test: {len(mutants)} Dockerfile mutations;", "every one is caught" if not any(f.startswith("self-test: the Dockerfile") for f in failures) else "NOT CAUGHT")
    else:
        failures.append(f"{MODEL_DOCKERFILE} is missing: the model image's listener settings cannot be checked")
    if "--self-test" in sys.argv:
        missed, n = self_test(configs)
        print(f"self-test: {n} mutations;", "every one is caught" if not missed else "NOT CAUGHT: " + "; ".join(missed))
        failures += [f"self-test: rule did not fire for: {m}" for m in missed]
    for f in failures:
        print("  -", f)
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
