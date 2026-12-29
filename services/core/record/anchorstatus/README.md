# services/core/record/anchorstatus

Date: 2026-12-24 · Status: built and tested library (REC-07 slice 4); no consumer is wired yet

## What this is for

One typed read for the console and for Trust's key-and-anchoring check (A1894, A2017): per tenant, the last anchor time, the last verification result and a state, CURRENT, STALE or UNKNOWN. It reads the stored verification results only. It holds no store credential, writes nothing and decides nothing about a write.

## Tasks and requirements

REC-07, SEC-16; REQ-AUD-007, REQ-AUD-005, REQ-SEC-004. SoT: INV-11, INV-12, A1894. Console metrics `health.record_verification` and `health.anchoring` (docs/design/console-metrics.md) have their stored source here.

## What it does

- `Reader{Source, Clock, Tolerance}.Read(ctx, tenant)` returns `Status{State, Reason, LastResult, LastAnchorAt, LastAnchorSeq, LastVerifiedAt, Voided}`. A time that is not known is nil (the console shows "No data"), never a zero time. `Voided` is how many findings the last run voided (migration 0239; the verifier keeps a voided finding as a marker): a count, or nil for "No data" when no result is stored or the source carries no count. It is never zero unless a stored zero says so, and it never changes the state (a voided finding is not a finding). `record-anchor status` prints it as `anchors_voided` (a number, or null).
- CURRENT needs: a stored result; the chain verified; the anchor check found anchors and none disagreed; a newest matching anchor; the verification and that anchor each no older than the tolerance (exactly the tolerance still counts); neither stamped after the reader's clock.
- No result, no tolerance (`Tolerance <= 0`), an unreadable chain or store, anchors not checked, a stamp from the future or a failed source: UNKNOWN. A malformed anchor (every finding of the result is a malformed object, A2240) is an ERROR: UNKNOWN, reason and last result `ANCHOR_MALFORMED`. A chain break, anchor findings that include a mismatch or a truncation, no anchor, or a result older than the tolerance: STALE. A source error returns UNKNOWN together with the error.
- `ToleranceFromEnv` reads `NOEMA_ANCHOR_CURRENCY_TOLERANCE_S`: required, whole seconds, no default.
- `PostureOf(status)` (A2240; design A2090) says what a status allows: only CURRENT allows acting alone; every other state, a malformed anchor included, stops acting alone and needs a confirmation for every consequential write; reads go on in every state. It is a pure function; Trust's key-and-anchoring check (SEC-24) and the console are its consumers, and neither is on `main` yet.
- `PGSource{DB}` reads the newest row (by insertion order) of `record_verification_result` through a login that holds SELECT on it: the verification login (every tenant) or a tenant's trust login (own rows only, by row security).

## What is not done

- The tolerance is a duration. docs/design/managed-key-service.md describes it as "the anchor interval times a Founder-set tolerance"; the Founder sets the value either way, and this package holds none.
- No consumer calls it yet: the `console_read` login's SELECT grant on the table belongs to UI-08, and Trust's `CheckGoverned` wiring to SEC-24.

## How to run its tests

`cd services/core && go test -race -count=1 ./record/anchorstatus`. The PG test needs the sandbox PostgreSQL (started by `internal/testpg`).
