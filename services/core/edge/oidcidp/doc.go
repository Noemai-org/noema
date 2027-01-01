// Package oidcidp is the adapter to an enterprise's own identity provider (TRU-RELEASE-2b; A2029, A2022, A1812; REQ-SEC-001, REQ-API-004, REQ-TRU-017 (b) and (d); INV-12, INV-16, INV-17; SoT v1.18 §39
// approval invariants; docs/security/authenticator-contract.md). It is one type, Authority, that is both of the things the core asks of a provider:
//
//   - a session.Authenticator: the bearer token a person presents is a JWT of the provider, verified here against the provider's published public keys, the one configured issuer and audience, the one
//     configured algorithm (ES256 or RS256, A2022: never both, never another, and the header never chooses the check), the clock the adapter was given and a lifetime that does not exceed
//     session.CeilingLifetime. The tenant and the one role come from the token's claims through a Mapping, the provider-specific part (A1812: an enterprise's provider is a connector-like piece, so what
//     is specific to it is behind an interface and the one generic implementation, GroupMapping, names no provider); a person in no role, or in two, is refused. The keys are loaded outside the request
//     path (LoadKeys) and verification is local: no request waits on the provider for who someone is.
//   - a standing.Authority: InForce asks the provider's directory, through a Directory (the second provider-specific part, with one generic implementation over HTTP), whether a person is in force NOW,
//     with the adapter's own service credential and never the person's session. It is asked at the approval and again at the grant. A person who is no longer active is refused; a provider that cannot
//     answer (an error, a fault status, silence past AnswerTimeout, junk, an answer about another person or tenant, a redirect) refuses, never "in force" (INV-16, INV-17).
//
// A positive answer may be reused for at most MaxAnswerAge on the adapter's clock, and for no longer: the enterprise sets the bound, nothing here defaults it, and 0 asks the provider every time. A "not in
// force" answer is never reused, and a clock that moves backwards never makes an answer young. The adapter holds no key of its own, no secret and no person's data beyond the answers it may reuse, and it names no
// provider, vendor or product (INV-14). It is mounted only when every one of its settings is given (cmd/core: NOEMA_IDP_*); with none of them, a real tenant has no real standing source and is never
// raised to ASSISTED or GOVERNED (A1787).
package oidcidp
