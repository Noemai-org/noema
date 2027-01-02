# services/core/cmd/ops

Date: 2026-12-06 · Status: process built (`main.go`) with the listener package; not yet in the core image

## What this is for

The operator door to the tenant kill switch and to reversal-freeze resolution. The `ops` process is the only one that holds each tenant's admin emitter login (A699). It reads its settings, builds one database pool per tenant, loads the admin signing keys, and serves its POST routes over mutual TLS through the `opslistener` package: set and clear the kill switch, engage a scoped brake (a clear is a person's own act: A2165), resolve a reversal freeze, and sign and store a connector qualification record. Identity comes only from the verified client certificate.

## Tasks and requirements

- EXE-06 – Tenant kill switch: no grant issued and no write dispatched while on – Backlog (tasks.csv says Backlog; the process, freeze route and tests exist, so the plan row lags the code)
- SEC-09 – key management – In progress, blocked=true
- PERD: REQ-EXE-008, REQ-OPS-002, REQ-SEC-006. SoT: INV-03, INV-11, INV-12, INV-20. Rulings A666, A699, A710, A721, A775, A783, A799, A802, A815.

## What is done

- `main.go`: required settings with no defaults (`NOEMA_OPS_LISTEN_ADDR`, `_DSN_DIR`, `_KEY_DIR`, `_KEY_MAX_ACTIVE`, the three TLS file settings, `_SWITCH_TIMEOUT_MS`, `_HEADER_TIMEOUT_MS`, `_READ_TIMEOUT_MS`, `_WRITE_TIMEOUT_MS`, `_IDLE_TIMEOUT_MS`, `_MAX_HEADER_BYTES`, `_MAX_CERT_VALIDITY_HOURS`).
- `freezes.go`: `freezeResolver` appends `CONTRADICTION_FREEZE_CLEARED` as `admin:<certificate name>` in one transaction on the tenant's admin emitter login; the Record first.
- `qualifications.go`: `qualificationProvisioner` checks a connector qualification record against its evidence (`connector.Check`, injected clock), seals it under the newest key of the qualification ring (`NOEMA_QUALIFICATION_KEY_DIR`, `NOEMA_QUALIFICATION_KEY_MAX_ACTIVE`, no default; the ops process is the only signer, A1024) and stores it through `connector_qualification_provision(bytea)` as the tenant's admin emitter login. It writes no Record event yet (the chain writer is on record-event.v3; see `status/EXE-15.md`).
- Routes: `POST /v1/ops/tenants/{tenant}/kill-switch:set` and `:clear`, `POST .../brakes/{kind}/{key}:engage` and `:clear` (both clears need the person's operator token with the permission `brake.clear` and a fresh sign-in, `brakes.go`, A2165, A2268), `POST .../freezes/{freeze}/resolve`, `POST .../connector-qualifications` (see [opslistener](opslistener/)).
- TRU-22: `POST /v1/ops/tenants/{tenant}/modes`, the operator's mode change (`modes.go`, `modes_settings.go`). It needs the listener's client certificate AND the person's operator token (`Authorization: Bearer`, audience `operator`, permission `mode.change`, bound to the exact request, single use); the body is a `mode-change-request.v1` that names no tenant and no person; one action, no second approver. It is served only when its settings are all given (`NOEMA_OPS_OPERATOR_KEY_DIR`, `_ISSUER`, `_MAX_LIFETIME_SECONDS`, `_SKEW_SECONDS`, `NOEMA_OPS_MODE_EVIDENCE_DIR` and the core's `NOEMA_PACK_DIR`, `_MANIFEST`, `_MAX_BYTES`, and for tenants bound to more packs `NOEMA_PACK_SET_ROOT` with `NOEMA_PACK_SET_MANIFESTS`, both or neither: GOVERNED rests on the one pack that declares the capability, A2116), with the Founders' step-up policy (`NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS`, `_ALLOWED_AMR`, `_POSSESSION_AMR`) all given or none; with no policy no raise is accepted and a lowering is. See [trust/operator](../../trust/operator/) and [cmd/modeinit](../modeinit/).
- EXE-18: `POST /v1/ops/tenants/{tenant}/handoffs/{handoff_ref}/open`, an operator opens a handoff (`handoffs.go`; A1891, A2021). It needs the client certificate AND the person's operator token with the permission `handoff.open`, bound to that handoff and used once, in the transaction that opens it. It has no body, needs no STEP_UP login (it changes nothing in a target) and is served with the operator settings above. The first opening writes `HANDOFF_OPENED`; a later one answers the first one's facts. The kill switch does not stop it.
- REC-07: `POST /v1/ops/tenants/{tenant}/anchor-corrections`, a person corrects one wrong anchor of the write-once store (`anchorcorrections.go`, `anchorcorrections_settings.go`; A2241, A2390d). It needs the client certificate AND the person's operator token (permission `anchor.correct`, a fresh sign-in, bound to that tenant, anchor and reason, used once); there is no second approver. It is served only when its settings are ALL given (none: no route), and they need the operator settings above: `NOEMA_OPS_RECORD_KEY_DIR` and `NOEMA_OPS_RECORD_KEY_MAX_ACTIVE` (the Record key ring, `core-record.ed25519.<n>.key`, a directory of its own and never the admin ring's), `NOEMA_ANCHOR_WRITER_FILE` (the put-only store identity) and `NOEMA_ANCHOR_VERIFIER_FILE` (the read-only one; a different file and a different key ID). Every file is read by the checked reader: a regular file, not a link, owned by this process, mode 0400; anything else stops the start, and an error names the setting and never a path or a value. The deployment mounts these files for the ops container only and pins the public half of the Record key in the verifier's `NOEMA_RECORD_ANCHOR_CORRECTION_PINNED_KEYS_FILE` (record-anchor). No new database login or pool: the Record event is appended on the tenant's admin emitter login the process already holds.
- Tests: `main_test.go`, `freezes_test.go`, and the listener tests (no database for the kill switch path; the real path is tested in `execution/controlplane`).

## What is not done

- Not built into the core image (Dockerfile has no `ops` line); `deploy/compose/bench-ops.yml` is an optional overlay that waits for it.
- Revocation: none by design; the operator CA must issue short-lived certificates.

## Blockers and constraints

- Protected in CODEOWNERS (both founders); Tier 1. The operator CA is a different CA from the service CA. Settings and logins as files (AGENT-13).

## What it needs

Adding `ops` to the Dockerfile and Compose wiring (IL, EL); an operator CA and certificates.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Listener package | mTLS routes | [opslistener](opslistener/) |
| `execution/controlplane` | `Switch` it calls | [controlplane](../../execution/controlplane/) |
| `record/chain` | appends events | [chain](../../record/chain/) |
| Compose overlay | optional bench stack | [bench-ops.yml](../../../../deploy/compose/bench-ops.yml) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race ./cmd/ops/...`.

## Sources and gaps

Read: old README (it said the main was not built, then described it; resolved from the code), `main.go` constants, `freezes.go` header, `bench-ops.yml`, Dockerfile. Not run: tests.
