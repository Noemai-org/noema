# REC-19 · the reconstruction view serves the contract payloads (A1110, A1114, [REC], OD-P-184)

State: In progress (written by a sub-agent of C2; unreviewed work until C2 verifies it and the pull request is read).

# Session 2026-12-10 19:30 WAT · REC-19

## Session summary
- What changed (PR link: none yet, C2 opens it; stacked on noema#1484, record-event.v4 minor 4.4): `GET /v1/reconstructions/{correlation_id}` serves, to the audit principal only (principal kind `auditor`, role `audit`), a `payloads` member: the contract-defined payload of each event that has one in `record-event.v4.json` (20 event types), in chain order, each entry citing its event. A new contract, `reconstruction.v4.json` (v3 is digest-pinned and unchanged), carries it. The core builds each payload member by member from an allow-list (`record/reconstruct/payload_allow.go`) that restates the contract's definitions and is tested against the schema in both directions; the stored JSON is never returned. A stored member the contract does not list is not served; a listed member of the wrong shape (type, pattern, enum, bounds, items, nested document, a digit run over four that is not a typed value) is dropped, never masked; a payload whose required member is lost is left out whole; both are counted in a `RECONSTRUCTION_PAYLOAD_DROPPED` log line without a value. Every served read writes its `RECORD_ACCESSED` line first (`AccessSink`, `LogSink` over the process logger) and nothing is served when the write fails (503 `DEPENDENCY_UNAVAILABLE`). The tenant is the session's; the payload hash is checked with the chain (409 on a mismatch).
- Why: A1110 (the view serves only contract-defined members, built by allow-list, masked by construction, audit principal only, each read logged, nothing served if the log write fails) and A1114.
- Risks, and how they are contained: Tier 1 (record, contracts). Payloads are the only new output; they are absent for every other reader and when no event has one, so the v3 UI parsers keep parsing every body they get today. A logger whose level is above Info now makes a served read a 503 (the line is not written): the process logger's level is a deployment setting to check. The access line's keys and its count are unchanged (the G1 gate); the drop line has another message. No migration, no threshold, no dependency.
- Tests added (REQ-AUD-003, REQ-AUD-004, REQ-SEC-003, REQ-SEC-004, REQ-VER-007; INV-12, INV-14; AGENT-13, AGENT-15): `record/reconstruct/payload_allow_test.go`, `payload_build_test.go`, `payload_handler_test.go`, `cmd/core/wire_reconstruction_payloads_test.go`, `tools/contracts/test_rec19_reconstruction_v4.py`, fixtures `contracts/fixtures/{valid,invalid}/reconstruction.v4`, `record/reconstruct/testdata/payloads_served.json`.
- Regression cases added: the same, committed red first.
- Debt entries: none.
- Conflicts raised: none. Decisions for C2 are in the report (required member lost: omit the whole payload; the allow-list is a restatement kept equal by a test; the three follow-ups outside the allowlist).

## Pre-work for the next agent
- Exact next step: the UI parsers of `reconstruction.v3` (`ui/src/contract_types`, `tools/codegen/ts.json`) and `benchmark/runner/reconstruction.py` read `reconstruction.v4` when the audit view and the benchmark show payloads (other owners). When the chain writer writes record-event 4.x (REC-16, noema#1476), the v4-only event types appear in a served chain; the allow-list already serves them (tested in memory).
- Open questions (owner): OD-P-184 (the members, the id prefixes; the Steward and the Architect); whether a payload that loses a required member should be served short under a relaxed definition instead of omitted (Architect); the level of the process logger (EL).
- Files to read first: `services/core/record/reconstruct/payload.go`, `payload_allow.go`, `sink.go`, `contracts/schemas/reconstruction.v4.json`, `contracts/README.md` (the reconstruction.v4 section).
- Do not touch: `reconstruction.v3.json` (digest-pinned); the definitions of record-event.v4 4.0 to 4.4.

# Session 2026-12-10 22:40 WAT · REC-19

## Session summary
- What changed (PR link: none yet, C2 opens it; stacked on noema#1484): the branch merged `feat/REC-18-payloads-v44` (contract round 3: A1130, A1133, A1134, A1139, A1136) and the allow-list follows it again. `payload_allow.go` serves `GRANT_EXPIRED` as a release reason, `evidence_hash` of `POST_REMEDY_WATCH_CLOSED`, and `REVALIDATION_FAILED` (reason as an `errors.v4` code, optional policy version). `payload.go` replaces the `forbid` rule by `conditional`: when the result is `LATE_SUCCESS` the incident and the evidence hash are required, otherwise both are refused. `reconstruction.v4.json` binds `REVALIDATION_FAILED` to `RevalidationFailedPayload`; the golden `testdata/payloads_served.json` is regenerated and now has 21 entries.
- Why: A1133 (late success with the verifier's evidence hash), A1130 (third release trigger), A1139 (the tier refusal reason is a contract-defined member the view serves).
- Risks, and how they are contained: Tier 1 (record, contracts). A writer that still stores a 3.0 `REVALIDATION_FAILED` with `detail` and a reason that is not an `errors.v4` code is served with its payload left out whole, counted without a value, never served short (the Execution writer moves in its own task; `writer_versions_test.go` of REC-18 lists it).
- Tests added (REQ-AUD-003, REQ-AUD-004; INV-12, INV-14; AGENT-15): `TestTheAllowListEqualsTheContractDefinitionsOfEveryEventType` (now reads the if/then/else), `TestAWatchThatClosedWith...`, `TestAnExposureReleasedForAnExpiredGrantIsServed`, `TestARevalidationFailedServesItsReasonAsACodeOfErrorsV4`, the golden and counts tests; `test_rec19_reconstruction_v4.py` (binding, entry test, README needles); fixtures `revalidation_failed_*` in `{valid,invalid}/reconstruction.v4`.
- Regression cases added: the same, committed red first (two red commits).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: Execution writes `REVALIDATION_FAILED` as 4.4 with an `errors.v4` reason (EXE owner); the E7 changed-fact case has no `errors.v4` code (Architect).
- Open questions (owner): OD-P-184 (the Steward and the Architect).
- Files to read first: `services/core/record/reconstruct/payload.go`, `payload_allow.go`, `contracts/schemas/reconstruction.v4.json`.
- Do not touch: `reconstruction.v3.json` (digest-pinned); the definitions of record-event.v4 4.0 to 4.4.

# Session 2026-12-11 15:30 WAT · REC-19 (round 4: minor 4.5, A1154, A1182)

## Session summary
- What changed (PR link: noema#1489): the branch merged `feat/REC-20-reason-on-refusals` (noema#1503, minor 4.5). The allow-list serves `capability_id` on REVALIDATION_FAILED (required), the new GRANT_VOIDED entry (`GrantVoidedPayload`) and the release reason GRANT_VOIDED; `reconstruction.v4.json` binds GRANT_VOIDED to its definition (edited in place, the file is unmerged); golden file, fixtures, the two count assertions (21 to 22 served types) and the schema-constant helper of the test are updated.
- Why: A1182 (4.5 carries the reason and the capability; #1489 serves the members).
- Risks, and how they are contained: Tier 1 (record, contracts). Nothing is served that the contract does not list; the allow-list test reads the schema.
- Tests added (REQ-AUD-003, REQ-AUD-004; INV-12, INV-14; AGENT-15): `TestAGrantVoidedIsServedWithTheRefusalAndTheCapabilityWhenItHasThem` and the extended allow-list, golden and python tests, committed red first (`0306d4c28`).
- Regression cases added: the same.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none for this task beyond review; merge order is noema#1503 before this pull request.
- Open questions (owner): the `errors.v4` code for a changed fact at E7 is recorded as EVIDENCE_STALE (Architect).
- Files to read first: `services/core/record/reconstruct/payload_allow.go`, `contracts/README.md` (4.5).
- Do not touch: the definitions of record-event.v4 4.0 to 4.4.

# Session 2026-12-11 17:30 WAT · REC-19 (A1193, A1192)

## Session summary
- What changed (PR: noema#1489): merged #1503's new head (capability_id optional, `changed_fact`, `predicate_result`). The allow-list serves `changed_fact` (pattern and a 64-character maximum, new `maxLen` on a shape) and `predicate_result` (the `Verdict` enum); `capability_id` of REVALIDATION_FAILED is no longer required, so an event from before 4.5 is served whole. A fixture of a pre-4.5 payload entry is valid.
- Why: A1193(a) ("reconstruction accepts pre-4.5 events without it"), A1193(c), A1192.
- Risks, and how they are contained: serving paths (Tier 1). A value that is not a fact kind's name is dropped by the pattern and the guard of A184, never masked.
- Tests added (REQ-AUD-001; INV-14, AGENT-13): `TestAChangedFactIsServedAsAKindNameAndNeverAsAValue`, `TestAFindingServesItsPredicateResultWhenItIsAVerdictAndIsServedWholeWithoutOne`, `TestARevalidationFailedServesItsReasonAsACodeOfErrorsV4` (edited: a failure with no capability is now served), `test_rec19_reconstruction_v4.py`.
- Regression cases added: red commit before the green (local failures in its message).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none beyond review.
- Do not touch: `payload_allow.go` members other than `changed_fact`, `predicate_result`, `capability_id` (optional).

# Session 2026-12-11 20:20 WAT · REC-19 (noema#1503 merged: retarget to main)
## Session summary
- What changed (PR: noema#1489): the pull request is retargeted to `main` (noema#1503 merged); `main` merged in, no conflict. The blocking neutrality ratchet of PCK-07 (A1051) failed the branch on nine industry words that `TestTheAllowListNamesNoIndustryAndEveryStringIsCheckedByPattern` carried as a literal list. The test now reads its vocabulary from the guard's own configuration (`tools/ci/neutrality_guard.json`, `terms` and `other_industry_terms`) at run time, so the file names no industry word and the allow-list is held to the whole list the repository is held to (a superset of the old nine). No exemption added, no baseline raised.
- Why: the guard counts words in test files too, and a new file starts at a count of 0.
- Risks, and how they are contained: the test now depends on the path `../../../../tools/ci/neutrality_guard.json` (as other tests depend on `contracts/` and `packs/`); a missing file or a vocabulary of fewer than ten words fails the test, it never passes silently. The assertion is the same, over a larger list.
- Tests added: none new; one edited (disclosed). Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR read.
- Do not touch: `record/reconstruct/payload_allow.go` members without the contract.

# Session 2026-12-24 22:55 WAT · REC-19 (the length of a claim in the reconstruction)

## Audit
| Item | On `main` | Missing |
|---|---|---|
| The view serves a claim of up to 300 characters | `record/reconstruct/project.go`, `maxClaimText` | - |
| The contract accepts what the view serves | No: `reconstruction.v4.json` held every string fact to 200 | Built here |

Overlap: noema#1601, noema#1667 and the record-event minors edit other parts of `reconstruction.v4.json`. No open pull request edits this member.

## Session summary
- What changed: `reconstruction.v4.json` gives a claim's text its own bound of 300 characters; codegen; the README.
- Why: the free rehearsal of US-14 (BEN-STATE-0002) ended in RECONSTRUCTION_UNEXPECTED on a claim of 204 characters. SYNTHETIC, never evidence.
- Risks, and how they are contained: a longer text could carry more. The pattern that refuses five digits in a row is the same one, and the view's mask is unchanged.
- Tests added (REQ-AUD-003, US-14): the fifth named change and both bounds in `tools/contracts/test_rec19_reconstruction_v4.py`; three fixtures.
- Regression cases added: `tools/contracts/test_rec19_reconstruction_v4.py`.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
| Mutant | Caught by |
|---|---|
| The bound at 200 again, or at 301 | `claim_text_of_300_characters.json`; `claim_text_beyond_300_characters.json` |
| The other facts raised to 300 | `another_fact_beyond_200_characters.json` |
| The view's own bound moved alone | `test_the_bounds_of_a_claims_text_and_of_any_other_fact_are_the_ones_the_view_serves` |

## Pre-work for the next agent
- Exact next step: SR's read. After it merges, a branch that edits `reconstruction.v4.json` merges `main` and runs codegen again.
- Open questions (owner): none.
- Files to read first: `contracts/README.md`, the section on a claim's text.
- Do not touch: the pattern.

# Session 2026-12-25 02:20 WAT · REC-19 (the names of an observed classification)

## Audit
| Item | On `main` | Missing |
|---|---|---|
| The core records a classification by its `enums.v3` name (A1067) | Yes | - |
| The reconstruction's contract accepts that name | No: `reconstruction.v4.json` named `enums.v1` only | Built here |

## Session summary
- What changed: `reconstruction.v4.json` accepts the names of `enums.v1` and `enums.v3` for an observed classification; codegen; the README.
- Why: in the free rehearsal the reversal cases (BEN-STATE-0006, 0026) reached the right answer, and the reader then refused the body. SYNTHETIC, never evidence.
- Risks, and how they are contained: a reader may know only one of the two names. The README says that both occur and why.
- Tests added (REQ-AUD-003, US-13): the sixth named change, all sixteen names, and four values that stay refused; three fixtures.
- Regression cases added: `tools/contracts/test_rec19_reconstruction_v4.py`.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read.
- Do not touch: the old names in the list. An older Record holds them.
