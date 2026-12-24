# deploy/compose

Date: 2026-12-06 · Status: built and CI-tested Compose topology: default stack (dev, ci) plus the bench overlays; PLT-04 Done per tasks.csv

## What this is for

This folder is the runnable stack for the POC: Postgres, Temporal, the core, the model service and the UI on six isolated Docker networks, plus overlays that add the benchmark side (mock-case, stand-in, hostility proxy, runner, relay) and one-shot steps that prepare keys, logins and tenants. `make up` starts the default stack; `make bench-up` starts the bench stack for a G1 run. The connection-test matrix (`netcheck`) proves who can reach whom. Engineers run it locally; CI checks it on every change.

## Tasks and requirements

- PLT-04 – Docker Compose with the six networks of PERD §65.1 and the profiles dev, ci, bench and demo – Done (tasks.csv)
- PLT-05 – Secrets: file-mounted locally; secrets manager decision (OQ-09) – In progress, blocked true
- ENV-04 – tasks.csv title is 'Normalised adapter payloads'; `status/ENV-04.md` also records this folder's bench wiring (Compose and credentials side) under that ID – In review, blocked true (tasks.csv)
- SEC-09 – Key management drill: HMAC key rotation with two active keys; signing keys ... – In progress, blocked true (tasks.csv)
- SEC-11 – Network policy check across the six networks – Done; SEC-02 – Isolation tests – Done
- SEC-08 – Tenant isolation – In progress, blocked true (per-tenant logins and tenant rows)
- EXE-08 – W4 database-side verification of receipts (pgsodium image) – In progress, blocked true
- VOI-05 – Voice subset recording plan (`audio-store/`) – In progress
- BEN-03 – Runner skeleton (`bench_tokens.sh`, `bench-runner`) – Done; ENV-09 – Hostility proxy (`services/hostility-proxy.yml`) – Done
- PERD REQs: REQ-OPS-001, REQ-NFR-004, REQ-SEC-002, REQ-SEC-004, REQ-SEC-005, REQ-ENV-002, REQ-VOI-004; SoT: INV-29, INV-22, INV-14; many rulings (A4, A353, A356, A445, A506, A536, A667, A721, A775, A796 ... cited inline in the reference detail)

## What is done

- Default stack (`docker-compose.yml`): postgres (built from `../spike/pgsodium`), temporal, grant-keys-init, core-tls-init, core, model, ui, plus netcheck sentinels and probes.
- Overlays: `bench-stack.yml` (core settings, migrate and tenant one-shots, key and DSN init steps, runner), `bench-model.yml` (model cost records, and the model as the replay one: A1232, A1233), `bench-intron.yml` (optional Intron key mount), `bench-ops.yml` (optional ops listener), `bench-policy-publisher.yml` (optional policy publisher). Service files under `services/` (see its README).
- Scripts with tests: `secrets_local.sh`, `tls_local.sh`, `bench_tenants.sh`, `bench_tokens.sh`, `journey_principals.py`, `reset.sh`.
- Tests: `test_secrets_local.sh`, `test_tls_local.sh`, `test_bench_tenants.py`, `test_bench_tokens.sh`, `test_journey_principals.py`, `test_grantdrill_job.py`, and the per-folder tests of each init step and of `postgres/` and `netcheck/`.
- Netcheck pins networks, mounts, capabilities and settings of every profile by value, with mutation self-tests (`netcheck/profiles.py --self-test`).

## What is not done

- Reference partner listener (demo profile) is not in Compose.
- No `vellum` profile or Fineract service (ENV-22 Unassessed; see `../vellum/README.md`).
- Default stack still needs the three tenant steps by hand (migrate, create tenants, provision tenants); the bench stack automates them.
- The ops listener's published port, the `cmd/ops` main and a live run are listed as not built here in the reference detail.
- Real certificates and a secrets manager for shared environments are the OQ-09 decision, not made here (PLT-05 In progress).
- Intron egress stays closed until the Founder gives the host and key; no hostname or key is in the repository.

## Blockers and constraints

- `deploy/` is a Tier 1 path (AGENTS.md section 11) and `/deploy/compose/` has a line in `.github/CODEOWNERS` (both founders), so a change needs SR, a founder approval and green CI.
- No secret value is committed: `secrets/` is git-ignored and the init steps print only file names (AGENT-13, INV-29).
- The model service gets no secret and no DB or Temporal variable (INV-29, PERD §41.1); the core and model never join `bench_net` (INV-22); nothing mounts `benchmark-heldout`.
- `make reset` refuses any project name other than `noema-local`.
- A Compose change that touches networks, mounts or settings needs a matching change in `netcheck/profiles.py`, or the check fails (by design).
- New service, dependency or tool needs an [OPEN] entry and approval (AGENT-14). Only the pinned images the files name are allowed; no `latest`.

## What it needs

- Docker with Compose v2, `make`, Python 3 and Go on the host (the scripts call them).
- Founder inputs that have no default: `BENCH_MAX_BODY_BYTES`, the Intron key file and host, any public relay address.
- Core image commands that the one-shots call (`cmd/migrate`, `tenantinit`, `policypublish`) at the expected flags.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| deploy/ index | parent | [deploy](..) |
| netcheck/ | connection matrix and profile check | [deploy/compose/netcheck](netcheck) |
| postgres/ | role bootstrap and tenant scripts | [deploy/compose/postgres](postgres) |
| services/ | service files included by the main file | [deploy/compose/services](services) |
| audio-store/ | private raw audio store scripts | [deploy/compose/audio-store](audio-store) |
| grant-keys/, core-keys/, core-tls/, trust-dsn/, operator-dsn/ | init steps (see each README) | [deploy/compose/grant-keys](grant-keys) |
| bench-runner/ | runner image | [deploy/compose/bench-runner](bench-runner) |
| spike/pgsodium | database image build context | [deploy/spike/pgsodium](../spike/pgsodium) |
| synthetic/ | mock-case, stand-in, relay sources | [synthetic](../../synthetic) |
| Makefile | targets `up`, `down`, `net-matrix`, `reset`, `bench-*` | [Makefile](../../Makefile) |
| compose workflow | CI: profiles self-test, `make up`, matrix | [.github/workflows/compose.yml](../../.github/workflows/compose.yml) |
| compose-scripts workflow | CI: script tests | [.github/workflows/compose-scripts.yml](../../.github/workflows/compose-scripts.yml) |
| bench-g1-stack workflow | CI: G1 stack | [.github/workflows/bench-g1-stack.yml](../../.github/workflows/bench-g1-stack.yml) |
| bench-model-up workflow | CI: model overlay | [.github/workflows/bench-model-up.yml](../../.github/workflows/bench-model-up.yml) |
| CODEOWNERS | protects this folder | [.github/CODEOWNERS](../../.github/CODEOWNERS) |

## How to run its tests

From the repository root: `make net-matrix` (profiles self-test, TEN-01 test, profile tests, live matrix; needs a running stack from `make up`), `make bench-smoke`, `make bench-tokens-test`. CI scripts: `sh deploy/compose/test_secrets_local.sh`, `sh deploy/compose/test_tls_local.sh`, `sh deploy/compose/postgres/test_init.sh` (and the other `test_*` files named in `.github/workflows/compose-scripts.yml`). No test was run for this README.

## Sources and gaps

- Read: the old README (kept below, with three stale statements corrected), `docker-compose.yml`, `bench-stack.yml` headings, `services/*.yml` profile lines, `Makefile`, `compose.yml` and `compose-scripts.yml`, `.github/CODEOWNERS`.
- Corrected: default-profile paragraph (hostility proxy and runner now exist) and the migrate one-shot statement (it exists in the bench stack). Not corrected, only flagged: the header of `docker-compose.yml` still says the proxy and runner do not exist yet (not a README; left as is).
- Gap: tasks.csv gives no task for the bench overlays by name; they are recorded under ENV-04 in `status/ENV-04.md`.

## Reference detail (kept from earlier sessions)

The POC topology (PLT-04; PERD §65.1, REQ-OPS-001). Local use only.

| Command | What it does |
|---|---|
| `make up` | creates local secret files if missing, then builds and starts Postgres, Temporal, core, model and the UI, waiting for every health check |
| `make net-matrix` | runs the connection-test matrix against the running stack |
| `make bench-smoke` | zero-case deterministic smoke; refuses to run if `benchmark-heldout` is referenced |
| `make model-bench-up` | the bench profile with `bench-model.yml` added: the model service is started through `model_cost.model_app:app` from `benchmark/model_cost` (mounted read-only; the service's own code reads no benchmark variable, ruling A55), with `BENCH_OUT=/bench-out`, a bind mount of the Makefile's `BENCH_OUT` and the invoking user's uid, and each call's cost record is written to `$BENCH_OUT/cost/` (REQ-NFR-007). The model is the replay one in this profile only (A1232, A1233): `NOEMA_MODEL_PROVIDER_PROFILE=replay`, the recordings of the one live g1 compile run (`services/model/tests/fixtures/replay/g1-compile`), the frozen luna harness configuration and the pack's masking limits, each a read-only file mount, and no provider key; every other profile stays `live`, and `netcheck/profiles.py` fails a profile that has it otherwise. The stack does not start until the recordings are committed. Only this target adds the file; `make up` and CI never do. Checked with `docker compose config` only (no Docker daemon where it was written) |
| `make bench-up` / `make bench-down` | the full bench stack for a G1 run: the bench profile with `bench-model.yml` (the model's cost files) and `bench-stack.yml` (the core's stand-in settings, the hostility proxy on the stand-in route table, the runner's output directory). The runner is the `bench-runner` container (`services/bench-runner.yml`) on `bench_net` and `edge_net`; run the suite in it with `docker compose ... exec bench-runner python -m benchmark.runner ...` (the dispatch workflow `bench-g1-stack` does, and captures mock-case's live log). `profiles.py` resolves the bench profile with both overlays |
| `make down` | stops the stack, keeps the data volume |
| `make reset` | destroys containers, networks and the data volume of project `noema-local`; refuses any other project name; prints what it will destroy |

### Networks

`edge_net` (ui, core, model; PERD §65.1), `svc_net` (core, model), `data_net` (core, postgres, temporal), `tushe_net` (core), `channel_egress` (core only; closed, see "The channel network"), `provider_egress` (model only), `bench_net` (the oracle side: mock-case, its database, the hostility proxy, the stand-in, their anchors, and the bench runner; unreachable from core and model). All of these except `provider_egress` are Docker-internal. One further network, `ui_publish_net`, has the UI as its only member: it is how the UI publishes its port to localhost, and it is the UI's only route out. It is not one of the six networks of PERD §65.1; it exists so that `edge_net` can be internal (see "Routes out").

Profiles: `dev`, `ci`, `bench`, `demo` start the same five services (postgres, temporal, core, model, ui). The files under `services/` add their own services to `ci`, `bench`, `demo`, `relay` or `netcheck` as each file's `profiles:` line says (mock-case: ci, bench, demo, netcheck; stand-in and hostility proxy: ci, bench, netcheck; webhook relay: relay, ci, bench, netcheck; evil provider and bench runner: bench only). The bench runner sits on `bench_net` and `edge_net`: it is the one caller that reaches both the oracle side and the core's public API, and `netcheck/profiles.py` keeps the core and the model off `bench_net`. The reference partner listener (demo) is not in Compose: the header of `docker-compose.yml` says it does not exist yet, and I found no Compose wiring for `benchmark/partner_listener`. `netcheck` holds the matrix fixtures and is never started by `make up`.

### Database and secrets

Postgres creates `noema` (owner `noema_migrator`, a `NOLOGIN` role whose only login is `noema_migration_login`; W1 D14a). The core's login `noema_core` is not a superuser, cannot create roles or databases, owns nothing and has no `CREATE` on the database or on `public`; it is never a member of `noema_migrator`. The migration login's password is in two secret files with the same value (A536): `noema_migrator_password`, mode 644, mounted into `postgres` (the bootstrap) and nowhere else; and `migrator_password_file`, its private copy, mode 0400 and owned by the host user (`secrets_local.sh` makes it again on every run), mounted into the two one-shots that hold the password in the bench profile, `migrate` and `tenants-provision`, and nowhere else. netcheck pins both lists. `postgres/assert_roles.sql` pins all of this, run by `make net-matrix` against the stack and by `postgres/test_init.sh` against a throwaway local cluster. Separately, it creates `temporal` and `temporal_visibility` (owner `temporal`, its own password). Noema code never uses the Temporal role. Passwords are random files in `deploy/compose/secrets/` (git-ignored), mounted at `/run/secrets/`. The model service receives no secret and no DB or Temporal variable. The webhook relay is not part of Compose (PERD §65.1).

### The matrix (`netcheck/matrix.py`)

1. The Compose configuration gives each service exactly the networks of PERD §65.1 (written out in the script, independent of the Compose file).
2. A probe that carries each service's networks tries every target. A target must be reachable exactly when a network is shared.
3. The forbidden paths are repeated from inside the real model container.
4. Database roles: `init.sh` creates every role (a migration never does): the group roles `trust_rw`, `execution_rw`, `outcome_rw`, `evidence_rw`, `orchestrator_rw`, `record_append`, `record_read` and `record_verify` (NOLOGIN), the verifier's login `noema_verify`, the evidence recompute's read-only login `evidence_verify` (a member of no role; migration 0020 grants it SELECT on `context_snapshot` and `evidence_item`), and, for each tenant in `NOEMA_TENANTS` (for example `NOEMA_TENANTS="ten_aa ten_bb"`), one login per power named `<group>__<tenant>`. After the migrations, `postgres/create-tenants.sh` (run as the operator's superuser; `tenant` forces row-level security with no INSERT policy, migration 0030, so no other role can create a tenant, and the script refuses to run as one) creates the `tenant` rows for `NOEMA_TENANTS`, and then `postgres/provision-tenants.sh` (run as the migration login, never `noema_core`) adds the `tenant_login` mapping rows; both are idempotent. **Where the step runs (A353):** in the default stack (profiles `dev`, `ci`) nothing applies the migrations or calls `provision-tenants.sh` (the bench stack does: its one-shots `migrate`, `tenants-create` and `tenants-provision` in `bench-stack.yml` are described below), so the operator runs the three steps by hand, in this order, after `make up`: the migrations, then `create-tenants.sh` as the superuser, then `provision-tenants.sh` as the migration login. `init.sh` is unchanged: it runs once on an empty volume, before any migration, when `tenant` does not exist, so it cannot create a tenant. `postgres/test_init.sh` (CI job `compose-scripts`) proves that no power login and not the migration login can create a tenant, that the superuser does, that the script refuses any other role, and that `provision-tenants.sh` run first stops and maps nothing. What is not built in the default stack: a one-shot that sequences the three steps, so that a stack with no tenant creation fails a check; it is a new service and waits for approval (AGENT-14). The bench stack has it. The passwords are file-mounted secrets (`noema_verify_password`, `evidence_verify_password`, `noema_tenant_login_password`; one shared tenant-login password in the POC for the power logins, DEBT-13; **each emitter login has its own secret file `secrets/emitter_logins/<tenant>__<emitter>`** (ruling A4), which `init.sh` refuses to start without and refuses if it equals any other secret, and which the shared password never opens, because the core process holds every login and the boundary is the database's mapping). Also: `noema_core` is a plain role; neither the core's role nor Temporal's role can connect to the other's databases.
5. Egress: the core and the model without `provider_egress` cannot reach an outside address; the UI still serves on its published port.

### Routes out

The only networks that are not Docker-internal are `provider_egress` (the model, for providers, PERD §65.1) and `ui_publish_net` (the UI, to publish its port). So:

- the **core** has no route out at all: its networks, `channel_egress` included, are Docker-internal;
- the **model** reaches outside only through `provider_egress`;
- the **UI** reaches outside only through `ui_publish_net`;
- only the UI publishes a port, on `127.0.0.1:8082`.

Step 5 of the matrix proves it: a listener on the host stands for an address outside the stack. The core, and a probe carrying the model's networks minus `provider_egress`, must not reach it; the model (through `provider_egress`) and the UI may. Shared environments still need the host firewall rules REQ-OPS-001 also requires.

### The channel network (TRU-25, 24 Dec 2026)

`channel_egress` is for the core's handoff channels (PERD v1.42 §65.1, [REC]; A1874). The core is its only member. **It is closed** (A1877, A1900): it is Docker-internal, so it has no route out, and its host list, `channel-egress/hosts.json`, is empty. The Compose setting is what closes it; the list is not read by any running service.

`netcheck/channel_egress.py` (run by `netcheck/profiles.py` on every profile) refuses: a network that is not internal or has a driver or an option; any member but the core; a container that shares another's network namespace; a list that is missing, malformed or has one entry that is not a plain public host name (a wildcard, an IP address, a scheme, a port, a container name); and, for now, **any** listed host, because nothing here enforces a list by host name.

To open a host later, first decide how the list is enforced. The choices, none of them made here:

1. The host firewall of the shared environment, as for `provider_egress`. No new component; the network stops being internal, a firewall works on addresses and not on names, and a local stack has no such limit.
2. A forward proxy that allows a connection by host name, as the only member with a route out; the core's network stays internal. This is the strongest choice, and it is a new service and image, so it needs approval (AGENT-14).
3. A check in the core's own channel client. No new component; it does not hold if the core is compromised, so it is an addition to 1 or 2 and never the only control.

### Egress allowlist for the model service's providers

`provider_egress` is the one network that reaches outside (above). Docker cannot name a host, so the allowlist of providers is the **host firewall of the shared environment** (REQ-OPS-001), written from the deployment's settings; **no hostname and no key is in this repository** (a test, `tools/ci/test_check_secret_refs.py`, fails if a file names an Intron endpoint).

| Provider | Allowed from | To | Where the host comes from | Where the key comes from |
|---|---|---|---|---|
| Intron Sahara v2.5 (speech-to-text and text-to-speech; A179) | the model service only (its `provider_egress` address), nothing else | HTTPS, TCP 443, the one host of `INTRON_API_BASE_URL` | the deployment's settings (the name is in `.env.example`; the value is given by the Founder and written only into the firewall rule and the Environment) | a 0600 file the deployment mounts into the model service, named by `INTRON_API_KEY_FILE` (A249); only the model service reads it (INV-29); there is no environment variable for the key, and `netcheck/profiles.py` fails any profile where another service has that setting or a mount named for it, or where any service carries the key as a variable |

The entry opens nothing until the Founder gives the host and the key. Until Intron's data terms are in writing (A180), only synthetic audio goes to it. The same rule applies to any later provider: a named setting for its host, a key file named by a `*_FILE` setting, one row here.

### mTLS between the core and the model service (noema#555)

The model service's listener requires a client certificate signed by the stack's local CA (uvicorn's own `--ssl-*` options, set as `UVICORN_SSL_*` in `services/model/Dockerfile`, `CERT_REQUIRED`); there is no plain HTTP port. `secrets_local.sh` calls `tls_local.sh`, which makes a throwaway CA and three certificates into the git-ignored `secrets/tls/` (OD-P-22) and deletes the CA key: `model.crt/.key` (the model's server certificate), `core-client.crt/.key` (the core's identity) and `model-health.crt/.key` (the model's own health-check client). Each service mounts only its own key and the CA certificate; `netcheck/profiles.py` fails if the core mounts the model's key or the model the core's. The model's health check presents `model-health` on the same listener. The core is given the setting names `NOEMA_MODEL_URL` (`https://model:8081`), `NOEMA_MODEL_TLS_CA_FILE`, `NOEMA_MODEL_TLS_CERT_FILE`, `NOEMA_MODEL_TLS_KEY_FILE`; its client is the Engineering Lead's. SYNTHETIC local material; real certificates are the OQ-09 decision. The compile route stays unwired in `main.py` until this is merged.

### Session tokens in the G1 stack (after noema#444)

`make bench-up` needs `BENCH_MAX_BODY_BYTES` (no default: no body limit is approved in the repository, so a person gives it; the G1 workflow takes it as a required input) and runs `make bench-tokens` first: it builds the Edge's synthetic issuer, makes a throw-away SYNTHETIC ES256 key pair under `$BENCH_OUT/idp` (a 0700 directory, the private key 0600) and writes nothing that is uploaded. The core gets the six `NOEMA_SESSION_*`/`NOEMA_MAX_BODY_BYTES` settings and mounts the **public** key and the pack's session limits only; the runner reads the issuer and the private key from `/bench-out/idp` and issues each principal's token on demand (`--idp-*`). `netcheck/profiles.py` fails if any other service mounts anything of that directory or the core mounts more than the public key.


### The Intron key file (optional bench overlay; A377 to A379)

`bench-intron.yml` mounts the Intron key into the model service so it can go live the day Intron sends it. `make bench-up` adds it only when `NOEMA_BENCH_INTRON_KEY_FILE` names the host file; otherwise the model has no mount, `INTRON_API_KEY_FILE` is unset, the provider is not registered and voice degrades to text (A179). Never a placeholder file. The file is written at run time from the bench Environment (nothing in the repository holds a value), is a regular file (not a link), mode 0600 or 0400, owned by the user the bench model runs as (`bench-model.yml` runs it as the invoking user, `NOEMA_BENCH_UID`; uid 10001 is the image's own user and applies only without that overlay), one printable token of at most 4096 bytes; the model's reader refuses anything else at call time. It is mounted read-only at `/run/intron/key` into the model and nothing else (netcheck: the variable and the mount come together, bench profile only, one bind of one file; no other service names or mounts it). Raw audio never passes through it: it lives only in the bench Environment's private store (REQ-VOI-004).

### The bench stack's per-tenant Trust logins (A356, A445; noema#790)

`bench-stack.yml` gives the bench core the Architect's settings (the timeouts, the pack manifest and its bounds, the three paths) and the Trust logins it needs, without ever handing the core a password as a secret of its own:

- **`bench_tenants.sh`** gives the ONE tenant list that `make bench-up` passes to `secrets_local.sh` and to Compose: `NOEMA_TENANTS` in the shell, else in Compose's `.env`, else the stand-in tenant (`BENCH_TENANT`, default `ten_alpha`). Every word must be `ten_` and 2 to 32 letters or digits and the stand-in tenant must be one of them, or it prints nothing and exits non-zero (the list is pasted into a recipe as text, so a quote or `$(...)` in a `.env` value must stop here); `bench-up` stops on an empty list before anything runs.
- **`trust-dsn-init`** is a one-shot (root, no network, read-only root, `cap_drop: [ALL]` plus `CHOWN`, `FOWNER`, `SETUID`, `SETGID`; the secret `noema_tenant_login_password` only). It writes one DSN file per tenant of the list into the `trust_dsns` volume (mode 0400, owner 65532: `trust_rw__<tenant>` login), checks each by reading it as that user, removes the file of a tenant that left the list, and stops on any entry that is not a tenant file. The core mounts the volume read-only at `NOEMA_TRUST_DSN_DIR` and waits for the step. Without `CAP_DAC_OVERRIDE` the step reads the tenant password only because `secrets_local.sh` makes that secret mode 644; a secret at mode 600 (the core-trust seed) will need a different mount for its own one-shot.
- netcheck checks the core's values by number and who holds the password or mounts the volume (`netcheck/profiles.py`).

### The core's other DSN directories, keys and settings (A506, interim; the bench stack)

`bench-stack.yml` gives the bench core every setting the final composition reads (the values are the Architect's, from the code at the heads of noema#838, main and noema#847; each is checked by value in `netcheck/profiles.py`):

- **Six DSN directories**, one file per tenant named exactly the tenant id, written by `trust-dsn-init` (one job per directory, mode 0400, owner 65532, read back as that user): `NOEMA_TRUST_DSN_DIR` (`trust_rw__<t>`), `NOEMA_ORCHESTRATOR_DSN_DIR` (`orchestrator_rw__<t>`), `NOEMA_RECORD_READ_DSN_DIR` (`record_read__<t>`) `NOEMA_EDGE_DSN_DIR` (`record_emitter__<t>__core-edge`, whose password is that login's own secret in `emitter_logins/`, not the shared tenant password), and, for the Execution side (lane 5, A554), `NOEMA_EXECUTION_DSN_DIR` (`execution_rw__<t>`) and `NOEMA_OUTCOME_DSN_DIR` (`outcome_rw__<t>`). All but the edge's use the shared tenant login password.
- **Keys**, written by the one-shot `core-keys-init` (no network, `cap_drop: [ALL]` plus `CHOWN`, `DAC_READ_SEARCH` (it must READ secrets that keep the host user's ownership and mode 0600, and writes none), `FOWNER`, `SETUID`, `SETGID`; never `DAC_OVERRIDE`; the five key secrets only; every value checked before anything is written, all different, a directory that holds anything else is refused): `core-workflows.ed25519.1.key` in `NOEMA_ORCHESTRATOR_KEY_DIR`, `core-edge.ed25519.1.key` in `NOEMA_EDGE_KEY_DIR` (one directory per identity, the loader reads every key file of its directory) the input hash key file `NOEMA_INPUT_HASH_KEY_FILE`, and the two Execution-side signers (A554, A564): `core-execution.ed25519.1.key` (the receipt signer) in `NOEMA_EXECUTION_KEY_DIR` and `core-outcome.ed25519.1.key` (the Outcome verdict signer) in `NOEMA_OUTCOME_KEY_DIR`, each in its own directory so the two keys never mix; each is 64 lower-case hex characters, mode 0400, owner 65532; `secrets_local.sh` makes the five values (umask 077, kept on a second run). `NOEMA_ORCHESTRATOR_KEY_MAX_ACTIVE`, `NOEMA_EDGE_KEY_MAX_ACTIVE`, `NOEMA_EXECUTION_KEY_MAX_ACTIVE` and `NOEMA_OUTCOME_KEY_MAX_ACTIVE` are 2; the last two are my mirror of A506's rotation overlap (no ruling gives a number for them), pinned by netcheck, for the Architect to confirm. The core reads the four lane-5 settings when C1's noema#917 slices land; until then they are inert.
- **The tenant steps and the migrate one-shot** (bench only; A353, A484, A489, A521, A536, DEBT-04). The start-up order is `migrate`, `tenants-create`, `tenants-provision`, `tenant-init`, `policy-publish`, then the core. A536 amends A527: the migration password has two holders besides postgres, `migrate` and `tenants-provision`, each its own hardened one-shot (read-only root, a tmpfs at `/tmp`, no capability, `data_net` only), the password in no argument, no environment variable, no log and no error. Both hold `migrator_password_file`, the private copy `secrets_local.sh` makes of `noema_migrator_password` (the same value, mode 0400, owned by the host user, made again on every run); postgres keeps reading the mode-644 original. Both run as the host user that owns the copy (`NOEMA_BENCH_UID`, `NOEMA_BENCH_GID`, set by `make bench-up`), because `cmd/migrate` refuses a password file that is not mode 0400 and owned by the user it runs as. `migrate` runs from the core image with exactly `--host postgres --port 5432 --database noema --user noema_migration_login --password-file /run/secrets/migrator_password_file --sslmode prefer --migrations-dir /migrations` and sets no environment variable. `tenants-provision` runs `provision-tenants.sh` from the database image through a wrapper that writes libpq's one-line password file into its tmpfs (mode 0600) from the private copy. `tenants-create` runs `create-tenants.sh` as the superuser through the one-line `pgpass` file `operator-dsn-init` writes. netcheck pins both holders, the one place each reads, every flag, the exact wrapper and the user, and refuses any third holder. It needs the `cmd/migrate` of C2's A521 change (host, port, database, user and password-file flags); with the earlier `--dsn-file` binary this service fails at once.
- **Journey tokens** (A683). `make bench-journey-tokens BENCH_TENANT=<tenant> BENCH_MAX_BODY_BYTES=<n>` reads the principals of `benchmark/journeys/j1-j8.v1.json` (noema#962; 19, pinned by `BENCH_JOURNEY_COUNT`) with `journey_principals.py`, and `bench_tokens.sh` issues one token for each with its one role, for 15 minutes, into `$(BENCH_OUT)/idp/tokens` (mode 0400 in a 0700 directory that no upload or scan reads). The list comes from the manifest, never from a constant; a principal with two roles, an id the issuer would refuse or a count other than 19 is refused. Run it right before the browser checks: the tokens stop working after 15 minutes.

- **The core's model-client key** (all profiles; A667). The core reads `NOEMA_MODEL_TLS_KEY_FILE` with the shared checked reader, which refuses a file that is not a regular file it owns at mode 0400; Compose can only bind the host file `secrets/tls/core-client.key` (mode 0600, the host user), which is why the 24 Nov stack-check ended with the core exiting at start. `core-tls-init` (no network, read-only root, `cap_drop: [ALL]` plus `CHOWN`, `DAC_READ_SEARCH`, `FOWNER`, `SETUID`, `SETGID`, never `DAC_OVERRIDE`; no secret) is the only service that mounts the host file (read-only at `/in/core-client.key`); it checks that it is one PEM private key block, writes `core-client.key` into the `core_client_key` volume for user and group 65532 at mode 0400 and reads it back as that user. The core mounts the volume read-only at `/run/tls-key`, its setting is `/run/tls-key/core-client.key`, and it waits for the step. The reader is unchanged. netcheck pins who mounts what, the setting, the wait and the step's hardening (34 mutations).
- **The ops listener** (optional overlay `bench-ops.yml`; A775, A721, A699). `NOEMA_BENCH_OPS=1 make bench-up` adds the service `ops` and the one-shot `ops-dsn-init`, only once the core image holds `/usr/local/bin/ops` (EL's `cmd/ops` main and its build line); without it the stack has neither, and a missing binary cannot break it. The settings are `NOEMA_OPS_DSN_DIR`, `NOEMA_OPS_TLS_CERT_FILE`, `NOEMA_OPS_TLS_KEY_FILE` and `NOEMA_OPS_CLIENT_CA_FILE`. `ops-dsn-init` (no network, the trust-dsn-init capabilities, no Compose secret) runs the `admin` job of `trust-dsn/init.py` only: it reads each tenant's `emitter_logins/<tenant>__admin` (the overlay gives `NOEMA_EMITTERS` the emitter `admin`, so the database makes `record_emitter__<tenant>__admin`) and writes `record_emitter__<tenant>__admin` DSN files, mode 0400, owner 65532, into the volume `ops_admin_emitter_dsns`. `ops` reads that volume read-only and nothing else holds it; it is on `data_net` only, as 65532 with a read-only root and no capability, and publishes no port (EL's `cmd/ops`, noema#1055, binds `NOEMA_OPS_LISTEN_ADDR`, mirrored here as `0.0.0.0:8443` inside `data_net`). It also reads its own admin signing key from `ops_admin_keys` (`admin.ed25519.1.key`, written once by `ops-keys-init` from the seed `core_admin_ed25519_seed_1`, held by that step alone; `NOEMA_OPS_KEY_DIR`, `NOEMA_OPS_KEY_MAX_ACTIVE` 2 by A594's pattern). `tls_local.sh` makes the operator side from a second CA, `operator-ca.crt`, that signs no service certificate: `ops.crt` and `ops.key` (the listener's server certificate) and `operator-client.crt` and `operator-client.key` (one SYNTHETIC operator, common name `op_synthetic`); the service CA's `ca.crt` is never mounted into `ops`. netcheck checks the overlay as `bench+ops` (34 mutations): the settings by value, the four mounts, who holds the volume, the one job, the capabilities and the networks. A782 gives the five limits: `NOEMA_OPS_SWITCH_TIMEOUT_MS` 5000, `NOEMA_OPS_HEADER_TIMEOUT_MS` 5000, `NOEMA_OPS_READ_TIMEOUT_MS` 5000, `NOEMA_OPS_IDLE_TIMEOUT_MS` 30000 and `NOEMA_OPS_MAX_HEADER_BYTES` 8192, checked by value (5 more mutations). Not built here: the published port (none), the `cmd/ops` main and its Dockerfile line (EL), and a live run.
- **The operator one-shots** (bench only; A445, A484, A489, A527). `operator-dsn-init` (no network, `cap_drop: [ALL]` plus `CHOWN`, `FOWNER`, `SETUID`, `SETGID`; the secret `postgres_superuser_password` only) writes the one DSN file `dsn` into the `operator_dsn` volume (mode 0400, owner 65532). `core-trust-keys-init` (the `core-keys-init` script and capabilities; the secret `core_trust_ed25519_seed_1` only) writes `core-trust.ed25519.1.key` into `core_trust_keys` (64 lower-case hex characters, mode 0400, owner 65532). `tenant-init` then runs `tenantinit` from the core image on `data_net` as 65532, with exactly `--dsn-file /run/operator-dsn/dsn --key-dir /run/core-trust-keys --key-max-active 1` and no `--tenant` (tenant rows have one creator, `create-tenants.sh`); it registers the core-trust PUBLIC key with `key_register`, which only the owner and the superuser may call, so its login is the superuser's, and the migration login's password stays with the migrate one-shot and postgres alone (A527). `policy-publish` runs `policypublish` from the same image with the tenant's Trust login file (`trust_dsns`, read-only) and the same key directory (read-only), after `tenant-init`, and the core waits for it. netcheck pins who holds `postgres_superuser_password` (postgres and `operator-dsn-init`) and the core-trust seed (`core-trust-keys-init`), who may mount the two new volumes (the core mounts neither), and every flag of the two commands.
- **Temporal:** namespace `default`, task queue `noema-investigations`, `NOEMA_TEMPORAL_TLS_CA_FILE=/run/tls/ca.crt`; the client certificate and key stay unset (server-side TLS only, DEBT-46). **`NOEMA_TRUST_ESCALATION_GRAPH=fin.graph.escalate`.** The Recorder's lifetimes are EL's values in noema#847's body (grant 600000 ms, record 600000 ms, transaction 10000 ms; the Founder confirms); the grant lifetime must not exceed the record lifetime.
- **Never in Compose:** `NOEMA_WRITE_SWAP_DECISIONS` (a test-only switch). Netcheck fails any service that sets it, or the Temporal client certificate or key.

### The bench policy publisher (optional overlay; A796, A799, BEN-03)

`NOEMA_BENCH_POLICY_PUBLISHER=1 make bench-up` adds `policy-publisher` (the HTTP front of `services/core/cmd/policypublisher`, noema#1121) and its one-shot `policy-publisher-dsn-init`. The one document is C1's `benchmark/policies/fintech_v1_policy_3_2.json` (noema#1109, A805; the production pack with only the policy version changed); its name and SHA-256 are pinned in the overlay and netcheck fails if the file's hash ever differs from the pin. The publisher copies the checked bytes to a private tmpfs directory for the command (Codex on noema#1121).

- **Its own login.** With the variable set, `secrets_local.sh` makes one secret per tenant (`secrets/policy_publisher_logins/<tenant>`), postgres makes `policy_publisher__<tenant>` with it (only on a fresh data volume: `make reset` first) and `provision-tenants.sh` maps it with the power trust. `policy-publisher-dsn-init` (the `policy_publisher` job of `trust-dsn/init.py`) writes its DSN, mode 0400, into the volume only the publisher reads. **The login is a member of `trust_rw`**: the publication path needs it (the policy tables, their row-level security and the Record append check that group). It is separate in credential and holder from the core's Trust login, NOT narrower in privilege; a login with fewer rights needs a migration (DEBT-63).
- **What it holds, all read-only:** its login volume, the `core-trust` keys and `packs/`. No Compose secret, no published port, a read-only root, every capability dropped, as 65532, on `edge_net` (the runner asks it) and `data_net` (the command reaches the database), never `bench_net`. It runs `policypublish` with an empty environment.
- **netcheck** checks the overlay as `bench+publisher` (29 mutations): every setting by value (the one document `fin.pol@3.2`, a 64-hex pack hash, the tenant), the three mounts, who holds the volume and the secret folder, the one job of the one-shot, the capabilities and the networks.
- **Limits** (confirmed by the Architect, A804): run 120000 ms (`policypublish`'s own bound), header 5000 and read 5000 ms, body 1024 bytes.
