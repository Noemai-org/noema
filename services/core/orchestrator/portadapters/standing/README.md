# orchestrator/portadapters/standing

Date: 2026-12-23 · Status: built (TRU-24, draft), SYNTHETIC test data only

## What it is for

The production source of a principal's standing for the approval path (SoT v1.18 §39 approval invariants (b) and (d); REQ-TRU-017; INV-17; Architect ruling A1787, interim). `trust/confirm` asks a `StandingSource` whether an approver's or an initiator's authority is in force now and fails closed on every doubt. This package is that source.

## What is built

- `Real`: asks Noema's own suspensions first, then the enterprise's identity provider through an `Authority` (an `session.Authenticator` of the P6 seam that also answers `InForce`). **No adapter to an enterprise identity provider exists**, so no `Authority` is composed in production (`cmd/core/compose_standing.go`, `realStandingSource` returns nil).
- `Synthetic`: for tenants of the SYNTHETIC class only. Vouches for the principals the bench identity provider issued; Noema's suspensions apply. Label: `revocation not tested against a real source` (`SyntheticLabel`), recorded in `CONFIRMATION_RECEIVED` as `standing_source_label`.
- `Router`: picks the source by the tenant's class (`tenant_class`, migration 0083, read through `tenant_class_of_login()`, migration 0100). A real tenant with no real source and a synthetic tenant with no synthetic source are never shown in force; there is no fallback.
- `CheckStart`: the core refuses to start when a tenant that is not SYNTHETIC has ASSISTED or GOVERNED set and no real source is composed.
- `Suspender`: the one operator action inside Noema: suspend a principal at once (one operator, no second approver, the permission `principal.suspend`). The row (`principal_suspension`, migration 0100, insert-only) and the Record event are written in one transaction. `principal_suspend_t(principal)` takes the principal only: the suspending login is `session_user` and the time is `now()`, both the database's (TRU-25, A1836); the verified operator is named in the Record event. A principal id with a colon is suspended as itself: the key is two columns, never a joined string. **The Record event is not built**: no existing event kind carries it without a contract change (`status/TRU-24.md`, request for EL), so `Recorder` has no production implementation and the route that would call `Suspend` is not mounted.
- `Pg`: the database reads, through each tenant's Trust login.

## Requirements, tests

REQ-TRU-017, REQ-SEC-004, REQ-AUD-001; INV-17, INV-12, INV-03; A1787. `cd services/core && go test ./orchestrator/portadapters/standing/` (a real PostgreSQL starts by itself).

## Constraints

No default anywhere (AGENT-16). A source that panics, a typed nil and an empty identifier are refusals. Nothing is a Founder value here: the step-up policy, intervals and limits are not touched.
