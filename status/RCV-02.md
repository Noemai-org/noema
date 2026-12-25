# Status · RCV-02 (Core Engineer 1) · recovery budget

Updated 2026-11-06. Plan task RCV-02: owner C1+AG; REQ-RCV-003, REQ-RCV-002; Needs RCV-01 (noema#175, in review); done when "US-16 passes; property test: no third dispatch ever".

## State: slice 1 in review (STACKED on noema#175). RCV-02 is not Done.

## Session 2026-11-06 · RCV-02

### Session summary
- What changed (PR links): the RCV-02 pull request on `feat/RCV-02-budget`: `execution/recovery` `Gate` (`NewGate`, `Decide`), `CheckBudget`; `execution/ledger` Spend writes `capability` and `target_ref` into `DISPATCH_ATTEMPTED`.
- Why: REQ-RCV-003 and ruling A3: budget 2 per `tenant_id`+`correlation_id`+`capability`+`target_ref`, counted over `DISPATCH_ATTEMPTED` events. The Record did not carry the capability or the target in that event, so the key could not be read from it.
- Risks, and how they are contained: a budget that undercounts allows a third dispatch. An unreadable key counts against every key of its correlation; a key of another tenant is refused; the budget has no default. The payload change adds two fields to an event; no reader of the event breaks (record, reconstruct, outcome_e2e tests pass).
- Tests added (REQ-RCV-003): the third dispatch is refused with a budget of 2; other correlations, capabilities and targets do not share a budget; an unattributable dispatch counts conservatively; only `DISPATCH_ATTEMPTED` counts; `CheckBudget` flags exactly the dispatches beyond the budget; a `rapid` property, no third dispatch ever for any interleaving of keys; a key of another tenant is refused; the ledger test that the event carries the key. Mutations run and reverted (all caught): off by one in the gate; unreadable dispatch not counted; correlation ignored; off by one in the checker; tenant check removed.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

### Pre-work for the next agent
- Exact next step: slice 2, enforce the budget inside Spend (E8) so a third dispatch is impossible at the database, not only refused by a caller that asks. Open decision (Architect): count in the Spend transaction from the Record (needs a read privilege for `execution_rw` on the Record) or keep a counter on the A3 key in `idempotency_record` (needs a migration and a column). My recommendation: the counter, in the same transaction as the spend, because Execution's login must not read the Record; the Record stays the proof (`CheckBudget`).
- Also: US-16 (the end-to-end story) needs the Temporal recovery workflow; not in this slice.
- Open questions (owner): the enforcement location above (Architect).
- Files to read first: `services/core/execution/recovery/README.md`.
- Do not touch: noema#94, noema#90 (held, DEBT-01).

## Session 2026-11-12 14:00 WAT · slice 2: the budget is enforced by the database (ruling A153)
### Session summary
- What changed (PR links): the RCV-02 slice 2 pull request on `feat/RCV-02-budget-in-db`, from main: migration `0023_dispatch_budget.sql` (`dispatch_budget_count`, `grant_spend_budget_guard`, the trigger `grant_spend_budget`); `Ledger.Spend` maps the new SQLSTATE `NS002` to `SpendResult.BudgetSpent`; `controller.Outcome.BudgetSpent`.
- Why: ruling A153 (DEC-2026-11-12-architect-rulings-a148-a160, relayed until docs#157 merges): RCV-02 enforcement lives in the database; key = tenant, correlation, capability, target; counting `DISPATCH_ATTEMPTED`; C1, migration 0023. Slice 1 (noema#196) gave the gate in Go; this is the open decision of that slice's note, decided.
- Design: the guard is on the insert into `grant_spend`, not on the `DISPATCH_ATTEMPTED` insert. A first version refused any `DISPATCH_ATTEMPTED` event with no readable key; it broke 14 tests of `record/chain` and `record/reconstruct` (property tests and golden fixtures that append key-less events) and was dropped. What must be impossible is a third spend, and that is what the guard refuses.
- Ceiling: the database holds 2 (A3; A62: the pack may lower it, never raise it above 2). A lower pack value is the Go gate's.
- Risks, and how they are contained: a miscounted key lets a third dispatch through. Seven mutants of the migration (budget 3, no tenant filter, no correlation filter, no target filter, no capability filter, unreadable events not counted, unreadable grant allowed, off by one) are each killed by a named test. The merge of this branch with the open migration PRs #261 (0018), #263 (0019), #268 (0020) and #272 (0021) was run in a scratch tree: no conflict, and `platform/db` and `execution/ledger` pass.
- Tests added (REQ-RCV-003, INV-03, AGENT-08, A3, A62, A153): `execution/ledger/budget_test.go` (7): the third spend refused with nothing written and the grant still ISSUED, each key's own budget, only the key's own dispatches count (another target, correlation, capability, tenant), unreadable earlier dispatches count against the correlation, an unreadable grant is refused, a direct insert into `grant_spend` is refused, 8 concurrent Executes never dispatch more than twice.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.
- Not done, and why: no void reason and no event for the refusal. GRANT_VOIDED reasons and SECURITY_EVENT kinds are closed lists of `record-event.v3`, so `BUDGET_SPENT` would be a contract change (AGENT-15). The grant stays ISSUED (it expires), `Outcome.BudgetSpent` tells the caller to escalate, and the database refuses the same grant again each time. The Architect decides whether to add the reason and a kind.
- Not done: US-16 (the end-to-end recovery story) needs the Temporal recovery workflow.

### Pre-work for the next agent
- Exact next step: the caller of `Execute` escalates on `Outcome.BudgetSpent` (the workflow of RCV-02/RCV-03); the Architect's decision on a `BUDGET_SPENT` void reason and a `SECURITY_EVENT` kind (a `record-event` contract version, AGENT-15).
- Open questions (Architect): the void reason and event kind above; migration number 0023 waits for 0022 (A151, noema#410) in the A113 order.
- Files to read first: `services/core/migrations/0023_dispatch_budget.sql`, `services/core/execution/ledger/spend.go`.
- Do not touch: `migrations/README.md` (A145).

## Session 2026-11-12 16:00 WAT · RCV-02: the migration number and the void reason are settled
### Session summary
- What changed (PR links): noema#472: the header comment of `0023_dispatch_budget.sql` (no statement changed) and this note.
- Why: ruling A167 (docs#159) made C1's table on noema#183 the migration ledger: 0023 stays with this PR and does not wait for 0022, which the table reserves for the evidence-set binding (A164 already said the budget does not wait). The void reason: A164 (no new event kind, no new void reason) applies, which the code already follows (a refused dispatch leaves the grant ISSUED, `BudgetSpent` is a result, not a void).
- Risks: none; a comment-only change in an unmerged migration.
- Tests added: none. Regression cases: none. Debt entries: none. Conflicts raised: none.

### Pre-work for the next agent
- Exact next step: the Security Reviewer re-reads `218edc95`'s successor for the two points of its NOT READY (migration order, void reason); both are answered by A167 and A164.
- Do not touch: the trigger and the definer function.

### Addendum 2026-11-12 17:00 WAT · RCV-02: 0023 hands the definer function to record_append the way 0019 does
- What changed: `0023_dispatch_budget.sql`: `GRANT CREATE ON SCHEMA public TO record_append` before and `REVOKE CREATE ... FROM record_append` after `ALTER FUNCTION dispatch_budget_count ... OWNER TO record_append`.
- Why: the new `compose-scripts` check (DEBT-16, noema#257, on `main` today) runs `deploy/compose/postgres/test_init.sh` on PostgreSQL 17.11 with a migrator that is not a superuser, and failed at `0023_dispatch_budget.sql:48: permission denied for schema public`. `ALTER ... OWNER TO` needs CREATE on the schema for the new owner (PostgreSQL 15 and later). Every Go test of mine ran with the superuser migrator, so none could see it. Reproduced locally with PostgreSQL 16 (`PG_BIN=... sh deploy/compose/postgres/test_init.sh`, same error), fixed, and the script now passes.
- Lesson for the next migration author: run `deploy/compose/postgres/test_init.sh` before you push a migration that changes an owner; the superuser test databases do not prove a migrator's privileges.

### Addendum 2026-11-12 23:00 WAT · RCV-02: the rule no longer depends on the isolation level (Security Reviewer, blocking finding on noema#472)
- Finding: the count read the Record without a lock, so under READ COMMITTED two spends of two grants of one key could each count one and both commit (the SERIALIZABLE of `Spend` hid it; a direct insert by `execution_rw` had the hole).
- Fix: the guard takes `pg_advisory_xact_lock(hashtextextended(tenant, correlation, capability, target))` before it counts; the second spend waits for the first to commit and then counts the Record with the first's event in it. Under SERIALIZABLE (what `Spend` uses) the serialisation check still refuses a commit on a stale count.
- Test, failing first (run locally before the fix, red: "a second spend of the key passed while the first was in flight"): `TestTwoSpendsOfOneKeyCannotBothPassUnderReadCommitted`, a direct-insert pair under READ COMMITTED with the first spend's event appended and not yet committed. Mutants: the lock removed, and the lock taken after the count (the second counts one, passes after the wait): each caught.
- Note 2 (an Execution login can append `DISPATCH_ATTEMPTED` events to burn a key's budget): accepted as a stated limit, unchanged by this fix; a debt entry is for the Steward to file (docs), proposed text: "an `execution_rw` login can exhaust a key's dispatch budget by appending DISPATCH_ATTEMPTED events of that key; the cure is a payload-shape check on the event, which the Record accepts from many writers today". Not filed here: the debt register is in the docs repository.
- Note 3 (the caller escalates a `BudgetSpent`): `Outcome.BudgetSpent` is the signal and no caller consumes it yet; the consumer is EXE-06 and the Recovery workflow (RCV-02 slice 3). Not claimed here.
- Not verified by the Security Reviewer and not claimed: other roles' INSERT on `grant_spend` (the table's grants are unchanged here), and that `Migrate` accepts the 0022 gap (tested: `migration_order_test.go`).

## Session 2026-11-13 (C1): Security Reviewer's notes on #472 at `7dc97789`
- Note 1, done: the guard refuses a spend under REPEATABLE READ (SQLSTATE 0A000), because that level keeps the snapshot of its first statement and could count a stale budget after the wait. `TestASpendUnderRepeatableReadIsRefusedBecauseItsSnapshotCouldBeStale` (red first: the spend passed). READ COMMITTED is proved by `TestTwoSpendsOfOneKeyCannotBothPassUnderReadCommitted`; `Spend` runs SERIALIZABLE.
- Note 2 (an Execution login can burn a key's budget by appending DISPATCH_ATTEMPTED events directly): recorded debt, no code. The text is for the Steward's register: "an `execution_rw` signer can use up a key's own budget; it cannot dispatch anything. Owner C1. Closes when the append is guarded by the same rule."
- Note 3: `Outcome.BudgetSpent` is the signal; nothing in the POC escalates on it yet, because the recovery workflow (Temporal, US-16) is not built. The controller test asserts the signal.


# Session 2026-12-23 · RCV-02 · G2

Part D-2 of ruling A1549 only: the PERD 30.2 row for an acknowledged write whose postcondition is not verified. All data is synthetic.

## What the sources say (exact text)
- Ruling A1549 (DEC-2026-12-19-rulings-a1543-a1559): "**D-2:** the §30.2 row that sends `POSTCONDITION_UNVERIFIED` to ESCALATE with an alert is Trust's. C1 adds it after GW1, red first." GW1 passed on 21 December 2026 (its gate record in the docs repository), so the condition holds.
- PERD section 30.2: "| NOT_ACHIEVED (POSTCONDITION_UNVERIFIED after an ACKNOWLEDGED receipt) | any | any | ESCALATE plus a security/defect alert (the target lied) |". The two "any" columns are the retry safety and the attempts so far.
- REQ-RCV-001: "Every RecoveryRequest is evaluated by Trust as a fresh evaluation: re-read evidence, reconcile, check policy, then decide using the §30.2 table."

## Session summary
- What changed (PR links): no pull request yet; branch `feat/RCV-02-postcondition-unverified`. The reader of the dispatch count (`orchestrator/portadapters/trustpg`) also answers whether a write of the key was acknowledged and then found without its effect: from the verdict on the Record to its receipt, its grant and its dispatch. Trust's T12 (`trust/intake`) decides ESCALATE when it was, before it looks at the budget, and issues no grant.
- Why: the verdict and the missing completion claim were already right. The gap was in recovery: Trust saw only how many dispatches the key had, so with one of two used it could allow a second write to a target that had just given a false acknowledgement.
- Risks, and how they are contained: a verdict that cannot be read or traced to a dispatch counts against every key of its correlation, and a failed read ends the evaluation without a decision to act. This can only stop a write, never allow one. The chain is read a second time when the key has a dispatch; the time was not measured.
- Tests added (REQ-RCV-001, REQ-RCV-002, REQ-SEC-004, US-16, EC-E04, INV-04, INV-12, AGENT-08): `trust/intake/postcondition_test.go`, `orchestrator/portadapters/trust/postcondition_test.go`, `orchestrator/portadapters/trustpg/postcondition_test.go` (real PostgreSQL), `cmd/core/rcv02_postcondition_test.go` (real controller, verifier and Record, with the target's own `lying_ack` fault).
- Regression cases added: none in the benchmark; the tests above are the regression tests.
- Debt entries: none filed. Proposed for the Steward: the alert below.
- Conflicts raised: the two under "Open questions".

## Audit
| Item | What `main` satisfied | What this adds | What is missing |
|---|---|---|---|
| done_when: "US-16 passes": the verdict | `outcome/verifier` gives NOT_ACHIEVED, POSTCONDITION_UNVERIFIED; never ACHIEVED (`verifier_test.go`, `ten02_test.go`) | the same with a real fault on a governed write | US-16 is a case creation. The mock case system has no "acknowledged, nothing created" fault (D-4), so **US-16 end to end is not proven** |
| US-16: no completion claim | `orchestrator/runwrite.go` gives an answer only after ACHIEVED | the run's answer is asserted empty | the customer's text for the case path, with D-4 |
| US-16: a RecoveryRequest | `outcome/store` writes RECOVERY_REQUESTED with the verdict | asserted once on the Record | nothing here |
| PERD 30.2: ESCALATE, any attempts | only when the budget was spent | T12 decides ESCALATE for any count, with no grant | nothing for this row |
| PERD 30.2: the alert | nothing raises one | nothing | **not built**, see below |
| done_when: "no third dispatch ever" | the database guard (migration 0023) and T12 | unchanged | the restart property is in noema#1543 |

## Not built: the alert
(Superseded on 24 December 2026 by A1964: see the session of that date at the end of this file.)

No contract says what this alert is. `OPS_ALERT_RAISED` is a listed Record event with no payload contract and no writer; the kinds of `SECURITY_EVENT` are a closed list with none that fits; the recipient and channel are open (OD-P-71, DEBT-02). None was invented. The Record keeps the facts an alert would need: VERDICT and RECOVERY_REQUESTED with the reason POSTCONDITION_UNVERIFIED.

## Limits
- The reason on the ESCALATE is `INSUFFICIENT_EVIDENCE`. The closed list of core reason codes has no POSTCONDITION_UNVERIFIED, and adding it is a contract change (AGENT-15). It is one constant, `reasonUnverifiedWrite`.
- The dispatch budget is per correlation (A3). Since 25 December 2026 the "acknowledged and not made" question is not: see that session.
- An evaluation that ends before T12 gives that step's outcome, not this ESCALATE; it issues no grant either.
- In the `cmd/core` test Trust is the rig's stand-in with the real count, and a held effect slot already ends that governed run in ESCALATING. That test proves the verdict and the fact handed to T12; the decision itself is proven in `trust/intake`.

## Overlaps with open pull requests
- noema#1543 (`test/RCV-02-restart-property`): adds tests and its own text to this file. No shared code file; this section is appended and that branch is not touched.
- noema#1590, noema#1591: `trust/intake/steps_t10_t12.go`, another function (rates). `trust/intake/ports_t13_t15.go` and the intake README are also changed by the open BEN-39, SEC-19, SEC-20, TRU-23, TRU-24 and GW1 template branches. A trial merge with every open branch gave no conflict in a file of this change.

## QA
- Red first, seen failing locally on assertions (not yet in CI: nothing is pushed): `postcondition_test.go:26: an unverified postcondition: UNKNOWN [INTERNAL_ERROR], want ESCALATE [INSUFFICIENT_EVIDENCE]`, with trace step 12 PASSED. The red commit holds compile stubs only.
- Hand mutants: 14. 13 are killed, each by a named test. Two of those (only the last verdict kept; an unreadable verdict ignored) survived at first, and a case was added for each. One survives and is equivalent: without the deadline check in the reader, `record/chain/verify.go` refuses the call itself.
- Boundary cases run: attempts under, at and over the limit; no limit and a negative count; an empty Record; another target, capability and correlation; another tenant and an unknown tenant; a closed database; no deadline; a later verdict that says something else.
- Crash and replay: the answer is computed from the Record each time and nothing is kept in memory, so a restart reads the same rows. No crash test was written here; noema#1543 has the restart property. Concurrent: the read is one REPEATABLE READ snapshot; no concurrent test was written. Huge: not measured.
- Try to break: a later good or unknown verdict does not clear the fact; a receipt that is not on the Record does not hide it.
- Packages run and passing: `trust/intake`, `trust/intakeadapters`, `orchestrator`, every `orchestrator/portadapters` package that imports the changed ones, `record/replay`, `execution/recovery`, `cmd/core`. Also passing: vet, gofmt, the lint script, the neutrality guard, the pack-id guard, gitleaks over the range with a local copy whose checksum was not compared with the pin. Not run: the full CI.

## Pre-work for the next agent
- Exact next step: push, watch the red and the green in CI, then an independent review.
- Open questions (Architect): (1) the alert: its event, payload, recipient and channel; (2) whether POSTCONDITION_UNVERIFIED joins the core reason codes; (3) TST-09 describes the lying-acknowledgement run with "a new grant", and `execution/recovery`'s `Handler` (not wired in production) and its tests accept an ALLOW for this reason, while PERD 30.2 says ESCALATE. The PERD row is followed; the Handler and its tests are unchanged.
- Files to read first: `services/core/orchestrator/portadapters/trustpg/postcondition.go`, `services/core/trust/intake/steps_t10_t12.go` (`dispatchBudget`).
- Do not touch: the dispatch budget, noema#1543's branch, the fault-plan contract (D-4, IL).

## Session 2026-12-18 17:36 WAT · RCV-02 · audit and the restart property (A1477), Voice Engineer

### Audit: done_when "US-16 passes; property test: no third dispatch ever" (REQ-RCV-003, REQ-RCV-002; the card's "every retry needs a non-ACHIEVED verdict and a new ALLOW" is REQ-RCV-001's AC)

Read against `origin/main` `ae9161e2a` and #1528 `a87fadd2` (which holds `integ/gw1` `2ce21b3b8`).

| done_when item or REQ clause | what main satisfies (PR, test, file:line) | what is missing |
|---|---|---|
| Budget of 2 dispatches per logical key, enforced | DB: `migrations/0023_dispatch_budget.sql` (#472), tests `execution/ledger/budget_test.go:42-335`; Trust T12 `trust/intake/steps_t10_t12.go:404-427` ESCALATE `DISPATCH_BUDGET_EXHAUSTED`; runner `orchestrator/runwrite.go` `budgetSpent` (count from the Record); limit pinned by `TestTheCodesLimitIsTheAdoptedOne` | nothing |
| "property test: no third dispatch ever" | `orchestrator/runwrite_budget_property_test.go:44` (#1080), one in-process run; `execution/recovery/budget_test.go:136` (pure checker) | **a crash and a resume were never drawn.** Built here: `orchestrator/runwrite_budget_restart_property_test.go` |
| Escalation when spent | T12 ESCALATE; runner EVALUATING to ESCALATING; `runwrite_test.go:268,462,685`; #1528 `cmd/core/rcv06_test.go:107` | REQ-RCV-003's "evidence packet that contains the receipts, verdicts and reads" is not built (C1's note in `status/RCV-02-budget-property.md`): **stop D-1** |
| Every retry needs a non-ACHIEVED verdict and a new ALLOW | structural in the runner (`execute` only from `evaluate` after an ALLOW with one grant; re-entry only on NOT_ACHIEVED or PARTIALLY_ACHIEVED, or a void); single-use grant at the DB; `execution/recovery/order.go:34` `CheckRetryOrder`, `budget.go:86` `CheckBudget` | the two Record checkers run only on their own unit inputs, never on a Record the real runner and ledger wrote (buildable, test-only; not in this PR). Trust has no §30.2 row for POSTCONDITION_UNVERIFIED (ESCALATE plus a defect alert) and does not read the earlier verdict on a new turn: **stop D-2** |
| US-16 passes | verifier NOT_ACHIEVED/POSTCONDITION_UNVERIFIED `outcome/verifier/verifier.go:296`, `verifier_test.go:60`; benchmark case `tmo_200_no_case` | `adapters/outcome_e2e/us06_test.go:217` is named US-16 but proves EC-E02 (VERIFIED_ABSENT). mock-case has no "acknowledged, nothing created" effect (`synthetic/mock_case/internal/faultplan/plan.go:42-54`); one needs a fault-plan contract change: **stop D-4**. Delivery of the RecoveryRequest is not claimed (A1433, OD-P-220) |

Overlap with #1516: `trust/intake/steps_t10_t12.go` and `outcome/verifier/*` overlap; `orchestrator/runwrite.go` is changed by #1528. This PR is tests and status only and is stacked on #1528.

### The restart property (built here)
`TestNoCrashAndResumeEverDispatchAKeyOverTheBudgetOrAGrantTwice`: the #1080 script (8 rounds of ALLOW or ESCALATE, every receipt class, every verdict) plus a drawn crash (the nth state change is not written); `ResumeWrite` then continues from the stored state with the decision in force, on the same Record. Over both runs: (1) at most 2 dispatches for the key; (2) a grant the Record shows spent is never handed to the Executor again; (3) every execute after a dispatch follows NOT_ACHIEVED or PARTIALLY_ACHIEVED; (4) a resume from RECOVERING or EVALUATING executes nothing (A1434). `recordedExecutor` answers as the Record would for a grant voided before (a replay, `execution/ledger/spend.go:27`) or refused for the budget.

No red: the property found no defect (the first draft's two failures were the doubles, which forgot a void across the crash; fixed in the double, not the code). The hand mutants are the evidence that it can fail.

### Adversarial QA
| mutant (in `orchestrator/runwrite.go`) | result |
|---|---|
| MA a resume from EVALUATING without holdOnly | caught by the new property only: "a resume from EVALUATING executed" |
| MB a resume from RECOVERING without holdOnly | caught by the new property only: "executed after ... whose verdict was" |
| MC a resume from PLANNED ignores the Journal | caught by the new property only: "handed to the Executor after the Record showed it spent" |
| MD a resume resets the budget and holdOnly | caught by the new property only |
| ME the budget off by one (`>` for `>=`) | caught by both properties: "3 dispatches for one key" |
| MF a resume from EXECUTING executes again | caught by the new property only |

Boundary: the crash point ranges over every state change (1 to 32), including before any decision (nothing is resumed) and after the end (no crash). 20,000 checks locally, green. Try-to-break: a voided grant handed over again on a PLANNED resume is a replay in the ledger, not a dispatch; recorded as the documented arrow, not a defect.

### Session summary
- What changed (PR links): `orchestrator/runwrite_budget_restart_property_test.go`; this section.
- Why: A1477 rule 1; the done_when property did not cover a crash and a resume, which #1528 extends to RECOVERING and EVALUATING.
- Risks, and how they are contained: tests only; no production code.
- Tests added (REQ-RCV-003, REQ-RCV-002, REQ-RCV-001; INV-03, INV-07, INV-17, AGENT-08): one property.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none; stops D-1, D-2, D-4 below.

### Pre-work for the next agent
- Exact next step: a test in `cmd/core` (real Postgres, the #1528 rig) that runs the real runner and ledger through two NOT_ACHIEVED rounds and applies `CheckBudget` and `CheckRetryOrder` to the Record it wrote.
- Open questions (owner): D-1 what the evidence packet is and who builds it (Architect); D-2 whether Trust's missing §30.2 rows (POSTCONDITION_UNVERIFIED to ESCALATE with an alert; no ALLOW after ACHIEVED on a new turn) are RCV-02's or RCV-01's (Architect); D-4 an "acknowledged, nothing created" mock-case effect (a fault-plan contract change, AGENT-15) or a ruling on what proves US-16 (Architect, IL).
- Files to read first: `orchestrator/runwrite.go:96` (`ResumeWrite`), `orchestrator/runwrite_budget_property_test.go`.
- Do not touch: `PERDMaxDispatchesPerKey` (AGENT-16).

## Session 2026-12-18 17:58 WAT · RCV-02 · the Record checkers on the real Record (Voice Engineer)
- What changed: `services/core/cmd/core/rcv02_record_checkers_test.go` (tests only). `CheckBudget` and `CheckRetryOrder` applied to the chain the real runner, controller and ledger of the #1528 rig wrote, read through `record_read_chain_t` as `record_read`, for a lost reply found by key (COMPLETED) and an UNKNOWN verdict handed off (governed ESCALATE): no violation, one DISPATCH_ATTEMPTED of attempt 1. A copy of the real dispatch with attempt 2 after every row gives one retry-order violation; a third copy gives one BUDGET_EXCEEDED at count 3. So the checkers read the real payloads (`capability`, `target_ref`, `attempt`), not only their own test shapes.
- No red: no defect found. Hand mutants of `execution/recovery`: the key read from a wrong member, the attempt read from a wrong member, the budget off by one: caught (3 of 3).
- Not built: NOT_ACHIEVED rounds on this rig. The rig's write is governed, and the slot refuses a second dispatch while the first is unresolved (A1437), so two dispatches of one key cannot happen here; the restart property covers the budget on the runner.

## Session 2026-12-19 09:55 WAT · RCV-02 · D-1 built as a projection; the US-16 name corrected (A1549), Voice Engineer

### Session summary
- What changed (PR links): [noema#1543](https://github.com/Noemai-org/noema/pull/1543), commit `5e6a30de7` (D-1, tests only). The rename went first into this PR as `5f475b001`. `core-frozen-diff` failed it there: `adapters/outcome_e2e` counts as a connector (A1169), and a connector change may not touch the core in the same PR (A1053). It is reverted here (`5018f6bed`) and stands alone, unchanged, in [noema#1569](https://github.com/Noemai-org/noema/pull/1569).
- Why: A1549. D-1: the evidence packet is a read-only projection of the Record by correlation ID, with no new store. `cmd/core/rcv02_evidence_packet_test.go` runs the real runner to a governed ESCALATE (an unknown verdict handed off, A1436) and asks `reconstruct.BuildWith(..., Options{Payloads: true})` for the correlation. It checks that the packet's chain is verified, that it holds every RECEIPT, VERDICT and VERIFICATION_READ the Record holds for the correlation, each with its contract payload, with nothing dropped or omitted, and that building the packet appends nothing. The test named US-16 (`us06_test.go:217`) proved EC-E02 (VERIFIED_ABSENT), so it moves to `adapters/outcome_e2e/ec_e02_test.go` as `TestEC02TheWriteNeverCommittedSoOutcomeVerifiesItAbsent`, with no assertion changed.
- Red first: D-1 proves code that already exists (`record/reconstruct`, REC-19), so no red exists without a code change. The hand mutants stand in for it, all caught (FAIL):
  - M1: payloads off;
  - M2: the build drops RECEIPT rows (`build.go`);
  - M3: `payloadEntry` refuses VERIFICATION_READ.
- Risks, and how they are contained: none in production code. The packet is a read in a REPEATABLE READ, read-only transaction through `record_read_chain_t`.
- Tests added: REQ-RCV-003 (the evidence packet), EC-E02 (a rename only). Regression cases: none (no defect). Debt: none. Conflicts: none.
- Not done, and whose it is:
  - D-2: Trust's §30.2 row (C1, after GW1; A1549).
  - D-4: the mock-case "acknowledged, nothing created" fault effect (IL; A1549). US-16 still has no end-to-end proof until D-4 lands.
  - Delivery of the RecoveryRequest is not claimed (A1433).

### Pre-work for the next agent
- Exact next step: once IL's effect lands, add the US-16 end-to-end test (NOT_ACHIEVED with POSTCONDITION_UNVERIFIED, a RecoveryRequest recorded, no completion claim). Once C1's row lands, assert it on the real runner.
- Open questions (owner): none new.
- Files to read first: `cmd/core/rcv02_evidence_packet_test.go`, `adapters/outcome_e2e/ec_e02_test.go`, `record/reconstruct/build.go`.
- Do not touch: `record/reconstruct` production code (REC-19's).

# Session 2026-12-24 · RCV-02 · G2

## Session summary
- What changed (PR links): noema#1659. (1) The branch now holds the commits of noema#1543: its base branch had already merged, so it could no longer reach `main` alone (the A941 case); noema#1543 can be closed once this merges. (2) `outcome/store/store.go`: an outcome nobody could prove raises the operator alert the Record already names, `OPS_ALERT_RAISED`, in the verdict's transaction. (3) Two tests in `cmd/core/rcv02_postcondition_test.go`: the alert end to end, and the property that a lying target is never sent the write again.
- Why: A1954 (an acknowledged write with no effect is handed off and never resent) and A1964 (unproved outcomes use the existing operator alert).
- Risks, and how they are contained: a second alert for one verdict: the verdict is stored once per receipt, so a redelivery or a concurrent verification writes none (tested). A handoff writer that raises its own `OPS_ALERT_RAISED` (`feat/EXE-18-handoff-delivery`) may alert for the same failed delivery: two alerts about two objects, never a missing one.
- Tests added (REQ, INV, US or EC IDs): `outcome/store/ops_alert_test.go` (REQ-VER-001, REQ-VER-003, EC-E16, PERD 30.2); `cmd/core/rcv02_postcondition_test.go` (REQ-RCV-001, REQ-RCV-002, REQ-RCV-003, INV-03, AGENT-08). Two exact event lists in `flow_test.go` gained the alert after UNKNOWN; no assertion was removed.
- Regression cases added: none.
- Debt entries: none. DEBT-60 (the cost of the whole-chain read) covers the second read below.
- Conflicts raised: none. The CONFLICT of 23 December is closed by A1954: the PERD row stands, ESCALATE and never a new grant.

## Audit
| done_when item | what `main` satisfied | what this adds | what is missing |
|---|---|---|---|
| "property test: no third dispatch ever" | `orchestrator/runwrite_budget_property_test.go`; the database budget (`execution/ledger/budget_test.go`) | the same with a crash and a resume (`runwrite_budget_restart_property_test.go`); with a lying target and a Trust that always allows, not even a second dispatch (`TestRCV02ALyingTargetAnAllowingTrustAndEveryRestartNeverSendTheWriteAgain`, PostgreSQL) | nothing |
| "US-16 passes" | the verifier's verdict, in memory | the real runner, controller, ledger, verifier and store on PostgreSQL with a target that acknowledges and does nothing: no claim, one dispatch, one recovery request, one alert, a handoff (`TestRCV02A1964TheLyingTargetRaisesOneOperatorAlertThatNamesTheVerdict`) | the handoff's own create write on the real mock case system is a separate, stacked, test-only pull request (`test/RCV-02-us16`), because a connector file and a core file may not change together (A1053). The benchmark fault (D-4) is IL's |
| PERD 30.2: the alert, for POSTCONDITION_UNVERIFIED and for UNKNOWN | the event name, no writer | one writer | a recipient and a channel (OD-P-71, DEBT-02) |

## The reviewer's conditions (SR2)
1. The conflict: closed by A1954. 2. The alert: built (A1964). 3. US-16: above. 4. The owner: G2 (A1947).
5. The second whole-chain read for a key already dispatched: kept. It runs only for a key that has a dispatch, so never on a first write, and the second snapshot is never older than the first, so it can only add a reason to stop. One read for both answers would change the port and its three implementations for a path that ends with a person; DEBT-60 owns the cost.

Known and unchanged: `execution/recovery`'s `Handler`, which nothing composes in production, still accepts an ALLOW for this reason.

## QA
- Red first, seen failing locally, not in CI (nothing is pushed): `ops_alert_test.go:54: events = [VERIFICATION_READ VERIFICATION_READ VERDICT RECOVERY_REQUESTED]`, `ops_alert_test.go:80: operator alerts = 0, want 1`, `rcv02_postcondition_test.go:55: operator alerts 0, want 1`. The never-resent property passed at once: the governed write already behaved.
- Hand mutants of the alert, 5 of 5 killed: UNKNOWN only (`TestAnAcknowledgedWriteWithNoEffectRaisesOneOperatorAlert`); the lying target only (`TestAnUnknownOutcomeRaisesOneOperatorAlert`); every verdict that is not ACHIEVED (`TestAProvedOutcomeRaisesNoOperatorAlert`); a failed append ignored (`TestAFailedAlertAppendStoresNoVerdict`); an alert that names something else than the verdict (`TestAnAcknowledgedWriteWithNoEffectRaisesOneOperatorAlert`).
- Faults: each of the five appends fails in turn and nothing is stored; six verifications at once give one alert.
- Run and passing: `cmd/core`, `adapters/outcome_e2e`, `record/...`, `orchestrator/...`, `outcome/...` on PostgreSQL; vet, gofmt, the lint script, the neutrality guard, the pack-id guard. gitleaks: clean over the range. Not run: the full CI.

## Pre-work for the next agent
- Exact next step: push, read the red and the green in CI, close noema#1543 as contained here.
- Open questions (owner): the alert's recipient and channel (Architect; OD-P-71).
- Files to read first: `services/core/outcome/store/store.go` (`unproved`), `services/core/cmd/core/rcv02_postcondition_test.go`.
- Do not touch: the dispatch budget; the fault-plan contract (D-4, IL).

# Session 2026-12-24 · RCV-02 · G2 · US-16 on the real case system

## Session summary
- What changed (PR links): one test file, `services/core/adapters/outcome_e2e/us16_test.go`; stacked on noema#1659; not yet a pull request of its own.
- Why: "US-16 passes" needs an acknowledged create that created nothing where the core looks. A connector file may not change with the core (A1053), so it is separate.
- How: two real, SYNTHETIC case systems behind one address; the create goes to one and the reads to the other. Nothing is mocked and no fault effect is added.
- Risks, and how they are contained: tests only.
- Tests added (REQ, INV, US or EC IDs): `TestUS16AnAcknowledgedCreateThatHoldsNothingIsNeverASuccessAndNeverResent` (US-16, REQ-VER-001, REQ-RCV-001, REQ-RCV-002, INV-04, AGENT-08, AGENT-21).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Audit
| done_when item | what the base satisfied | what this adds | what is missing |
|---|---|---|---|
| "US-16 passes" | the governed write (`cmd/core/rcv02_postcondition_test.go`) | the handoff's create: ACKNOWLEDGED, then NOT_ACHIEVED with POSTCONDITION_UNVERIFIED; one recovery request; one operator alert that names the verdict; no second create after a second verification and a second delivery of the spent grant | the benchmark's own case: its fault (D-4) is IL's. Trust is this harness's stand-in; the real Trust answers in `cmd/core` |

## QA
- No red: the behaviour is in the base. The base without its last commit has no alert and fails the event list.
- Replay: the receipt verified twice, the spent grant delivered twice. Tenant and identity: unchanged by this file.
- Hand mutant: the alert switched off in `outcome/store/store.go`: this test fails. gitleaks: clean over the range. Not run: the full CI.

## Pre-work for the next agent
- Exact next step: open it stacked on noema#1659.
- Open questions (owner): D-4, the benchmark fault (IL).
- Files to read first: `services/core/adapters/outcome_e2e/us16_test.go`.
- Do not touch: the fault-plan contract.
# Session 2026-12-25 00:40 WAT · RCV-02 · G2 (never resent, in any conversation)

## Session summary
- What changed: `KeyDispatches.PostconditionUnverified` looks in every correlation of the tenant for a write of the same capability and target that the target acknowledged and did not make. Before, it looked in the asking correlation only.
- Why: found by G2's adversarial review. A1954 says such a write is handed off and never resent. A follow-up or a new conversation about the same target has a new correlation, so the same write could be granted again to a target that had already lied about it.
- Reading, for the Architect to confirm (AGENT-20, the safer one): PERD's dispatch key (A3) has the correlation in it, and the dispatch budget stays per correlation. A1954's "never resent" is read as tenant, capability and target. The effect is that a person handles every later request for that write; nothing lifts it automatically.
- Risks, and how they are contained: a verdict of another correlation counts only when its reason, receipt, grant, capability and target are all read. A doubtful one counts in its own correlation only, as before, so one unreadable event cannot stop a tenant.
- Tests added (A1954, REQ-RCV-001): one assertion added to `TestA1549AnAcknowledgedDispatchWithNoEffectIsFoundForItsOwnKeyOnly`; the clause that said another correlation is not covered is replaced by it (the ruling changed the behaviour), and two clauses are added for another target and another capability there.
- Hand mutants, four, each caught: other correlations not read; doubt not counted in its own correlation; a doubtful reason counted elsewhere; an untraceable verdict counted elsewhere.
- Regression cases added: `services/core/orchestrator/portadapters/trustpg/postcondition_test.go`. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of this push (Trust's fact, non-test logic).
- Open questions (owner): the reading above (Architect).
- Files to read first: `postcondition.go`.
- Do not touch: the dispatch budget's key (migration 0023).

# Session 2026-12-25 10:35 WAT · RCV-02, OBS-04 · G2 · a handoff's verdict is about no write (SR and SR2 on noema#1830)

## Session summary
- What was wrong: Outcome writes a VERDICT when a person opens a handoff. It names the handoff and no receipt. `PostconditionUnverified` read it as a doubtful verdict on a receipt, so a valid write later in the same conversation went to a person. The correlation check (`platform/telemetry/corrcheck`, used by tests only today) read it as a broken link, and as the verdict that a completed case needs.
- What changed: both readers use `chain.Row.AboutHandoff`, as the recovery order, the slot settlement and the completeness check did already.
- Tests added (REQ-RCV-001, REQ-AUD-004; INV-04): `TestTheVerdictOnAHandoffIsNoVerdictOnAWrite`, `TestTheVerdictOnAHandoffIsNoBrokenLinkAndNoVerdictOnAWrite`; both seen failing first, locally. They hold too that a handoff's verdict hides no unverified write, and that the same payload under another reference still counts.
- Also fixed: since the RES-04 test of A2153, the US-18 rig and one EDG-02 test each made a login of the same name, so that test failed. The rig now has one login that reads the Record.
- Regression cases added: the two tests above. Debt entries: none. Conflicts raised: none.

# Session 2026-12-25 16:04 WAT · RCV-02 (A2209, EL's first finding on noema#1659; A1954)

## Session summary
- What changed: what Trust is told about a write (how often it was sent, and whether the target acknowledged it and never made it) comes from one reading of the Record, for every conversation.
- Why: EL found that the whole Record is read twice for one answer. While fixing that, G2 found a defect of its own: the reader looked in every conversation, but the adapter in front of it asked only when this conversation had already sent the write. So a new conversation was not told, and could send again a write that A1954 says is never sent again. The session of 24 December said this was closed; it was not.
- Risks, and how they are contained: a new conversation about such a target and capability now always goes to a person. That is what A1954 asks for.
- Tests added: `TestA1954ANewConversationIsToldOfTheWriteThatWasNeverMade` (REQ-RCV-001, INV-07, AGENT-08), through the real adapter and the real Record. `TestA1549AFailedReadIsAnErrorAndAKeyNeverDispatchedCarriesAnEarlierWrite` was `…IsNotAsked`: it stated the gap as the rule, and now states the rule.
- Regression cases added: the same tests.
- Debt entries: DEBT-60 stays: each decision still reads the tenant's whole chain once, and no time was measured against the PERD 47 budget.
- Conflicts raised: none.
- Red: `ced97b8cb`, seen failing locally only; green: `cd6423f20`.

## Pre-work for the next agent
- Exact next step: SR reads `orchestrator/portadapters/trust/dispatches.go` and `trustpg/dispatches.go` again.
- Open questions (owner): the reason on the decision is the generic INSUFFICIENT_EVIDENCE; a code of its own is a contract change (Architect).
- Files to read first: `orchestrator/portadapters/trustpg/postcondition.go`.
- Do not touch: the dispatch budget (A153).
