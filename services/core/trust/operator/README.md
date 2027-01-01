# trust/operator

Date: 2026-12-22 · Status: built (TRU-22, P1); not yet merged

## What this is for

Verifies the operator token: the credential of the one person who changes a capability's mode (SoT v1.18 §39 "One action changes a mode", BD-17). It gives `modes.Decide` an `Operator` whose person, tenant, permissions, login strength and once-only id are read from the verified token and from nothing else (INV-12).

## Requirements

REQ-TRU-017, REQ-SEC-001; INV-12, INV-25; SoT v1.18 §39; `docs/design/operator-role.md` sections 3 and 4.

## What it does

- ES256, either signature form (low-S or high-S, A2138 (4); the once-only id `jti` is what makes a token single-use, never its bytes), strict base64, header members `alg`, `kid`, `typ` only; issuer, audience `operator` and every claim exact. A session token, an approval token (`approver`) and an agent credential are all refused as one. One error for every refusal (`ErrInvalid`).
- `Verify(token, tenant, request)` also checks the token is for this tenant and this exact request: its `action_hash` is the SHA-256 of the RFC 8785 text of the tenant and every member of the `mode-change-request.v1` (`ActionHash`). An authentic token for another tenant or another change is `ErrNotForThisRequest`.
- `VerifyOpen` and `VerifyBrakeClear` do the same for the opening of one handoff and the clearing of one scope of the brake (`brake.go`; EXE-12, A2165).
- The strength of the login is `STEP_UP` only when the deployment's `Policy` (age, allowed factors, at least one possession factor) holds; otherwise `SESSION`. With no policy no login is `STEP_UP`, so every raise is refused and a lowering is not. A partly set policy does not start.
- It does not remember a token. The `jti` is spent by `modestore` in the change's own transaction (migration 0202).

- `Config.RefusedAMR` lists factors that prove nobody: a token whose login used one is invalid for every action, and a policy that names one does not start. The two commands fill it for a deployment with the synthetic factor (`cmd/internal/operatorkeys`, A2236); this package does not know the run profile.

## What it does not do

It does not decide whether a change is allowed (`trust/modes.Decide` does), call the identity provider, or know a revocation: the token's expiry is the window (design note, section 8). No number is in it; the lifetime ceiling of `edge/session` is held by the composition (`cmd/ops`), because Trust imports nothing of the edge. The claim names are a proposal that the issuer of the operator token must agree to before either side merges (AGENT-15).

## How to run its tests

`cd services/core && go test ./trust/operator`.
