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

# Session 2026-12-18 17:30 WAT · REC-12 (C2, A1477: audit, then the anchor check)

## Audit (A1477 §1) against `done_when`, main `ae9161e2a`

`done_when`: "The bundle exporter and the offline verifier (chain, signatures, tamper tests) (A830): an auditor verifies a bundle offline from the public keys alone and a tampered bundle fails; the anchor check is added when REC-07 merges and must land before the code freeze".

| `done_when` item | What main already satisfies | What was missing | Built here |
|---|---|---|---|
| The bundle exporter | noema#1178: `record/bundle/export.go:Export` (one read-only REPEATABLE READ snapshot, refuses a chain that does not verify); real-database tests `export_test.go` (6) | nothing | – |
| The offline verifier: chain, signatures | `record/bundle/verify.go:Verify` (`chain.VerifyRows`, Ed25519 over the record-event tag, revoked-key rule, head check); `bundle_test.go` (42 cases); import-ban test | nothing | – |
| An auditor verifies offline from the public keys alone; a tampered bundle fails | `TestACleanBundleVerifiesFromPublicKeysAlone`, `TestEveryTamperingIsAFindingAtTheEvent` (15 cases), `TestASubstitutedKeySetFailsTheSignatures`, `TestABundleCannotCarryItsOwnKeys` | nothing | – |
| The anchor check, "added when REC-07 merges" | REC-07 slice 1 is on main: `record/anchor` (`Document`, `ParseDocument`, `Checker`, `S3` read path; noema#1153, `status/REC-07-anchor.md`). `Verify` returned `Anchors: NOT_CHECKED`; `TestACutChainWithItsHeadRewrittenVerifiesUntilTheAnchorCheck` documented the gap | **the anchor check** | `anchors.go`: `VerifyAnchored`, `ExportAnchors`, the `noema/record-anchors/v1` set; `anchors_test.go` |

Overlap with #1516 (`git diff origin/main...origin/integ/gw1`): none of `record/bundle/**`, `record/anchor/**`, `status/REC-12.md` is in the integ/gw1 diff. Cut from `origin/main`; not stacked. `record/chain/*` is in the diff and is **read, not edited**.

## Session summary
- What changed (PR links): `services/core/record/bundle/anchors.go` (new), `anchors_test.go` (new), `verify.go` (Verify split into `verifyChain` + `Verify`, no behaviour change), `format.go` (`Result.AnchorCount`), `bundle_test.go` (the import-ban test also covers `anchors.go`: stricter, nothing weakened), `README.md`, this file. PR: see the PR body.
- Why: the anchor check of N8 (A830): a chain rewritten and re-hashed in Postgres verifies as a bundle; an anchor outside Postgres is what makes it detectable (REQ-AUD-007, INV-11).
- Design choice (AGENT-02, smallest safe default): the anchors are a **third input**, `noema/record-anchors/v1`, taken by the auditor from the write-once store with the read-only credential, not a member of the bundle. A member of the bundle would come from the same server and the same database as the chain it is meant to check. The earlier README said "the format will gain an `anchors` member"; that wording is replaced. If the Architect wants the member form, `VerifyAnchored` stays and `Export` embeds the set; nothing here prevents it. Invalidating evidence: a requirement that the auditor gets one file.
- The check is `anchor.Checker` (REC-07's own) over an in-memory view of the set, so the live and offline verifiers cannot disagree on what a mismatch is. Findings `ANCHOR_MISMATCH`, `ANCHOR_TRUNCATED`, `ANCHOR_MALFORMED` keep REC-07's words; a set that is not the format or not the bundle's tenant is `ANCHORS`. A chain finding is returned before any anchor is read.
- Result words: `CHECKED` (with `AnchorCount`), `NONE` (a set with no anchor compared nothing), `NOT_CHECKED` (`Verify`, no set passed). An empty set is never `CHECKED`.
- Risks, and how they are contained: read-only and offline; no new dependency, migration, contract, threshold or limit; the verifier's own files import no database, network or file API (the existing test now names `anchors.go` too). `record/anchor` links `net/http` through `s3.go` into any binary that imports `bundle`: noted, no command exists yet (EL decides the composition).
- Tests added (REQ-AUD-007, REQ-AUD-001; INV-11, INV-21): 14 top-level tests with subtests in `anchors_test.go`.
- Regression cases added: the cut-chain case (`TestACutChainWithItsHeadRewrittenFailsTheAnchorCheck`) and the malformed-document table (7).
- Debt entries: none opened; see "Not done".
- Conflicts raised: none.

## Adversarial QA (A1477 §4)
- (a) Hand mutants of `anchors.go`: 15 run, 15 killed by test assertions (script: scratchpad `mut_rec12.py`): check skipped; wrong finding reported; set tenant not compared; listing hides keys by prefix; empty set reported CHECKED; chain finding ignored; detail leaks the key; count not set; list error swallowed; export unsorted; export ignores the tenant prefix; read error swallowed; null anchors accepted; unknown member accepted; export deadline not required.
- (b) Boundary and fault cases: empty chain against a longer anchor (TRUNCATED), an anchor listed twice, anchor of event 1, 500 anchors, another version ID of the same key, another tenant's key or document, sequence 0, non-canonical bytes, null and unknown members, data after the document, unreadable store on list and on read (error, no document), no deadline, bad tenant, nil reader, 16 goroutines on one input under `-race`.
- (c) Try-to-break: a rewritten chain with a matching head (the cut chain) is caught only with the anchors, and the `Verify`-alone test still says so; an attacker who holds the database but not the store cannot make `VerifyAnchored` say CHECKED; an empty anchor set cannot be read as a check; a replayed old anchor still matches a grown chain, so a replay cannot raise a false finding. Clock skew: no clock is read (the document's `anchored_at` is not compared).
- (d) `git diff --stat` shows only `services/core/record/bundle/**` and `status/REC-12.md`.
- (e) gitleaks (range `origin/main..HEAD`): no leaks. (f) CI at the head and (g) `check_pr_trace.py`: in the PR.

## Not done
- No command calls `ExportAnchors` or `VerifyAnchored`, and none publishes anchors (REC-07 slice 2, SEC-16; a Founder restores the six `ANCHOR_*` values). Until they run, a real tenant has no anchor and gets `NONE`.
- No size limit on the anchor set: a limit is a decision (AGENT-16), not made here.
- `record/verify` (the nightly job) does not call the checker (REC-07 slice 2, EL).
- Whether a bundle with an `UNTRUSTED_KEY` finding may be exported: still a Founder question.

## Pre-work for the next agent
- Exact next step: a composition command (EL) that reads the store with the verifier credential, calls `bundle.ExportAnchors` beside `bundle.Export`, and an auditor's `VerifyAnchored` wrapper.
- Open questions (owner): third input or bundle member (Architect).
- Files to read first: `record/bundle/anchors.go`, `record/anchor/checker.go`.
- Do not touch: `record/chain` (#1516's diff), `record/anchor` (REC-07).

# Session 2026-12-24 WAT · REC-12 (evidence stream): the review conditions of noema#1540

| condition or `done_when` item | state | evidence |
|---|---|---|
| Callers test `Result.Anchors == CHECKED`, not only `err` | done | `record/bundle/README.md`, "What a caller must check"; the comment of `VerifyAnchored`; the behaviour: `TestAnEmptyAnchorSetIsNotAnAnchorCheck`, `TestVerifyAloneStillSaysNotChecked` |
| `bundle` links `net/http` through `record/anchor/s3.go`; the offline test reads direct imports only | stated in the README | `TestTheOfflineVerifierImportsNoDatabaseNetworkOrFileAccess` is unchanged |
| An anchor does not cover what follows it | stated in the README | - |
| Offline from the public keys alone; a tampered bundle fails | shown | `TestACleanBundleVerifiesFromPublicKeysAlone`, `TestAnExportedBundleVerifiesOffline` (PostgreSQL), `TestEveryTamperingIsAFindingAtTheEvent`, `TestAnExportAlteredAfterwardsFails` (PostgreSQL) |
| The anchor check | shown | `TestACutChainWithItsHeadRewrittenFailsTheAnchorCheck`, `TestAnAnchorOfAnotherHeadIsAMismatch`, `TestExportAnchorsRoundTripsAndKeepsToTheTenant` |

- What changed: words only (a README section and one comment). No behaviour, so no new test and no red commit. Overlaps: no other open branch edits `record/bundle`.
- Risks: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a command that publishes anchors and one that runs the auditor's export and check. Until then a real tenant has no anchor and the result is `NONE`.
- Open questions (owner): whether a bundle with an `UNTRUSTED_KEY` finding may be exported (Founders); a size limit of the anchor set (Architect).
- Do not touch: `record/chain`, `record/anchor`.

# Session 2026-12-25 15:02 WAT · REC-12 · G2 · EL's findings on noema#1540

## Session summary
- What changed (noema#1830): two different anchor documents for one version are refused (`86e8da5a1`, `748d63597`).
- Why: EL's adversarial review of 25 Dec 2026.
- Tests: each red was its own commit, seen failing first, locally. Hand mutants were caught.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: the green commit above.
