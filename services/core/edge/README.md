# services/core/edge

Date: 2026-12-06 · Status: session verification, the body guard and the role gate are built and in use; rate limits are not built

## What this is for

The edge is where client traffic meets the core. Every public request passes through one chain: check the signed session token, check that the caller's role may use the route, refuse any body that tries to name an identity, then call the route's handler with the verified principal in its context. Identity comes from the session and nothing else. `cmd/core` mounts it under `/v1/`; the input gateway, events, reconstruction, investigation, confirmation and messages routes sit behind it.

## Tasks and requirements

- EDG-01 – Core edge: synthetic IdP session checks, per-session rate limits, role enforcement per route – In progress, blocked=true (tasks.csv)
- EDG-02 – The server-sent events route – In progress, blocked=true (see [events](events/README.md))
- EDG-03 – The edge response cap on `POST /v1/conversations` – Done
- SEC-22 – The Authenticator seam (P6): `edge.Options.Verifier` takes any `session.Authenticator`; the synthetic IdP's verifier is the first; [the contract](../../../docs/security/authenticator-contract.md)
- SEC-04 – Control plane separated from data plane – Done (the public edge refuses admin and key routes at construction)
- PERD REQs: REQ-API-004, REQ-API-002, REQ-SEC-001, REQ-INP-002, REQ-SEC-008. SoT: INV-12, AGENT-10, AGENT-16. Ruling A1, A54, OD-P-79.

## What is done

1. `edge.Protected` / `edge.Load` build the chain. Step 1 session check: no credential is 401 `UNAUTHENTICATED`, any bad token is 401 `SESSION_INVALID` (one message for all). Step 2 role gate: a role the route does not list is 404 `NOT_FOUND_OR_NOT_AUTHORIZED`. Step 3 body guard: a body that names an identity at any depth, is not one JSON document, is not `application/json` or exceeds the limit is 400 `INPUT_INVALID`. Step 4 the handler.
2. A path or method that no route registers is denied by default (401 without a session, 404 with one). A configuration that cannot be applied safely returns an error and no handler.
3. The public edge serves only these first path segments: `conversations`, `confirmations`, `investigations`, `reconstructions`, `ops`, `record`, `outcomes`; no segment may contain `key` or `rotat`.
4. `Load` reads six settings, all or none (no defaults): `NOEMA_SESSION_PUBLIC_KEY_FILE`, `NOEMA_SESSION_KID`, `NOEMA_SESSION_AUDIENCE`, `NOEMA_SESSION_TENANTS`, `NOEMA_SESSION_LIMITS_FILE`, `NOEMA_MAX_BODY_BYTES`. With none it returns no handler and the core serves health only.
5. The edge mints one correlation ID per request; a caller's `Noema-Correlation-Id` is never adopted or echoed (REQ-SEC-003).
6. Tests: `edge_test.go`, `load_test.go`, `authz_matrix_test.go`, `refuse_test.go`. Synthetic tokens come from [edgetest](edgetest/README.md).
7. The per-tenant Record reader pools (`NOEMA_RECORD_READ_DSN_DIR`, `cmd/core/recordpools.go`) are how the reconstruction route gets its connection; the old README describes the directory rules (regular files named by tenant ID, no shared login, no DSN in errors).

## What is not done

- Per-session rate limits (named in the EDG-01 task) and request IDs beyond the correlation ID: no rate-limit code was found in this folder. `doc.go` says rate limits "arrive with their tasks".
- The old README said the SSE and investigation routes were not mounted; `cmd/core/compose.go` now mounts events and other routes.
- `session.CheckTenant` is called where a handler reaches the database; a route that gets a connection another way must carry the call and its test.
- The admin listener's route spelling (`{v}:publish` cannot be mounted on Go's `ServeMux`) is open for the Engineering Lead and the Architect (noema#505).

## Blockers and constraints

- Not in CODEOWNERS as protected, but INV-12 and the session rules (ruling A1) bind it. May not decide, execute, verify, or import internals of trust, execution or outcome (`doc.go`). A new public area needs an Architect decision and a matrix row first.

## What it needs

The session public key, tenants list and limits document; `make bench-tokens` for a synthetic set (`deploy/compose/bench_tokens.sh`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `edge/session` | token verifier, role gate, body guard | [session](session/README.md) |
| `edge/events` | the SSE route | [events](events/README.md) |
| `edge/edgetest` | test tokens | [edgetest](edgetest/README.md) |
| `edge/authtest` | the conformance suite of `session.Authenticator` (SEC-22) | [authtest](authtest/README.md) |
| `cmd/core` | composition root | [../cmd/core](../cmd/core/) |
| `inputgateway`, `record/reconstruct` | routes behind the edge | [../inputgateway](../inputgateway/README.md), [../record/reconstruct](../record/reconstruct/README.md) |
| Contracts | `session-limits.v1`, error envelope | [../../../contracts](../../../contracts/) |
| CI | core workflow | [core.yml](../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./edge/...`; `make bench-tokens-test` for the token script (named in the old README; not re-checked).

## Sources and gaps

Read: old README, `doc.go`, `load.go`, `cmd/core/compose.go` route grep, tasks.csv, status file names. Not recorded: the current EDG-01 slice state.
