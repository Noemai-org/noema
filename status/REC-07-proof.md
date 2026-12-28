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

# Session 2026-12-26 · REC-07 / REC-08 proof · BO1: SR2's NOT READY on noema#1915 and A2323

## Session summary
- What changed (PR noema#1915): `tools/ci/record_proof.py` (worst result of a test and its subtests wins; verdict PASS / FAIL / NOT_EVALUATED; commit, run id, database version and time are required; `open_items` and `g3_item: OPEN`), `tools/ci/record_proof_faults.py` (ten planted faults against the real Record path, an apply and a judge), `.github/workflows/g3-record-proof.yml` (runs on a Record-path change and by hand; one matrix leg per fault), `tools/ci/test_record_proof.py` (19 tests).
- Why: SR2 findings 1, 2, 4, 5 on #1915; finding 3 was closed by `ae323556b`; A2323 (every check proves it can fail; "refused as malformed" never counts).
- Red commit: `acc812a84` (14 of 19 tests fail on behaviour). Green: the commit after it.

| SR2 finding | Fix | Evidence |
|---|---|---|
| 1 record says PASS for a failed test | `parse` keeps the worst of the test and every `Test/sub` line | `WorstResultWins` (4 tests); a failure beats a skip beats a pass in any line order |
| 2 three mutants left nine green | six more tests required: tail drop, chain break, publisher, `cmd/record-anchor` end to end, the positive control, the store's read/write split | `TheRequiredListCoversWhatSR2Named`; a guard that every required name exists as `func Name(` in the Go tree |
| 3 safeguards.yml | done in `ae323556b` | `test_safeguards_wires_every_ci_test.py` passes |
| 4 anchoring not met by the product | named open in the record JSON and here; `g3_item: OPEN`; nothing is ticked from this run | `TheRecordSaysWhatIsStillOpen` |
| 5 no provenance | `--commit --run-id --database-version --recorded-at` are required; a run without them is bad input (exit 2), no record written | `TheRecordIsTiedToWhatWasTested` |

## A2323: the proof can fail (nine planted faults; one NOT PROVED)
`forged_signed_document_may_carry_sig_and_hash`, `forged_database_signature_check_off`, `forged_go_signature_check_off`, `tail_drop_head_unchecked`, `missing_head_row_is_not_a_break`, `chain_break_ignored`, `truncation_finding_removed`, `anchor_comparison_off`, `publisher_anchors_nothing`. Each is one exact text change applied to the CI checkout, never committed; a fault whose text moved is an error. A matrix leg passes only when a test the fault targets goes red; a run that did not build or ran nothing is NOT_EVALUATED (exit 3), never a catch. All ten build with the fault in (`go vet`; three needed a fix after the first try). Locally verified red then green: `publisher_anchors_nothing` (needs no database). The other nine need the pinned database and have their first run in CI; a fault no test catches shows as a red leg, which is the finding.
- Literal red and green on the real proof leg: a file `.plant/record-proof` plants its fault in the `none` leg; the commit that adds it is the red run, the commit that removes it the green run. Links are in the PR body.

## Pre-work for the next agent
- Exact next step: read the matrix legs; any leg red because a planted fault was NOT caught names a test that needs strengthening (record/verify or record/anchor), which is core test code for the REC-07 owner (C2).
- Open (REC-07 owner C2, Founder): run-boundary anchoring in the product, a running publisher in `deploy/`, SEC-16 values. The G3 item is not ticked.
- Do not touch: the real store, `anchor-aws.yml`.

## Finding from the first CI run (2026-12-27, run 52027241269, head cb1e52487)
`wrong_writer_identity_accepted` (record/verify/signatures.go, `case *identity != writtenBy:` made false) left every required test green: the case `another identity's key named` swaps in a key whose signature cannot verify, so the next case breaks the event anyway and the identity check never decides. It is moved to `UNPROVED` in `tools/ci/record_proof_faults.py`, removed from the workflow matrix, and listed in `open_items` as NOT PROVED. Closing it needs a test in `services/core/record/verify` (core Record test code, C2's) that signs an event with another emitter's real private key. Until then this PR proves nine faults, not ten, and does not claim that the writer identity is checked independently of the signature.

# Session 2026-12-28 · REC-07 / REC-08 proof · BO1: review sweep on noema#1915

## Findings table (SR2 READY WITH CONDITIONS 27 Dec; SR counting read; Codex x2)
| Reviewer | Finding | State |
|---|---|---|
| SR2 new 1 | PR body first paragraph and Status stale (ten faults, head `cb1e52487`) | fixed in the PR body: nine proved, one NOT PROVED, current head |
| SR2 new 2 | the FAIL path never ran on a real failing Go log | red: `.plant/record-proof` = `anchor_comparison_off` in commit `000c91e22` (run 52311564507, `proof (none)` job 161783197685; queued when written, result below once read); green = marker removal commit |
| SR2 new 3 | on a PR `GITHUB_SHA` is the merge commit, not the PR head | fixed: record carries `commit` = PR head (`PROOF_COMMIT`) and `tested_tree` = `GITHUB_SHA`; red `c767212a5` (test), green `34d4e7032` |
| SR2 new 4 | merge order: #1915 and #1913 both edit `safeguards.yml` | main merged here (auto-merge, no conflict); merge #1913 first |
| SR2 blocking-for-G3-tick | run-boundary anchoring, running publisher in `deploy/`, SEC-16, writer-identity test (10th fault `wrong_writer_identity_accepted`) | OPEN, owners C2 / REC-07 owner / Founder; the 10th fault is C2's test, posted at https://github.com/Noemai-org/noema/pull/1915#issuecomment-8122936450, not built here |
| SR | counting read NOT READY: Draft | stands |
| Codex x2 | label as verifier-path proof only; anchoring in a live product, rotation/retention and a green protected dispatch are separate | stated in the record (`open_items`, `g3_item: OPEN`) |
| Guard (main) | `test_nothing_that_runs_names_the_retired_case_system` | clean after merging main (`tools.ci.test_ledger_stack` 17 OK) |
