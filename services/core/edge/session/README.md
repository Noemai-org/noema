# services/core/edge/session

Date: 2026-12-20 (BEN-39 P3 added; earlier text 2026-12-06) · Status: built and heavily tested; in use through `edge.Protected`

## What this is for

This package verifies the synthetic identity provider's session tokens and turns them into a `Principal` (tenant, subject, role, authentication reference). It also provides the HTTP middleware: session check, per-route role gate and the identity-in-body guard. Everything downstream (the gateway, reconstruction, confirmations, recovery) takes the tenant and principal from here and from nowhere else.

## Tasks and requirements

- EDG-01 – Core edge: synthetic IdP session checks, role enforcement – In progress, blocked=true (tasks.csv)
- BEN-39 P3 – the agent role and strict agent claims (`agent.go`): A1490 D2 and D3 steps 1 to 3, A1518 – Draft, unmerged until GW1 (A1618)
- STM-05 / recovery – `PrincipalTypeOf` serves the stored-role mapping (A490) – In progress
- PERD REQs: REQ-SEC-001, REQ-API-004 (the package comment), REQ-API-002, REQ-INP-002. SoT: INV-12, AGENT-10, AGENT-16. Rulings A1, A149.

## What is done

- `session.go`: `Verifier.Verify(token)` checks an ES256 JWT: signature (either form, low-S or high-S, A2138 (4); an agent token stays strict low-S) against a key chosen by `kid`, audience, tenant (one of the deployment's), expiry, issue time, maximum lifetime, known roles. The principal comes from `sub` and nothing else. Roles: `RoleEndUser` (wire value still `customer`, the role of ruling A1 that the pack, migration 0036 and token claims use; moves in the A1072 follow-up), `ops`, `approver`, `audit`. Principal types: `end_user`, `operator`, `auditor`, `approver`; the Record stores the end user as `customer` in v1 to v4 events (`record/chain.StoredKind`, A1072).
- `agent.go` (BEN-39 P3): `RoleAgent` is not one of ruling A1's four roles, so `Verify`, `Middleware` and `RequireRole` refuse an agent token. `AgentVerifier.VerifyAgent` shares the header and ES256 checks (`checkSigned`) and decodes a closed claim set strictly (at any depth, no member name that is not an exact, case-sensitive name of the set, and no two names equal under case folding, A1683; `encoding/json` alone matches names by case folding): `sub` (`usr_`, the represented principal), `aud`, `iss`, `tenant_id`, `roles` = `["agent"]`, `iat`, `exp`, `actor_kind` = `AGENT`, `agent_id`, `delegation_ref` (one link), `cnf` = `{"kid": agk_}`. No assurance claim. The lifetime ceiling is Founder configuration below the human ceiling; the skew is the session skew. `AgentMiddleware` puts an `AgentPrincipal` in its own context key (`AgentFromContext`); exactly one Authorization header.
- `principalform.go` (A2135, TRU-RELEASE-2c): a verified token for a principal whose id holds a colon is refused with the typed `PrincipalFormError` (still `ErrInvalid`: the client sees the one 401); `WithPrincipalRefusals` wraps any Authenticator, refuses a colon principal it hands back, and records each refused session once through a sink (SECURITY_EVENT PRINCIPAL_REFUSED, record-event.v4 minor 4.16); `ValidatePrincipal` refuses a colon id too.
- `http.go`: `Middleware` (session check, mints the correlation ID, puts the principal in context), `RequireRole`, `CheckTenant(principal, loginTenant)`, `CorrelationFromContext`, `FromContext`.
- `bodyidentity.go`: `RefuseBodyIdentity` is deny by default for request bodies: any object at any depth with an identity member name (case-folded) is refused; the body limit must be usable.
- `authenticator.go` (SEC-22, P6): `Authenticator`, the seam through which the session identity comes (`Authenticate(ctx, credential)`; `*Verifier` is its first implementation), `ValidatePrincipal` (applied by `Middleware` to whatever an Authenticator returns) and `NilAuthenticator`. The contract and the suite: [docs/security/authenticator-contract.md](../../../../docs/security/authenticator-contract.md), [../authtest](../authtest/README.md).
- `keys.go`: ECDSA P-256 PKIX key parsing only; `ParseRole`. `limits.go`: `LoadLimits` reads `session-limits.v1` (clock skew) and refuses anything else. `principaltype.go`: `PrincipalTypeOf` maps a stored role to the Intent Object principal kind, false for anything else.
- A token holding a carriage return or a newline is refused (the base64 decoder would skip it; SEC-22).
- Tests: forged, expired and wrong-tenant tokens, 24 kinds of bad token (per `status/EDG-01.md`), no-echo and correlation-chain tests, principal fields, message and confirmation body tests.

## What is not done

- BEN-39: no route mounts `AgentMiddleware` yet (P6). The represented principal is an end user only ([OPEN] in `status/BEN-39.md`, P3).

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
