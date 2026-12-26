# adapters/synthetic_tushe/targets

Date: 2026-12-26 · Status: built and tested; moved from `evidence/caseread` (EVD-07 slice 4)

Outcome's read-only view of the case system (A1047, A1052). `Cases` and `Attachments` implement `verifier.TargetReader`, so the verifier reads generic records and never learns what a case is (INV-14).

It is a package of its own, and `synthetic_tushe` never imports it: Execution imports `synthetic_tushe` and may not reach Outcome (BD-05).

- Implements: REQ-VER-001, REQ-EXE-003. INV-04, INV-12, INV-14, INV-19, AGENT-13.
- `Cases` finds only: it has no write, no read of one case and no retry. A query is passed as asked, with no page size of its own. A failed read is a `*verifier.ReadError` of kind UNAVAILABLE, MALFORMED or REFUSED, never an empty complete page.
- `Attachments` reads the evidence a case holds (A1316). `payload_hash` is the hash of the payload that arrived, never the target's own claim, and the payload text never leaves the reader. The case is read first: one of another tenant, or that names no principal, is refused, and one of another principal gives no records on a read by subject.
- A case holds two keys, the one it was created under and the one of its latest route. A read by key returns the record under the asked key. A read by subject carries the receipt's key as a hint, never as a filter. Example: a case created and then routed is found once under each key.
- Tests: `cd services/core && go test ./adapters/synthetic_tushe/targets`. The real-target fault tests are in `adapters/outcome_e2e/follow_up_verification_test.go`.
