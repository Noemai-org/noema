# services/core/cmd/ops/opslistener

Date: 2026-12-06 · Status: built HTTP listener package with tests (library used by `cmd/ops`)

## What this is for

The one door through which a person sets or clears a tenant's kill switch, engages one scope of the brake (every clear, of the switch or of a scope, is the act of the person whose operator token the request carries, never the certificate's, A2165, A2268), or resolves a reversal freeze. A client must present a certificate that chains to the operator CA file, is valid now by the injected clock and is for client authentication. The certificate's common name becomes the principal of an admin `controlplane.Caller`; headers, query and body never name a person or role (INV-12). A request with a body is refused.

## Tasks and requirements

- EXE-06 – Tenant kill switch – Backlog (tasks.csv; code exists)
- SEC-09 – key management – In progress, blocked=true
- PERD: REQ-EXE-008, REQ-OPS-002, REQ-SEC-006. SoT: INV-03, INV-11, INV-12, INV-20. Rulings A666, A699, A710, A721.

## What is done

`listener.go`: routes `POST /v1/ops/tenants/{tenant}/kill-switch:set`, `:clear` and `POST /v1/ops/tenants/{tenant}/freezes/{freeze}/resolve`; `FreezeResolver` interface and its errors; `brakes.go`: `POST /v1/ops/tenants/{tenant}/brakes/{capability|principal}/{key}:engage`, and `:clear`, which needs the person's operator token (A866, A2165; tests in `brakes_test.go` and `brake_clear_test.go`); `POST /v1/ops/tenants/{tenant}/connector-qualifications` (the body is a connector qualification record WITHOUT `sig`, decoded by the contract's decoder; `QualificationProvisioner` and its three errors; answers 200, 400, 401, 403, 404, 409, 422, 500 with fixed text). Required bounds: header, read, idle timeouts and a header size limit. Tests: `listener_test.go`, `pki_test.go`, `osread_test.go`.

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

## The mode route (TRU-22)

`POST /v1/ops/tenants/{tenant}/handoffs/{handoff_ref}/open` (`handoffs.go`; EXE-18, A2021) is served only when `Config.Handoffs` is set. It has no body and needs the client certificate and the operator token. The answers are this listener's own closed set, as the other routes' are, and no contract defines them:

| Status | Body |
|---|---|
| 200 | `{"handoff":"opened","handoff_ref","opened_by","opened_at","first"}`; `first` is false when somebody had opened it already, and the facts are the first opening's |
| 400, 401 | `bad_request`, `not_authenticated` |
| 403 | `refused` with `TOKEN_NOT_FOR_REQUEST` or `NOT_PERMITTED` |
| 404 | `not_found`: no such handoff, or another tenant's (the same answer) |
| 409 | `refused` with `TOKEN_REPLAYED`, `HANDOFF_IN_SHADOW`, or `HANDOFF_NOT_OPENABLE` when the decision names no mode, OFF, READ or a word that is no mode |

The token's `action_hash` is the SHA-256 of the RFC 8785 text of `{"action":"handoff.open","handoff_ref":…,"tenant_id":…}` (`operator.OpenActionHash`).

`POST /v1/ops/tenants/{tenant}/modes` (`modes.go`) is served only when `Config.Modes` is set. It checks the client certificate (the console's backend), then the `Authorization: Bearer` operator token, and hands both to the `ModeChanger` with the tenant of the path and the decoded `mode-change-request.v1`; the changer verifies the token against that tenant and that exact request, so the tenant and the person are the token's, never the body's or the path's. The answers are a closed set: `200 {"mode_change":"applied",...}`; `401 not_authenticated` (no or bad token, no certificate); `403`/`409`/`422 {"error":"refused","code":"...","reason":"..."}` for a refusal of the rules (`NOT_PERMITTED`, `CROSS_TENANT`, `STEP_UP_REQUIRED`, `STALE_VERSION`, `KILL_SWITCH_ON`, `GOVERNED_EVIDENCE_REQUIRED`, `ASSISTED_NOT_AVAILABLE`, `TOKEN_REPLAYED`, `UNCHANGED`, `INVALID_CONFIG`, `SEGMENT_UNSUPPORTED`, `TOKEN_NOT_FOR_REQUEST`); `400 bad_request`; `500 internal`. A refusal whose code is not in the set is `500`. A reason names no tenant, person or value.
