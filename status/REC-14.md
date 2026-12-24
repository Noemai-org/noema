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

# Session 2026-12-23 · REC-14 · G2

## Audit (`done_when`)

| done_when item | What `main` already satisfied | What this adds | What is missing |
|---|---|---|---|
| The reconstruction shows the five parts together | pre and post state; the evidence snapshot is in noema#1601, under this branch | the policy rule: `POLICY_EVALUATED` serves `rule_ids`, one item for each policy version (`record/reconstruct/project.go`, `rule_ids.go`) | the producer is noema#1658, not merged; the delegation waits for a producer (Mode 2, A1752); `control_refs` (below) |
| The mapping table adds no state and points to the SoT | noema#1171 | nothing | nothing |
| Tests show UNKNOWN and CONTRADICTORY never become success | UNKNOWN: `verdictlifecycle/table_test.go` | three named tests for CONTRADICTORY (below) | one open point: a CONTRADICTORY fact beside KNOWN ones (below) |

## Session summary
- What changed: `rule_ids` is served in POLICY and nothing else is new. A decision under two policy versions shows two items, each with its own rules. An older event without `rule_ids` shows none. An empty list, a list over the contract's 50, or an item that is not a rule ID (`PackId`, `policy-rule` contract) is refused. That refusal, like every fact outside its contract, stops the whole reconstruction.
- Why: A1546, A1752; REQ-AUD-001, REQ-AUD-003; INV-09, INV-10.
- No contract change: the facts map of `reconstruction` is open. The new golden body is valid under it (`tools/contracts/test_reconstruction_golden.py`).
- Surfaces that gain nothing, each with a test: the audit principal's `payloads`, `record/disclosure` and `record/export`.
- CONTRADICTORY: `outcome/verifier/contradictory_test.go` (contradictory reads are never ACHIEVED), `orchestrator/verdictlifecycle/contradictory_test.go` (no path to COMPLETED without a fresh decision or a verdict), `trust/reconcile/contradictory_test.go` (no settled answer rests on a CONTRADICTORY fact). They passed at once, so there is no red for them; mutants stand in.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Open point found: a CONTRADICTORY fact beside KNOWN ones is ignored
- With the shipped rule set, two KNOWN facts that settle the question plus a third, required fact with the status CONTRADICTORY give a confirmed success. A contradiction is built only from KNOWN facts that disagree (`isKnown`, `trust/reconcile/reconcile.go`), and the rule set guards only KNOWN and UNAVAILABLE facts.
- It is latent: `evidence/layer/status.go` never assigns CONTRADICTORY, so no core path is known to produce it. Two KNOWN facts that disagree do give CONTRADICTORY_STATE.
- Not fixed here: it is Trust logic or pack rule data, outside this card. Decision needed (Architect): should a required CONTRADICTORY fact stop a settled answer? The safer reading is yes.
- Related and already ruled (A225, A254): when a pack routes no escalation for a contradiction, a read on the frozen target goes on, so it can be explained and completed. That is an answer to a question, not an achieved outcome.

## PCK-06 `control_refs`: stopped, not built
A1754 asks for the pack's `control_refs` at the recorded policy version, labelled "reference, not a claim". It cannot be built within this card:
1. **No source.** No Record event holds them, and REQ-AUD-003 builds every element only from Record events and the objects they reference. The database keeps only a policy version's document hash (migration 0035), and the `record_read` login may read the Record only. The core holds the pack it loaded, which may not be the recorded version, and its view of a rule (`PolicyRuleV1`) drops the member.
2. **The contract cannot carry them as written.** A fact is a string, a number, a boolean or a list of strings: it cannot tie a reference to its rule. Its pattern refuses a run of more than four digits, and masking would change a reference such as a standard number with five digits.
3. **Smallest way I see, for the Architect:** Trust writes each applied rule's `control_refs` in `POLICY_EVALUATED` (so the Record proves what the version said), and a `reconstruction` minor adds a closed member of rule ID, references and a constant label. Until then nothing is served. No shipped pack has a `control_refs`, so nothing is hidden today. Which export shows them is OD-P-257.

## Overlap
- noema#1601: this branch is cut from its head `37c2234e`. noema#1594 also edits `project.go`: the textual conflict is in noema#1601's own line (`idShapes`), not in this change; its golden files change too, so whichever merges second regenerates `policy_versions.golden.json` if the body changes.
- noema#1658 (the producer), #1586, #1607, #1625, #1551: merge with no textual conflict.
- After noema#1658, a test that builds a reconstruction must use rule IDs of the contract's form: `r_permit` in `adapters/outcome_e2e/real_grant_test.go` is refused. No test of that package, `execution/e2e` or `cmd/core` fails today with both changes together.

## QA
- Red `a32b94d71`, seen failing locally (nothing was pushed): `project_policy_test.go:48: item 0: rule_ids <nil>, want [test.pol.default.permit_case_writes test.pol.workflow.case_dedupe]`.
- Hand mutants, 13 of 13 killed, each restored: key dropped; `control_refs` served; `rule_ids` required; typed case dropped; empty list accepted; pattern dropped; mask dropped; disclosure allow-list widened; Outcome's reads not compared; UNKNOWN marked success; an arrow from BLOCKED_UNKNOWN to EXPLAINING; CONTRADICTORY counted as KNOWN; CONTRADICTORY read by the rules as KNOWN.
- With the real producer: a scratch copy of noema#1658 plus this change, Trust's writer under two policy versions, then `Build`: both versions served, each with its rule. `adapters/outcome_e2e` (reconstruction and policy tests), `execution/e2e`, `trust/policystore` and `cmd/core` pass there. The probe is not committed.
- Empty, huge (50 and 51), wrong types: tested. Concurrent, replayed, crash: not applicable, a pure read of verified rows. Wrong tenant and identity: unchanged, the existing tests of the package pass.
- Try to break: free text in the list is refused; a long digit run is masked.
- Runs: `./record/reconstruct ./record/disclosure/... ./record/export ./trust/reconcile ./outcome/verifier ./orchestrator/verdictlifecycle` ok; lint OK; neutrality guard clean; gitleaks clean over the range.

## Pre-work for the next agent
- Exact next step: after noema#1601 and noema#1658 merge, retarget to `main`; then the ruling on `control_refs`.
- Open questions (owner): the open point and the `control_refs` source and contract (Architect).
- Files to read first: `record/reconstruct/rule_ids.go`, `trust/recorder/policy_evaluated.go`.
- Do not touch: `transitions.yaml`.

# Session 2026-12-24 · REC-14 · G2 (A1974; the parts together)

## Audit (`done_when`)

| done_when item | Shown by | What is missing |
|---|---|---|
| The reconstruction shows the five parts together | `record/reconstruct/five_parts_test.go` `TestOneReconstructionShowsTheStatesTheSnapshotAndTheRuleTogetherAndAnUnknownVerdictStaysUnknown`: one body, real PostgreSQL, each part citing its own event | the delegation: no event carries one yet (Mode 2, BEN-39). The test holds that the body does not make one up. The rule's producer is noema#1658 |
| The mapping table adds no state and points to the SoT | noema#1171, unchanged | nothing |
| UNKNOWN and CONTRADICTORY never become success | the tests of 23 Dec, and `trust/reconcile/contradictory_test.go`: a required CONTRADICTORY fact beside KNOWN ones stops a settled answer | nothing |

## Session summary
- What changed: the open point of 23 Dec is closed by A1974. `trust/reconcile/contradicted.go`: a required fact whose status is CONTRADICTORY turns a settled answer into the rule set's fallback, INSUFFICIENT_EVIDENCE, and the answer cites that fact.
- Two readings, both the safer one (AGENT-20), for the Architect to confirm. (1) "Settled" covers the three terminal classifications and the three pending ones, because the intake lets a pending one go on (the reading A659 made for a disagreement inside its window). (2) The answer is INSUFFICIENT_EVIDENCE and not CONTRADICTORY_STATE, because a freeze names a pair of facts and one fact names none. An answer that already says the state is open stays as it is.
- No threshold, rule set or pack changes. No evidence layer assigns CONTRADICTORY today, so no live answer changes.
- Regression cases added: the red test. Debt entries: none. Conflicts raised: none.

## Overlap
- No other branch edits `trust/reconcile`. noema#1594 as before.

## QA
- Red `87367fc20`, failing locally: `contradictory_test.go:72: set 29: COMPENSATION_CONFIRMED, and with a required CONTRADICTORY fact beside it {Classification:COMPENSATION_CONFIRMED ...}; want INSUFFICIENT_EVIDENCE that cites the fact`.
- Hand mutants, 6 of 6 caught: a fact that is not required stops too; nothing stops; a duplicate hidden; a contradiction hidden; a pending correction counted as open; the fact not cited.
- Order of arrival: the permutation test covers the new path. Tenant, identity, replay and crash do not apply to a pure function.
- Runs: `./trust/... ./evidence/... ./record/reconstruct`.

## Pre-work for the next agent
- `ruleIDsFact` serves an empty list, "evaluated, no rule matched" (TRU-08). It refused one before, and such a decision's whole reconstruction with it; a run of all the gate's branches together showed it.
- The control references are PCK-06's own pull request, stacked on this one.
# Session 2026-12-24 21:00 WAT · REC-14 · G2 (the rehearsal: a digest fact broke the reconstruction's own contract)

## Session summary
- What changed (PR noema#1601): `record/reconstruct/project.go`. A digest was served as written, but `reconstruction.v3` and `v4` refuse a fact with five digits in a row (A278), so a body with a sealed snapshot was refused by its reader. `approval_packet_hash` and `qualification_hash` had the same defect on `main`. The three are now masked after the digest check, like every other string (A331).
- Why this and not a wider contract: `reconstruction.v3` is pinned, and A278 is a security ruling. The change makes the served body obey both. The whole digest stays in the Record and in the exported bundle (REQ-AUD-007).
- Evidence: of 3000 SHA-256 digests, 115 meet the contract's own pattern as written and 3000 meet it masked.
- Tests added (REQ-AUD-003, REQ-AUD-001): `TestNoDigestFactHoldsARunOfDigitsTheContractRefuses` (five events, 200 digests). Two tests that asserted a digest "as written" now assert the form the contract admits: they asserted a body the contract refuses, so this is a correction, not a weaker check.
- Seen in the free rehearsal of the fifteen stories (SYNTHETIC REHEARSAL, not gate evidence).
- Regression cases added: the test above. Debt entries: none. Conflicts raised: none.
- Open question (Architect, Security Reviewer): whether a later version of the reconstruction contract should admit a whole digest as a fact.
