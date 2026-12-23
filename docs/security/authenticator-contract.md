# The Authenticator contract

Date: 2026-12-22 · Status: the seam and its conformance suite are built (SEC-22, P6); no adapter to an enterprise IdP is built or promised here

## What this is for

The session identity (who the caller is, which tenant, which role) reaches the core through one interface, `session.Authenticator` in `services/core/edge/session`. Today the synthetic IdP's ES256 verifier is the only implementation. Before go-live an adapter to the enterprise's own identity provider (OIDC first, SAML later; Founder's report v5.3, Part 4, P6) must sit behind the same interface and pass the same suite. This note says what such an adapter must provide, what it must never do, and how it is tested. It defines no requirement: INV-12, AGENT-10, REQ-SEC-001, REQ-API-004 and INV-16 do.

Service identities are a separate thing. Service to service is mTLS (REQ-API-005, PERD §39.1); it never comes through this interface.

## The interface

```go
type Authenticator interface {
    Authenticate(ctx context.Context, credential string) (Principal, error)
}
```

- It receives the request's context (a deadline and cancellation, never a value from the request) and the bearer credential. It receives no header, no query, no body and no peer address. **Nothing else in a request can therefore name the caller (INV-12).**
- It returns a `Principal` or an error, never both. Every refusal satisfies `errors.Is(err, session.ErrInvalid)`; the HTTP edge turns every refusal into one answer (401 `SESSION_INVALID`, one fixed message), so a caller learns nothing about which check failed (REQ-API-002).
- `edge.Options.Verifier` and `session.Middleware` take any `Authenticator`. What it returns is checked again by `session.ValidatePrincipal` before a handler runs. An absent Authenticator (including a typed nil) builds no handler.

## What an adapter must provide

| Item | The contract | Where it comes from today |
|---|---|---|
| Issuer | One configured issuer, compared for exact equality (case and a trailing slash included). A token from any other issuer is refused. The principal's `AssertedBy` is the verified issuer. | `session.Issuer` (`noema-poc-idp`, ruling A1). An adapter reads its own from configuration, never from a default. |
| Audience | One configured audience, exact match; an array or a missing audience is refused. | `NOEMA_SESSION_AUDIENCE` |
| Tenant | The token's tenant must be one the deployment serves; any other is refused. The tenant is never taken from the request. | `NOEMA_SESSION_TENANTS` |
| One role | Exactly one of the four roles (`customer`, `ops`, `approver`, `audit`; the end user's wire value is still `customer`, A1072). An adapter that maps IdP groups to roles states the map in configuration and refuses a principal in none or in two. | `session.Role` |
| Principal type | `PrincipalType` agrees with the role (`end_user`, `operator`, `approver`, `auditor`). `ValidatePrincipal` checks it. | `PrincipalTypeOf` |
| Keys and rotation | Signing keys are known by key identifier. More than one may be active during a rotation. A token naming an unknown key, or carrying its own key (`jwk`, `jku`, `x5u`, `x5c`) or critical extensions (`crit`), is refused. The set is refreshed **outside the request path** (a refresh that fails keeps the last verified set and the adapter reports it not ready, below); the staleness it may tolerate is `[FOUNDER VALUE]`, because no number exists in the SoT. Rotation has no public route (D3a). | `NOEMA_SESSION_PUBLIC_KEY_FILE`, `NOEMA_SESSION_KID` (one key today) |
| Algorithms | An allow-list of asymmetric algorithms. `none` and every symmetric algorithm are refused, and a key is only ever used with the algorithm it was registered for (no key confusion). | ES256 only |
| Clock and skew | Time comes from the clock the adapter was built with, never from the system (INV-21). Leeway on `iat` and `exp` is configuration (`session-limits.v1`, ruling A21), never a literal; it is below the maximum lifetime. | `NOEMA_SESSION_LIMITS_FILE` |
| Lifetime | A maximum lifetime (`exp - iat`) is enforced and does not exceed `session.CeilingLifetime` (ruling A1: 15 minutes). An IdP whose tokens cannot be bounded must not be mounted. | `session.CeilingLifetime` |
| Session binding | `AuthnRef` is `ses_` and a hash of stable session identifiers (key identifier, subject, issue time, or the IdP's session id), never the token and never a value that lets the token be rebuilt. It differs between principals and is the same each time the same token is shown. | `authnRef` |
| Assurance | **Not an output of the Authenticator.** `assurance` (`UNSPECIFIED`, `SESSION`, `STEP_UP`; CON-09, N3) is set only by the approval-evidence verification (TRU-15), so that a session token cannot claim a step-up. An IdP's step-up evidence (`auth_time`, `amr`) reaches Trust through the approval token of TRU-15, never as a field of the session. The operator console slice reads assurance from there. | `trust/` (TRU-15, open) |
| Replay | A token without an identifier (`jti`) works until it expires: a named residual risk (ruling A1, item 8), bounded by the lifetime. An adapter whose IdP gives an identifier may refuse a second presentation and declares it (`SingleUse`); the suite then checks the declaration. | no `jti` today |
| Errors and logs | No credential in an error text, a log line or a metric label. A log line says that a session was rejected and the correlation ID, nothing else. | `slog.Warn("session rejected", ...)` |
| Concurrency | Called from every request goroutine at once. No mutable state a request can change, or the state is guarded. | `Verifier` is immutable |
| I/O | Verification is local. An adapter that needs the network (opaque-token introspection) must honour the context's deadline and fail closed on any error or timeout; that variant is not approved by this note (see open questions). | none today |

## The conformance suite

`services/core/edge/authtest` is the suite. An adapter's test builds a `Harness` (the Authenticator on a clock it controls, and a function that mints a token of each case) and calls `authtest.Run`; it then assembles the public edge with a `Probe` and calls `authtest.RunEdge`. The suite refuses a harness that checks nothing.

| Case | What must happen |
|---|---|
| valid, valid for another principal | the principal named, usable by `ValidatePrincipal`; two principals never share a session reference |
| forged signature, tampered claims (a payload that names another principal under an old signature) | refused |
| expired, not yet valid | refused; after the clock passes the longest life, a token accepted earlier is refused |
| wrong audience, wrong issuer, wrong tenant | refused |
| `alg: none`, key confusion (a symmetric algorithm keyed with the public key's bytes), unknown key | refused |
| two roles, an unknown role, a lifetime over the maximum | refused |
| replay | a single-use Authenticator refuses the second presentation; any other gives the same principal both times |
| junk: empty, huge, binary, a valid token with anything added or removed | refused, never a panic |
| concurrency | the same answers from many goroutines (run with `-race`) |
| every refusal | one error (`ErrInvalid`), no principal with it, no token text in it |
| the edge (INV-12) | a valid session sent with 39 identity headers, 14 query members, cookies, a second credential in another header, and 8 bodies that name an identity reaches the handler as itself or not at all; no session is refused; every bad session gets the same answer |

A case a token format cannot express (an opaque token has no `alg`) may be declared not applicable, with a reason, for the format-specific cases only. The first implementation passes (`authtest/verifier_test.go`), and the suite is run against broken implementations that it must fail: one that accepts `alg: none`, one that ignores expiry, one that trusts an unsigned payload, one that returns a principal with an error, one that panics on an empty credential, one that puts the token in its error, and one that declares single use and accepts a replay.

## What was found by writing the suite

Go's base64 decoder skips carriage returns and line feeds, so a token with one added to its signature segment or at its end verified as the same token. The verifier now refuses any token that holds one (regression test `TestACarriageReturnOrNewlineInATokenIsRefused`). No HTTP request can carry one in a header, so the defect was not reachable through the edge; the interface is the seam where it would have been.

## Open questions (for the Architect and the Founder)

1. The staleness an adapter may tolerate for a key set it cannot refresh: `[FOUNDER VALUE]`.
2. Whether an adapter may call the IdP's introspection endpoint on the request path (a latency and availability dependency on the IdP; fail closed makes an IdP outage a Noema outage). This note assumes not.
3. The IdP group to role map is the enterprise's; where it is held (a pack, or the adapter's configuration) is not decided. Packs are data and carry no code, so it is not code.
4. Revocation of a session before expiry is not built (stated in `edge/events`).
