# SEC-22 · P6 the Authenticator interface and its conformance suite

Date: 2026-12-22 · Owner: slice owner under the Integration Owner (IO) · Status: built, draft PR; CI not yet read (see "Checks I could not run")

This file records what was done and what was not. It defines no requirement, contract or decision. Sources: Founder's report v5.3 Part 4 P6 ("an Authenticator interface so the session identity (INV-12) can come from the enterprise IdP: OIDC first, SAML later. Service identities stay separate"); tasks.csv row SEC-22 (done when: "Contract test passes; no caller-supplied identity is accepted"); REQ-SEC-001, REQ-API-004, REQ-API-002; INV-12, INV-16, AGENT-10.

## Audit (AGENTS §3a): done_when against `main` at f60475688

| done_when item | What `main` already satisfied | What was missing |
|---|---|---|
| An interface behind which the session authenticator sits | Nothing. `edge.Options.Verifier` was a concrete `*session.Verifier` (`edge/edge.go:21`); `session.Middleware(v *Verifier, ...)` (`edge/session/http.go:54`). | The interface, `session.Authenticator`; `Options.Verifier` and `Middleware` take it. |
| No caller-supplied identity is accepted | Bodies: `RefuseBodyIdentity` refuses a body that names an identity at any depth (`edge/session/bodyidentity.go`, tests `bodyidentity_test.go`, `edge_test.go:203`). The principal is only ever set by `Middleware` from the verified token (`session.go` Verify; `principal_fields_test.go`). | No test that a header, a query member, a cookie, a second credential in another header, or a session in a cookie or the query could not set or replace the identity. Added (`authtest/edge.go`, `CheckEdge`). |
| Contract test passes | Verifier-specific tests: 24 kinds of bad token (`session_test.go:112`), time boundaries, fuzz, respelling. | An implementation-neutral contract test any Authenticator must pass. Added (`authtest`, `Check`). It found a defect in the first implementation (below). |
| (P6) a documented contract for a real IdP adapter | Nothing. | `docs/security/authenticator-contract.md`. |

## Overlap check (AGENTS §3b), open PRs read with `gh api` at start

Open PRs that touch my non-test paths: #1588 (BEN-39 P6, `edge/edge.go`: a `Route.Agent` field, `publicAreas`, `checkRoute`, `mount`) and #1586-chain / #1609 (BEN-39 P3 and SEC-19, `edge/session/session.go`: `Verify` split into `checkSigned` and `VerifyAgent`), #1591 (`session/bodyidentity.go`, tests only for names). `git merge-tree` of my head against each of those heads: no conflict in any file of this PR (their conflicts are with `main` on `contracts/legacy-versions.json` and others, not with mine). My `edge.go` change is two lines in `Options` and `Protected`; my `session.go` change is the `b64` line and one import. I cut from `origin/main`; I am not stacked.

**For whoever merges the BEN-39 chain after this:** the refusal of CR and LF lives in `session/strictdecoder.go`, behind the `b64` variable, so the `checkSigned` of #1586 (shared by `Verify` and `VerifyAgent`) is covered with no further edit. If that branch rewrites the `b64` line, the CR and LF regression test (`TestACarriageReturnOrNewlineInATokenIsRefused`) fails and says so.

## What changed

| File | Change |
|---|---|
| `edge/session/authenticator.go` (new) | `Authenticator` (`Authenticate(ctx, credential)`), `(*Verifier).Authenticate` (nil receiver and ended request refuse), `ValidatePrincipal`, `NilAuthenticator` (sees a typed nil) |
| `edge/session/http.go` | `Middleware` takes an `Authenticator`; `authenticate` fails closed on an absent Authenticator, an error (the principal that came with it is dropped) and a principal `ValidatePrincipal` refuses |
| `edge/edge.go` | `Options.Verifier` is a `session.Authenticator` (name kept so no caller changes); `Protected` refuses nil and typed nil |
| `edge/session/strictdecoder.go` (new), `session.go` | the one token decoder refuses CR and LF; `b64` is it |
| `edge/authtest/` (new) | the conformance suite (`authtest.go`), the edge identity-source suite (`edge.go`), the first implementation's run and seven broken implementations (`verifier_test.go`) |
| `edge/authenticator_seam_test.go`, `edge/session/authenticator_test.go` (new) | seam tests |
| `docs/security/authenticator-contract.md` (new); READMEs of `edge`, `edge/session`, `edge/authtest`, `docs/security` | the contract and the as-built text |

No behaviour change for the first implementation, with one tightening that is a defect fix: **a token containing a carriage return or line feed is now refused.** Before: `Verify(good + "\n")` returned the principal, because Go's base64 decoder skips CR and LF (the suite's junk case found it; four of six spellings were accepted at the red commit). It was not reachable through HTTP (a header value cannot hold CR or LF), so no exploit path through the edge is known; the interface is where it would have bitten. No threshold, TTL, margin, skew or default changed.

## Decisions I took (AGENT-02: smallest safe default, evidence that would invalidate it)

1. **The interface carries a context.** Default: `Authenticate(ctx, credential)`. Why: an adapter with any I/O needs a deadline, and the seam is cheapest to shape now, with one implementation. Invalidated if the Architect wants a different seam.
2. **Assurance is not an output of the Authenticator.** CON-09 (N3, A828.1) says `assurance` is "set only by the approval-evidence verification of N2 (TRU-15)". Adding it to `Principal` would give a second source. The contract note says so and says an IdP's step-up evidence reaches Trust through the TRU-15 approval token. Invalidated if the operator-console slice needs a session-level assurance.
3. **Replay.** The first implementation has no `jti`, so a replay inside the token's life is accepted (ruling A1 item 8, a named residual risk). The suite pins "same principal both times" for such an implementation, and checks a declared single-use implementation.
4. **A principal check that a hostile Authenticator cannot skip.** `ValidatePrincipal` is applied by `Middleware`, not trusted from the implementation. It imposes no pattern on `sub` (the synthetic IdP's subjects are not `usr_` IDs); it checks `AuthnRef` against the `SessionId` shape of common.v1.

## Red-first evidence

- `d708ff1c6` (RED, behavioural): `TestACarriageReturnOrNewlineInATokenIsRefused` fails on the unfixed verifier: `newline at the end`, `carriage return at the end`, `CRLF at the end`, `newline inside the signature`: `got <nil>, want ErrInvalid`. Run in a clean worktree at that commit. Fix: `9fba9f468`, moved to the shared decoder in `a7b6a3eee`.
- `9d184db3d` (RED, build): `authenticator_test.go` and `authtest/verifier_test.go` do not compile (`undefined: session.Authenticator`, `session.ValidatePrincipal`; the `authtest` package has no non-test files). Green: `8ecd39d05`, `a9295865e`.
- "Red not observed in CI": I pushed no red commit before this PR and CI has not run on these commits when this file was written (AGENTS §11, A770). The red runs above are local, in a clean worktree.

## Tests (what proves what)

| Test | Proves |
|---|---|
| `authtest.TestTheVerifierConformsToTheAuthenticatorContract` | REQ-SEC-001: valid, other principal, forged, expired, not yet valid, wrong audience, issuer and tenant, tampered claims, alg none, key confusion, unknown key, two roles, unknown role, overlong lifetime, junk (22 spellings, up to 1 MiB), concurrency, replay, replay after expiry, no token text in an error |
| `authtest.TestNothingButTheSessionSetsTheIdentity` | INV-12, AGENT-10: 39 identity headers, 14 query members, cookies, a second credential in another header, 8 identity bodies; no session; five kinds of bad session answered alike |
| `authtest.TestMutant*` (7) | the suite fails an Authenticator that: accepts `alg: none`; ignores expiry; trusts an unsigned payload; returns a principal with an error; panics on an empty credential; puts the token in its error; declares single use and accepts a replay |
| `session.TestValidatePrincipal` | 14 defects of a principal are each refused |
| `session.TestTheMiddlewareDoesNotTrustAnAuthenticator` | an error with a full principal, an empty principal, no tenant, an unknown role: 401, handler never runs |
| `session.TestAnEndedRequestIsNotAuthenticated...` | INV-16; the Authenticator is given the request's own context |
| `edge.TestProtectedRefusesAnAbsentAuthenticator`, `...ServesAnyAuthenticatorAndChecksItsPrincipal` | nil and typed nil build no handler; a second implementation is served |
| `session.TestACarriageReturnOrNewlineInATokenIsRefused` | regression of the defect found |

Record events: this slice adds no Record event and no consequential write; the edge refusals it covers write none today (the 401 path logs `session rejected` with the correlation ID only). No new event type is claimed.

## Hand mutants (run on the final code; each restored with `git checkout`; script kept in the scratchpad, not in the repo)

| # | Mutant | Result |
|---|---|---|
| M1 | `Middleware` takes the principal's ID from header `X-Principal-Id` | KILLED by `TestNothingButTheSessionSetsTheIdentity` |
| M2 | the verifier accepts `alg: none` | KILLED by the conformance run and `TestEveryKindOfBadTokenIsRejectedAsInvalid` |
| M3 | `ValidatePrincipal` accepts everything | KILLED (`TestValidatePrincipal`, middleware and edge seam tests) |
| M4 | `Middleware` does not call `ValidatePrincipal` | KILLED |
| M5 | typed nil Authenticator not detected | KILLED (the test panics on the nil verifier path) |
| M6 | the decoder stops refusing CR and LF | KILLED |
| M7 | tenant not checked | KILLED |
| M8 | audience not checked | KILLED |
| M9 | `authenticate` returns the principal that came with an error | SURVIVED: equivalent. The caller ignores the principal when `err != nil` (it writes 401), so the value cannot be observed. The drop is kept as defence in depth. |
| M10 | `Protected` accepts a nil Authenticator | KILLED |
| M11 | expiry not checked | KILLED |
| M12 | an ended request is still authenticated | KILLED |

## Adversarial QA checklist (what I ran)

- [x] Failing test first, seen failing, in its own commit (above).
- [x] Boundary and fault cases: empty credential, 1 MiB credential, 64 KiB of dots, binary, `null`/`{}`/`[]`, a valid token with a leading or trailing space, newline, `.extra`, `Bearer ` prefix, upper-cased, truncated; nil and typed-nil Authenticator; cancelled context; concurrent use (`go test -race`, 16 goroutines in the suite and 32 in a test); replay inside and after the token's life; clock advanced past expiry; wrong tenant; wrong principal across two tokens (no state bleed); an Authenticator that panics.
- [x] Try to break: identity from a header, a query member, a cookie, a body, a second credential in another header, a session in a cookie or the query (refused); two roles; role confusion; alg none; HS256 keyed with the public key; tampered payload under an old signature; a respelled token (CR, LF).
- [x] `git diff --stat origin/main...HEAD` lists only `services/core/edge/**`, `docs/security/**` and `status/SEC-22.md` (checked against `git log origin/main..HEAD` and the diff).
- [x] gitleaks over `origin/main..HEAD`: no leaks. (First run found 3: a `ses_` literal and a token-shaped string in my tests, the AGENTS §15 lesson of 26 Nov 2026. I rewrote my unpublished local commits to remove them and re-ran.)
- [x] `gofmt -l` clean, `go vet ./edge/...` clean, golint `[]`, `neutrality_guard.py` exit 0 (it flagged `customer` in my test; fixed by naming the role through its constant).
- [x] `go test -race -count=1 ./edge/...` ok. Wide run with the pgsodium shim (shim not committed, restored with `git checkout`): `./cmd/core/... ./record/reconstruct/... ./cmd/synthetic-idp/... ./inputgateway/... ./edge/...` all `ok`. No failing set to compare.
- [ ] CI at the head: not read (not yet pushed when this was written). See the PR.

## Not done, and why

- No OIDC or SAML adapter, no new library, no JWKS fetch (brief). Only the seam, the contract and the suite.
- `ValidatePrincipal` does not check a clock: expiry is the Authenticator's proof. A principal whose `ExpiresAt` is already past is not refused by the middleware.
- Revocation of a session before expiry: not built (stated in `edge/events`).
- Key rotation with more than one active key: `NewVerifier` takes a map, so the verifier supports it, but `edge.Load` configures one key. Not changed.
- The agent (Mode 2) authentication of BEN-39 is a different seam (`AgentMiddleware`); not touched.

## Open questions (Founder or Architect)

1. `[FOUNDER VALUE]` the staleness an adapter may tolerate for a key set it cannot refresh.
2. May an adapter call the IdP on the request path (introspection)? The note assumes not.
3. Where is the IdP group to role map held (a pack is data; the adapter's configuration is code)?
4. `errors.v2` is what the edge emits; `errors.v3` is called the public body in the inventory (A187). Not mine to move; noted because the contract note cites "one answer".

## Index rows to add (for the IO; I did not edit the shared index files)

- `docs/architecture.md`: `services/core/edge/session` Authenticator seam and `edge/authtest` conformance suite: SEC-22 (REQ-SEC-001, REQ-API-004; INV-12, INV-16; SoT §47); contract `docs/security/authenticator-contract.md`.
- `services/core/README.md` and `services/core/platform/README.md`: a row for `edge/authtest` (test helper; no production package imports it).
- `docs/security/README.md` already carries the row (the folder README is not one of the three shared indexes).

## Pre-work for the next agent

- Exact next step: the TRU-15 approval token (open PRs #1556, #1610) is where an IdP's `auth_time` and `amr` enter; an OIDC adapter must pass `authtest.Run` and `authtest.RunEdge`.
- Files to read first: `docs/security/authenticator-contract.md`, `edge/session/authenticator.go`, `edge/authtest/authtest.go`.
- Do not touch: `edge/session/agent.go` and `agentkeys/` (BEN-39), `bodyidentity.go` (#1591).
