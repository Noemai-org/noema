// Package standing is the production source of a principal's standing (TRU-24, A1787; REQ-TRU-017 (b), (d), REQ-SEC-004; INV-17, INV-12, INV-03; SoT v1.18 §39 approval invariants (b) and (d)).
//
// trust/confirm asks a StandingSource whether a principal's authority is in force now, and fails closed: no source, a failed read, a slow read and any value but ACTIVE are a refusal. This package is
// that source, in three parts:
//
//   - Real: the enterprise's identity provider says whether the principal is in force (an Authority: an Authenticator of the session seam, P6, that also answers this one question), and Noema's own
//     suspensions are asked first, so a principal an operator suspended is never shown in force, whatever the provider says. No adapter to an enterprise provider is built (docs/security/authenticator-contract.md),
//     so no Authority exists in production yet and Real is not composed there: a real tenant in ASSISTED or GOVERNED then stops the core from starting (CheckStart).
//   - Synthetic: for a tenant of the SYNTHETIC class only (the bench and synthetic tenants), the bench identity provider vouches for the principals it issued and Noema's suspensions apply. It labels itself:
//     revocation is not tested against a real source (SyntheticLabel).
//   - Router: picks the source by the tenant's class, read from the database, and never falls back: a real tenant with no real source and a synthetic tenant with no synthetic source are not shown in force.
//
// Suspender is the one operator action inside Noema: suspend a principal at once (one operator, no second approver, one Record event written in the same transaction). Pg reads the database through the
// Trust login of each tenant (migration 0214). Nothing here holds a list, a default or a clock of its own.
package standing
