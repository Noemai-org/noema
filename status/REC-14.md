# Status · REC-14 · causal record completeness, slice 1: the verdict-to-lifecycle table (Core Engineer 2)

Updated 2026-12-04. All data is SYNTHETIC. State: slice 1 red head pushed (the table and its guard tests); slice 2 (the reconstruction shows pre and post state, delegation, policy rule and evidence snapshot together) not started.

# Session 2026-12-04 23:30 WAT · REC-14

## Session summary
- What changed: new package `services/core/orchestrator/verdictlifecycle` (the one mapping table from an Outcome Verdict to the investigation lifecycle) and its guard tests. PR link: in the PR body (`feat/REC-14-verdict-lifecycle`).
- Why: plan v1.35 REC-14 (N10, OD-P-157), A859 (start now); REQ-AUD-001; INV-04, INV-07. The table adds no state and no state machine: every state is one of `transitions.yaml`.
- Risks, and how they are contained: the OD-P-157 default is used as written (a derived table that points to the SoT; the tests are the guard). The lifecycle words are the machine's own states, so no second vocabulary exists.
- Tests added (INV-04, INV-07, REQ-AUD-001): `table_test.go` (every verdict has a row; every row is an arrow of the machine; only ACHIEVED is success; UNKNOWN leads to RECOVERING; COMPLETED is entered only from EXPLAINING and AWAITING_EXTERNAL_OUTCOME).
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: slice 2, the reconstruction showing pre and post state together, the delegation (needs CON-09's nullable fields), the policy rule (with PCK-06's `control_refs`) and the evidence snapshot. It changes the reconstruction contract (a version after `reconstruction.v3`), so it stacks on CON-10 and needs the Architect's word on the field names (AGENT-02).
- Open questions (owner): whether "the reviewers' lifecycle" is the machine's states as used here (Architect; OD-P-157's evidence line asks for a lifecycle word with no single SoT state).
- Files to read first: `services/core/orchestrator/verdictlifecycle/table.go`, `transitions.yaml`, `publicstage/publicstage.go`.
- Do not touch: `transitions.yaml` (a change there is the machine's, not this table's).

# Session 2026-12-18 19:00 WAT · REC-14 (C2, A1477: audit; slice 2 is a stop)

## Audit (A1477 §1) against `done_when`, main `ae9161e2a`

`done_when`: "The reconstruction shows the five parts together; the mapping table adds no state and points to the SoT; tests show UNKNOWN and CONTRADICTORY never become success". The five parts (N10, OD-P-157): pre and post state, the delegation, the policy rule, the evidence snapshot.

| `done_when` item | What main already satisfies | What is missing |
|---|---|---|
| The mapping table adds no state and points to the SoT | noema#1171: `orchestrator/verdictlifecycle/table.go` (`rows`, 8 rows), `transitions.yaml` is the machine's and untouched, `README.md`, `doc.go`. `table_test.go:26` (every verdict named, only the contract's verdicts), `:58` (every row is an arrow of the machine and names no new state) | nothing |
| UNKNOWN never becomes success | `table_test.go:75` (only ACHIEVED is success), `:90` (UNKNOWN leads to RECOVERING), `:100` (COMPLETED is entered only from the two states that carry a verdict); the verifier: `outcome/verifier/verifier_test.go:119` `TestEvidenceThatCannotBeTrustedIsUnknown` (11 cases, each UNKNOWN with a recovery request and no true predicate) | nothing |
| CONTRADICTORY never becomes success | CONTRADICTORY is a `FactStatus` (enums.v1), not an Outcome Verdict, so the table has no row for it; contradictory evidence reaches the verdict as inconsistent evidence, UNKNOWN (`verifier_test.go:119`, the `ReasonInconsistent` cases), and on the trust side a contradiction makes a freeze row (`trust/reconcile/freeze_row_test.go:26` `TestRES02ContradictionMakesAFreezeRowAndNothingElseDoes`) | no single test names CONTRADICTORY and success together; both guards are in Tier 1 `outcome/` and `trust/` and in their owners' packages, not edited here |
| The reconstruction shows the five parts together | `reconstruction.v4` has twelve sections and `record/reconstruct/project.go` serves a fact only for the keys its `projections` table lists. Pre and post state: OBSERVED_STATE (`classification`, `fact_status`, `source`), ACTION, DOWNSTREAM_RESULT, VERIFICATION are served | **the delegation**: no Record payload carries `actor_kind`, `delegation_ref` or `assurance` (CON-09 attaches no behaviour; nothing sets them). **The policy rule**: `POLICY_EVALUATED` is projected (`project.go:90`: `policy_id`, `policy_version`, `reason_codes`) but **no code appends it** (grep of `services/core`, main and `origin/integ/gw1`: only the projection, the export table and the event list), and no payload names a rule. **The evidence snapshot**: `evidence/snapshot/seal.go` appends `CONTEXT_SNAPSHOT_SEALED`, but `project.go:84` serves only `classification`, `fact_status` and `source` for it, none of the snapshot's own identifiers |

Overlap with #1516 (`git diff origin/main...origin/integ/gw1`): `services/core/record/reconstruct/{handler.go,project.go,project_authority_test.go,project_governed_test.go,reconstruct_test.go,payload_build_test.go,why_test.go,testdata/governed_body.v4.json}` and `tools/contracts/test_a1440_reconstruction_sections.py` are in the diff (A1440 moves slot and work-order items into AUTHORITY). Any slice 2 therefore stacks on `integ/gw1` and A1440 wins on meaning. This PR changes none of them.

## Why slice 2 is a stop (AGENTS section 14; A1477 section 8) and not built here
1. **There is nothing in the Record to show.** The three parts above are not in any event, so a reconstruction can serve them only after an event carries them. Adding a producer for `POLICY_EVALUATED` (with the rule that fired), delegation members in an existing payload, and the snapshot identifiers is a change to Trust and Record writers (Tier 1: `trust/`, `record/`) and, for payload members, to `record-event` (AGENT-15: a version bump, both Founders). None is covered by an ID that fixes the member names (AGENT-02).
2. **Field names.** The earlier session's note stands: slice 2 "needs the Architect's word on the field names". The reconstruction facts map is open (`propertyNames` snake_case), so a new fact key needs no `reconstruction.v5`, but the member names the sources must carry do.
3. **Smallest safe default (AGENT-02 step 3), for the Architect to accept or change:** (a) `POLICY_EVALUATED` payload gains `rule_ids` (a list of the rule IDs that decided, from the policy stage's own answer) and nothing else; (b) `CONTEXT_SNAPSHOT_SEALED` is projected with `snapshot_id` and `evidence_set_hash`, both already members of its sealed document (`evidence/snapshot/seal.go:51,54`); (c) the delegation members are projected into AUTHORITY from the payloads that carry them once a producer sets them (Mode 2; absent stays absent, never HUMAN, `internal/contracts/n3_absent_test.go`); (d) every new fact is served as a plain fact with the same basis rules. Invalidated by: a requirement that the policy rule is shown by its text, or that the delegation is shown before Mode 2.
4. **Not invented:** no field name was chosen and no producer was written. The [OPEN] entry is proposed in the PR body and raised with the user (A1477 section 8).

## Session summary
- What changed (PR links): this audit section only.
- Why: A1477 section 1.
- Risks: none (documents only). Tests added: none. Regression cases: none. Debt entries: none.
- Conflicts raised: none (no source disagrees; the build is blocked by a missing decision, not a conflict).

## Adversarial QA (A1477 section 4)
- (a) Mutants of the merged table (`verdictlifecycle/table.go`, run in a scratch copy and reverted; this PR has no code): UNKNOWN to EXPLAINING; PENDING_EXTERNAL to COMPLETED; a row naming a state not in the machine (SETTLED); NOT_ACHIEVED marked success; the PARTIALLY_ACHIEVED row dropped; the deadline UNKNOWN to COMPLETED. 6 of 6 caught by `table_test.go` (`TestOnlyAchievedIsSuccessAndUnknownNeverIs`, `TestUnknownLeadsToRecoveryAndNeverToAnswered`, `TestEveryRowIsAnArrowOfTheMachineAndNamesNoNewState`, `TestTheTableNamesEveryVerdictAndOnlyTheVerdictsOfTheContract`).
- (b), (c) not applicable to a documents-only change. (d) `git diff --stat`: `status/REC-14.md` only. (e) gitleaks and (g) trace check: in the PR; (f) CI: in the PR.

## Not done
- Slice 2, the five parts together (above). A test that names CONTRADICTORY and success together.

## Pre-work for the next agent
- Exact next step: the Architect accepts or replaces the default in point 3; then the producer of `POLICY_EVALUATED` (Trust owner), then the projection and its tests, stacked on `integ/gw1`.
- Open questions (owner): the member names (Architect); who writes the `POLICY_EVALUATED` producer (C1 or Trust owner).
- Files to read first: `services/core/record/reconstruct/project.go`, `status/PCK-06.md`, `evidence/snapshot/README.md`.
- Do not touch: `transitions.yaml`; #1516's reconstruct files until it merges.

# Session 2026-12-22 · REC-14 · slice 2 part (b): the snapshot facts (A1752, the default of point 3(b) above)

## Session summary
- What changed (PR links): the PR of branch `feat/REC-14-snapshot-facts` (this section is merged in from noema#1550's audit). `record/reconstruct/project.go`: `CONTEXT_SNAPSHOT_SEALED` serves two facts, `snapshot_id` (as written when the Record cites it, by `idShapes`, else masked) and `evidence_set_hash` (a digest, as written, refused when it is not `sha256:` and 64 lower-case hex). Nothing else of the sealed document is served. `project_snapshot_test.go`: 5 tests.
- Why: A1752 (continue on the recorded defaults); point 3(b) of the audit above. The reconstruction already shows the observed state, the action, the downstream result and the verification; the evidence snapshot was the part with no fact.
- Red: `489ac36a3` (`TestTheSealedSnapshotShowsItsIDAndItsEvidenceSetHash`: `snapshot_id <nil>, want evs_...`; the refusal test accepted 6 bad hashes). Hand mutants, all caught: the digest case drops `evidence_set_hash` (2 tests fail), `snapshot_id` leaves `idShapes` (1), the key list gains `evidence_ids` (1).
- Not done, as before: (a) `rule_ids` on `POLICY_EVALUATED` waits for C1's producer (A1546; no code appends that event on main today: grep of `services/core` outside tests); (c) the delegation members wait for a producer (Mode 2). PCK-06's display of `control_refs` needs (a). `reconstruction.v4` is not changed (its facts map is open).
- Risks: a new fact in an existing section; no contract changes; the golden payload files and all of `./record/reconstruct` pass (with the local pgsodium shim).
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when C1's `POLICY_EVALUATED` producer carries `rule_ids`, add the key to its projection (red first), then PCK-06's `control_refs` fact as a pointer, never a claim (A896).
- Do not touch: `transitions.yaml`.

# Session 2026-12-24 21:00 WAT · REC-14 · G2 (the rehearsal: a digest fact broke the reconstruction's own contract)

## Session summary
- What changed (PR noema#1601): `record/reconstruct/project.go`. A digest was served as written, but `reconstruction.v3` and `v4` refuse a fact with five digits in a row (A278), so a body with a sealed snapshot was refused by its reader. `approval_packet_hash` and `qualification_hash` had the same defect on `main`. The three are now masked after the digest check, like every other string (A331).
- Why this and not a wider contract: `reconstruction.v3` is pinned, and A278 is a security ruling. The change makes the served body obey both. The whole digest stays in the Record and in the exported bundle (REQ-AUD-007).
- Evidence: of 3000 SHA-256 digests, 115 meet the contract's own pattern as written and 3000 meet it masked.
- Tests added (REQ-AUD-003, REQ-AUD-001): `TestNoDigestFactHoldsARunOfDigitsTheContractRefuses` (five events, 200 digests). Two tests that asserted a digest "as written" now assert the form the contract admits: they asserted a body the contract refuses, so this is a correction, not a weaker check.
- Seen in the free rehearsal of the fifteen stories (SYNTHETIC REHEARSAL, not gate evidence).
- Regression cases added: the test above. Debt entries: none. Conflicts raised: none.
- Open question (Architect, Security Reviewer): whether a later version of the reconstruction contract should admit a whole digest as a fact.
