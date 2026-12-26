# REC-07 / REC-08 · proof by a run (G3)

# Session 2026-12-26 · REC-07, REC-08 · BO1: the Record proof run (A2292)

## Audit (AGENTS 3a), at origin/main
| G3 item ("writers authenticated per event; heads anchored", REQ-AUD-006, REQ-AUD-007) | What `main` satisfies | Missing |
|---|---|---|
| REC-08 forgery and rotation | `record/chain/signed_events_test.go`, `forgery_test.go`, `record/verify/signatures_test.go` (REC-08 status: Done) | a run that records them as one proof |
| REC-07 anchors | `record/anchor/checker_test.go`, `record/verify/anchors_test.go`, `cmd/record-anchor`; PRs #1881, #1882 open (malformed and correction anchors) | a run record; a real store (SEC-16: unknown, not pass) |
Overlap (3b): #1881/#1882 touch `record/anchor*`; this PR touches only `tools/ci/`, one workflow and a status file.

## Session summary
- What changed: `tools/ci/record_proof.py` (+ test), `.github/workflows/g3-record-proof.yml` (dispatch only).
- Why: G3 evidence "anchor verification"; a skipped or absent test is missing, never proof.
- Not claimed: a real-store anchor (UNKNOWN, SEC-16); a run link (not yet dispatched).
- Tests: red `8b4180866`. Tier 1 paths (`.github/`, `tools/ci/`): SR reads.

## Pre-work for the next agent
- Exact next step: dispatch the workflow; the Founder restores the `ANCHOR_*` values, then run `anchor-aws.yml` for the real-store half.
