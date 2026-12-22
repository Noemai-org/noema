# Session 2026-12-05 06:40 WAT · REC-12

## Session summary
- What changed (PR noema#1178): new package `services/core/record/bundle` (`format.go`, `verify.go`, `export.go`, `doc.go`, `README.md`): `Export` reads one tenant's chain, head and keys and refuses a chain that does not verify; `Verify` checks a bundle against a separately published key set offline (chain, signatures, key state, head).
- Why: N8 (A830, OD-P-155): an auditor verifies a Record bundle without trusting our servers.
- Risks, and how they are contained: read-only; no migration, no contract change, no dependency; the verifier's own files import no database, network or file API (a test fails otherwise); the anchor check is NOT made and the result says so.
- Tests added (REQ-AUD-007, REQ-AUD-001, REQ-AUD-006; INV-11, INV-21): `bundle_test.go` (42 passing cases, in memory), `export_test.go` (six real-database tests, run in CI: pgsodium is not available here). Hand mutants: 12 run, 12 killed.
- Regression cases added: the tampering table (15 cases) and the malformed-input table (11).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when REC-07 merges, add the `anchors` member to the bundle and the anchor check to `Verify`, and replace `AnchorsNotChecked` with the real result; the test `TestACutChainWithItsHeadRewrittenVerifiesUntilTheAnchorCheck` must then fail and be rewritten to expect a finding.
- Open questions (Founders): whether a bundle with an `UNTRUSTED_KEY` finding may be exported for review; a command-line wrapper.
- Files to read first: `services/core/record/bundle/README.md`, `record/verify/signatures.go`.
- Do not touch: `chain.VerifyRows` (shared with the nightly job).
