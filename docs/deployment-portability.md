# Deployment portability: health, readiness, configuration and the distance from Compose to a cluster

Date: 2026-12-22 · Status: audit of what exists (OBS-05, P14 of the Founder's report v5.3, Part 4); describes the repository at `main` f60475688 plus the readiness change of this PR; no Kubernetes is built or asked for

## What this is for

P14 asks for health and readiness checks on every image, configuration from the environment, and Compose profiles that stay close to what a cluster needs. A dedicated single-tenant deployment in a customer-approved region is the first production shape; no Kubernetes until the customer requires it. This note records what exists, what this change adds and what is left, so that moving a profile to a cluster is a known list of work and not a discovery. It defines no requirement.

## Liveness and readiness

Two different questions, answered by two endpoints on each Noema service that serves HTTP:

- **`/healthz` (liveness):** the process is up. No dependency is asked. A cluster restarts the container when it fails.
- **`/readyz` (readiness):** the process can serve now. A cluster stops sending it traffic when it fails and does not restart it.

| Image | Liveness | Readiness | Compose healthcheck (what it calls) |
|---|---|---|---|
| `noema-core` (`services/core`) | `GET /healthz` always 200 | `GET /readyz`: 503 until every component is composed (names each missing one); **with this PR, also 503 while a required dependency is down** (record database, trust database, workflow engine), one fixed-text reason, no cause | `core -healthcheck` (distroless, no shell: the binary probes `/healthz`) |
| `noema-model` (`services/model`) | `GET /healthz` | `GET /readyz`: 503 until the harness is built from its mounted configuration, with the reason | a Python one-liner over mTLS to `/healthz` |
| `noema-ui` | nginx `GET /healthz` | static content: ready when alive | `wget` to `/healthz` |
| `webhook-relay`, `mock-case`, `standin`, `hostility-proxy`, `vellum-proxy` | `GET /healthz` | alive is ready | `<binary> -healthcheck` |
| `evil-provider`, `bench-runner` | `GET /healthz` / an import check | alive is ready | Python one-liner |
| Postgres, Temporal, the mock databases | the product's own | the product's own | `pg_isready`, `temporal operator cluster health` |

**Findings of the audit (no change made to `deploy/`, `synthetic/` or any Dockerfile):**

1. No Dockerfile carries a `HEALTHCHECK`; every check is a Compose `healthcheck`. A cluster has no use for either (it uses probes), so nothing is missing there, but the Compose check calls `/healthz` only: **no Compose profile gates on readiness**. A cluster maps `livenessProbe` to `/healthz` and `readinessProbe` to `/readyz`; both paths already exist on the core and the model.
2. Long-running services with no healthcheck of their own in any profile: the five target-side mocks (`mock-ledger`, `mock-customer`, `mock-switch`, `mock-destination` in `deploy/compose/services/vellum-bank.yml`, `mock-record` in `mock-record.yml`) and the two `mock-ledger-*` in `bench-gw1.yml`; each serves `/healthz`, but its distroless image has no client, and `mock-case` shows the fix (a `-healthcheck` flag in its `main.go`, then a `healthcheck:` entry). They are test-environment components, not Noema deployables (DEC-2026-10-16 E5), so this change leaves them and lists them here. `vellum-fineract` is an unmodified third-party image (A861).
3. The control-plane listeners (`ops`, `policy-publisher`; mutual TLS, operator certificate only, `restart: "no"`) have no health route and no Compose healthcheck, by design: a route that answers without the operator certificate would add an unauthenticated surface to the control plane. A cluster would use a TCP probe on the listener port. Not changed.
4. The model service's readiness reports its own configuration, not its providers: a provider outage is a request-path failure that the core turns into ESCALATE or UNKNOWN (INV-16), not a reason to take the model out of rotation.
5. Not probed by core readiness, on purpose: the model service (above), the Execution and Outcome logins (the same Postgres; a login that fails fails on the request path), and the enterprise's own systems (a connector that is down is a verdict, not readiness).

## What this change adds to readiness

`cmd/core/readiness_dependencies.go`. `/readyz` first reports what the composition reports; only when it is ready does it ask the dependencies, once per round, in parallel, within one bound:

| Dependency name in `/readyz` | The probe |
|---|---|
| `record database` | every served tenant's own Record login opens, and rolls back, a read-only transaction; a core that serves no tenant is not ready |
| `trust database` | every tenant's Trust login answers a ping |
| `workflow engine` | the worker's own Temporal connection asks the server's health (`CheckHealth`); a connection that cannot is not assumed healthy |

The answer is 503 `{"status":"not_ready","reason":"dependency not available: record database"}`: names only, no DSN, address, driver text or tenant (AGENT-13). The bound is the container probe's own (`probeTimeout`, 2 s): no new number. A hung probe, a panic and a probe that never returns are each "not available". Callers that arrive during a round share its answer, so the unauthenticated `/readyz` cannot multiply database round trips; a probe still running from an earlier round is not started again. When the dependency returns, the next check is ready: nothing latches. `/healthz` never asks a dependency.

Only the production binary carries the probes (`liveDeps()`); the composition tests build `productionDeps()`, which probes nothing, so they need no database.

## Configuration

Audit of the Go and Python production code for configuration held in code:

- Settings come from named environment variables (`NOEMA_*`), the core reads them through one `Env` and refuses to start on a setting that is wrong, naming it and never its value. Secrets and keys are files named by a setting (`NOEMA_*_DIR`, `*_FILE`), read through the checked reader (`keyfiles.ReadFile`), never baked in.
- The one default found: `defaultAddr = ":8080"` in `cmd/core/main.go`, used when `NOEMA_CORE_ADDR` is unset. It is a listen address, not a safety value (AGENT-16 is not touched); a cluster sets the variable or takes the default. `probeHealth` dials `127.0.0.1` on that port inside the container, which is right for a container probe.
- No other literal host, port or path in production Go outside tests and the local-Postgres test helper. The model service refuses a `localhost` provider or evidence host (`providers/llm/transport.py`, `evidence/transport.py`); that is a guard, not a default.
- The Compose files hold the values of the bench profile (SYNTHETIC) as `environment:` entries; the compose-to-code names are checked by `cmd/core/compose_full_test.go`, which reads them.

## From Compose to a cluster: the gap list

No Kubernetes is built. Each line is work a cluster would need, in the order it would be met:

| Gap | Today (Compose) | What a cluster needs |
|---|---|---|
| Probes | Compose healthcheck on `/healthz`; no readiness gate | `livenessProbe` on `/healthz`, `readinessProbe` on `/readyz` (both exist on core and model); a startup probe for the core's recovery pass, which holds readiness until it ends (A476) |
| Files as secrets | named volumes filled by `*-init` one-shot services (keys, DSNs, TLS) | secrets mounted as files with the modes the checked reader requires (0400, owner, no link); the init services become a Job or an operator step |
| One-shot jobs | `migrate`, `tenant-init*`, `policy-publish*` with `restart: "no"` and `service_completed_successfully` ordering | Jobs, with the ordering expressed as init containers or an operator pipeline; forward-only migrations already make a rerun safe |
| Networks | separate Compose networks (`edge_net`, `data_net`, `provider_egress`, `bench_net`, ...) and a connection-test matrix | NetworkPolicies with the same allowed edges; the matrix (`deploy/compose/netcheck`) is the specification to port |
| mTLS between the services | certificates generated locally by `tls_local.sh` | certificates issued by the deployment's own authority, rotated; the services already read them from files |
| Hardening | `read_only`, `cap_drop: [ALL]`, `no-new-privileges`, non-root users | the same as `securityContext`; the images are distroless or slim and already non-root |
| Image supply | local `:dev` tags built by Compose | a registry, pinned by digest (the base images are already pinned by digest) |
| Temporal | one `auto-setup` container | the customer's own Temporal or a managed one; the core takes address, namespace, TLS files and task queue from settings |
| Graceful stop | the core drains its worker on SIGTERM (`shutdownTimeout` 10 s, drain setting) | `terminationGracePeriodSeconds` above both |
| Single tenant | one tenant set by `NOEMA_SESSION_TENANTS` | the first production shape is one dedicated deployment per customer in an approved region: one namespace, no shared cluster |
| Observability | JSON logs through the redactor; metrics tasks are OBS-04 | scrape and log collection configuration; not decided here |

Not decided here and for the Architect: which cluster distribution, whether secrets come from a mounted file or a secret store (OQ-09), and the region.
