# services/core/cmd/ops/opslistener

Date: 2026-12-06 · Status: built HTTP listener package with tests (library used by `cmd/ops`)

## What this is for

The one door through which a person sets or clears a tenant's kill switch, engages or clears one scope of the brake, or resolves a reversal freeze. A client must present a certificate that chains to the operator CA file, is valid now by the injected clock and is for client authentication. The certificate's common name becomes the principal of an admin `controlplane.Caller`; headers, query and body never name a person or role (INV-12). A request with a body is refused.

## Tasks and requirements

- EXE-06 – Tenant kill switch – Backlog (tasks.csv; code exists)
- SEC-09 – key management – In progress, blocked=true
- PERD: REQ-EXE-008, REQ-OPS-002, REQ-SEC-006. SoT: INV-03, INV-11, INV-12, INV-20. Rulings A666, A699, A710, A721.

## What is done

`listener.go`: routes `POST /v1/ops/tenants/{tenant}/kill-switch:set`, `:clear` and `POST /v1/ops/tenants/{tenant}/freezes/{freeze}/resolve`; `FreezeResolver` interface and its errors; `brakes.go`: `POST /v1/ops/tenants/{tenant}/brakes/{capability|principal}/{key}:engage` and `:clear` (A866, A1959; tests in `brakes_test.go`); `POST /v1/ops/tenants/{tenant}/connector-qualifications` (the body is a connector qualification record WITHOUT `sig`, decoded by the contract's decoder; `QualificationProvisioner` and its three errors; answers 200, 400, 401, 403, 404, 409, 422, 500 with fixed text). Required bounds: header, read, idle timeouts and a header size limit. Tests: `listener_test.go`, `pki_test.go`, `osread_test.go`.

## What is not done

No revocation list or serial deny-list (a recorded limit: operator certificates must be short-lived, at most 24 hours in the bench). It holds no database login; the `Switch` it is given does.

## Blockers and constraints

Protected CODEOWNERS path (`cmd/ops/`). Only the process that builds this listener may mount it (A699). No setting has a default.

## What it needs

The operator CA file, server certificate and key (required settings).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `cmd/ops` | the process that mounts it | [ops](../) |
| `execution/controlplane` | the `Switch` and `Caller` | [controlplane](../../../execution/controlplane/) |
| Compose TLS material | `tls_local.sh`, `core-tls` | [deploy/compose](../../../../../deploy/compose/) |
| CI | `core` workflow | [core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race ./cmd/ops/...`.

## Sources and gaps

Read: `doc.go`, route registrations. Not run: tests.
