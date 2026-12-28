# Status · REC-07 · external anchoring of chain heads (Core Engineer 2)

Updated 2026-12-02. All data is SYNTHETIC. State: slice 1 in review (the anchor package). Wording: tamper-evident.

# Session 2026-12-02 21:00 WAT · REC-07

## Session summary
- What changed (https://github.com/Noemai-org/noema/pull/1153): new package `services/core/record/anchor` (publisher, S3 put-only writer and read-only reader with a stdlib SigV4 client, checker) and its tests.
- Why: A830 (REC-07 assigned to C2, due Mon 7 Dec); REQ-AUD-007 (D19).
- Risks, and how they are contained: see the PR body (the store credential is put-only; a missed anchor is never reported as anchored; the endpoint is derived from the region).
- Tests added (REQ-AUD-007, INV-11, INV-21): `document_test.go`, `s3_test.go`, `publisher_test.go`, `checker_test.go`, and `aws_integration_test.go` (runs only in the `anchor-store` Environment).
- Regression cases added: none (no defect).
- Debt entries: none yet. Conflicts raised: none. [OPEN] entry for the schedule and retry values: proposed in the PR body (AGENT-02).

## Pre-work for the next agent
- Exact next step: slice 2, the verifier integration (an `Anchors` check in `record/verify`, a `chain.ReadTenantChain` export, the offline-rewrite test on a test database); slice 3, the command that runs the publisher (EL's composition).
- Open questions (owner): schedule and retry values (Founder data, AGENT-16); who runs the AWS integration test in CI (IL: `.github/workflows/anchor-aws.yml`).
- Files to read first: `services/core/record/anchor/doc.go`, `docs/security/sec-14-anchor-store-evaluation.md` §10.
- Do not touch: `deploy/spike/anchor-store/` (spike, not adopted).
