# record/disclosure/dbexport

Date: 2026-12-09 · Task: REC-15 (N12; REQ-AUD-004; INV-21, INV-11, INV-12, AGENT-13; rulings A20, A1025) · Owner: EL, C2 pushed this slice · Status: draft, PR noema#1167. Values and fixtures are SYNTHETIC.

## What it does

`Range(ctx, db, Session{TenantID}, from, to)` reads the session tenant's Record from the database and returns the incident disclosure document (`noema/record-disclosure/v1`, see `../README.md`) for events `from` to `to`, with its JSON. A library function: no route, no event, no write.

## How

1. Refuses a missing or malformed session tenant, a nil connection and a context without a deadline before touching the Record.
2. One read-only REPEATABLE READ transaction; `chain.ReadChain` (`record_read_chain_t()`, no argument): the tenant is the login's (ruling A20, INV-12). The first event's tenant must be the session's.
3. `chain.VerifyRows` over the whole chain from genesis, before any cut (A1025, INV-11).
4. `disclosure.SelectRange` (exactly `to-from+1` events), `disclosure.Disclose` (the allowlist), then `disclosure.Verify` over the bytes.

## Not done

- The signed attestation (no contract), event signatures (not returned by the read path), the `DISCLOSURE_BUNDLE_EXPORTED` event (not in `record-event`), who may request it (OD-P-159).

## Tests

`go test ./record/disclosure/dbexport/`: `export_test.go` runs without a database (a fake transaction serves a real hashed chain); `db_test.go` needs PostgreSQL with pgsodium and runs in CI.
