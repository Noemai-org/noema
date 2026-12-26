# services/core/edge/authtest

Date: 2026-12-22 · Status: built (SEC-22, P6); test helper only, no production package imports it

## What this is for

The conformance suite of `session.Authenticator`. Any implementation (the synthetic IdP's verifier today; an adapter to the enterprise's IdP before go-live) must pass it before it is mounted. It holds no implementation: the implementation's test supplies a `Harness` that mints a token for each case, and the suite judges what the Authenticator does with it. Every key and token it is run with is SYNTHETIC (AGENT-25).

## Tasks and requirements

- SEC-22 – P6 Authenticator interface. PERD REQs: REQ-SEC-001, REQ-API-004, REQ-API-002. SoT: INV-12, INV-16, AGENT-10.

## What is done

- `authtest.go`: `Harness`, `Check` and `Run`: valid, valid for another principal, forged, tampered, expired, not yet valid, wrong audience, issuer and tenant, `alg: none`, key confusion, unknown key, two roles, unknown role, overlong lifetime, replay, replay after expiry, junk, concurrency, error hygiene. Mandatory cases cannot be skipped; format-specific ones may be declared not applicable with a reason.
- `edge.go`: `Probe`, `EdgeHarness`, `CheckEdge` and `RunEdge`: nothing but the session sets the identity (INV-12): 39 identity headers, 14 query members, cookies, a second credential in another header and 8 identity bodies; no session is refused; every bad session gets one answer.
- `verifier_test.go`: the first implementation passes, and seven broken implementations are caught.

## What is not done

- No adapter to an enterprise IdP exists; none is promised here. The contract it must meet is [docs/security/authenticator-contract.md](../../../../docs/security/authenticator-contract.md).

## How to run its tests

`cd services/core && go test -race ./edge/...`
