# services/core/edge/session

Date: 2026-12-06 · Status: built and heavily tested; in use through `edge.Protected`

## What this is for

This package verifies the synthetic identity provider's session tokens and turns them into a `Principal` (tenant, subject, role, authentication reference). It also provides the HTTP middleware: session check, per-route role gate and the identity-in-body guard. Everything downstream (the gateway, reconstruction, confirmations, recovery) takes the tenant and principal from here and from nowhere else.

## Tasks and requirements

- EDG-01 – Core edge: synthetic IdP session checks, role enforcement – In progress, blocked=true (tasks.csv)
- STM-05 / recovery – `PrincipalTypeOf` serves the stored-role mapping (A490) – In progress
- PERD REQs: REQ-SEC-001, REQ-API-004 (the package comment), REQ-API-002, REQ-INP-002. SoT: INV-12, AGENT-10, AGENT-16. Rulings A1, A149.

## What is done

- `session.go`: `Verifier.Verify(token)` checks an ES256 JWT: signature (low-S enforced) against a key chosen by `kid`, audience, tenant (one of the deployment's), expiry, issue time, maximum lifetime, known roles. The principal comes from `sub` and nothing else. Roles: `RoleEndUser` (wire value still `customer`, the role of ruling A1 that the pack, migration 0036 and token claims use; moves in the A1072 follow-up), `ops`, `approver`, `audit`. Principal types: `end_user`, `operator`, `auditor`, `approver`; the Record stores the end user as `customer` in v1 to v4 events (`record/chain.StoredKind`, A1072).
- `http.go`: `Middleware` (session check, mints the correlation ID, puts the principal in context), `RequireRole`, `CheckTenant(principal, loginTenant)`, `CorrelationFromContext`, `FromContext`.
- `bodyidentity.go`: `RefuseBodyIdentity` is deny by default for request bodies: any object at any depth with an identity member name (case-folded) is refused; the body limit must be usable.
- `authenticator.go` (SEC-22, P6): `Authenticator`, the seam through which the session identity comes (`Authenticate(ctx, credential)`; `*Verifier` is its first implementation), `ValidatePrincipal` (applied by `Middleware` to whatever an Authenticator returns) and `NilAuthenticator`. The contract and the suite: [docs/security/authenticator-contract.md](../../../../docs/security/authenticator-contract.md), [../authtest](../authtest/README.md).
- `keys.go`: ECDSA P-256 PKIX key parsing only; `ParseRole`. `limits.go`: `LoadLimits` reads `session-limits.v1` (clock skew) and refuses anything else. `principaltype.go`: `PrincipalTypeOf` maps a stored role to the Intent Object principal kind, false for anything else.
- A token holding a carriage return or a newline is refused (the base64 decoder would skip it; SEC-22).
- Tests: forged, expired and wrong-tenant tokens, 24 kinds of bad token (per `status/EDG-01.md`), no-echo and correlation-chain tests, principal fields, message and confirmation body tests.

## What is not done

- Rate limits and revocation: a session closed or revoked mid-stream is not noticed (stated in `edge/events`); only expiry ends it.
- The token's claim names (`sub`, `aud`, `exp`, `iat`, `tenant_id`, `roles`) were an AGENT-02 default of EDG-01 slice 1; whether the enterprise IdP contract replaced them is not recorded.

## Blockers and constraints

- INV-12: identity, tenant and role only from the verified session; never from a body, query or header. AGENT-16: limits have no defaults. A subject over 64 characters fails closed downstream (see `record/reconstruct`).

## What it needs

The session public key, key id, audience, tenants and a `session-limits.v1` document.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `edge` | composes the chain | [../README.md](../README.md) |
| `edge/events` | uses principal and correlation | [../events](../events/README.md) |
| `inputgateway`, `record/reconstruct`, `trust/confirm`, `orchestrator/recovery` | take the principal | [../../inputgateway](../../inputgateway/README.md) |
| Synthetic IdP | issues the tokens | [../../cmd/synthetic-idp](../../cmd/synthetic-idp/) |
| Contract | `session-limits.v1` | [../../../../contracts/schemas](../../../../contracts/schemas/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./edge/session/...`.

## Sources and gaps

Read: package comments of `session.go`, `http.go`, `bodyidentity.go`, `principaltype.go`, `keys.go`, `limits.go`; `status/EDG-01.md` first lines; importer grep. This folder had no README before. Not recorded: all slices' status.
