# Runbook: Failure modes of the write path

Date: 2026-12-22 · Owner: EL (plan task OPS-06) · Task: PLT-12 (REQ-TST-007, REQ-TST-008, REQ-OPS-002; INV-03, INV-04, INV-07; AGENT-07, AGENT-08, AGENT-21) · Last tested: 2026-12-22, by the tests named in each entry (sandbox, synthetic data, a real PostgreSQL and the real `mock-ledger` target)

## Purpose

For each failure that the plan names, what the system does by itself, what the operator can see, what the operator does, and which test shows it. The rule behind every entry: a timeout, a 5xx or silence is `OUTCOME_UNKNOWN`, never a success and never a reason to write again (INV-07, AGENT-07); a spent grant is never dispatched again (AGENT-08); the Record comes first, so a write that cannot be recorded is not made (PERD 32.4, EC-E16); and an HTTP 200 is not an outcome (AGENT-21).

## When to use

An alert, a stuck write, a `record-verify` finding, an incident that `docs/runbooks/incident-triage.md` of the `docs` repository classifies, or a drill.

## Preconditions

Read access to the Record and to the tables named below as an administrator or as the verification login (a read of `record_event` needs one of them: no tenant's own login can read the table). The operator's route to the kill switch (`cmd/ops`, mutual TLS) exists in code and is not yet in the core image (`services/core/cmd/ops/README.md`).

## How to read the Record

Every entry names Record events (`event_type`). An administrator reads them with `SELECT seq, event_type, object_ref FROM record_event WHERE tenant_id = '<tenant>' ORDER BY seq`; a tenant's reconstruction of one write is `record/reconstruct`. A receipt is a row of `execution_receipt` (`execution_state`: `ACKNOWLEDGED`, `OUTCOME_UNKNOWN`, `REJECTED_BY_TARGET`, and so on). A write the Outcome verifier could not confirm leaves an open row of `recovery_request`.

## Entries

### 1. Database unavailable before the spend

- **By itself:** `Controller.Execute` returns an error. Nothing is spent, nothing is dispatched, nothing is recorded: the Record has no new `GRANT_SPENT`, `DISPATCH_ATTEMPTED` or `RECEIPT`.
- **Operator sees:** errors from the core's database calls; no new Record events for the write.
- **Operator does:** restore the database. The same grant, still unspent and unexpired, runs once when it is presented again (a new grant is not needed and not wanted). Do not issue a second grant for the same write while the first can still run.
- **Tested by:** `TestADatabaseFailureBeforeTheSpendDispatchesNothingAndTheGrantRunsOnceWhenTheDatabaseIsBack` (the server refuses the execution power's login and ends its sessions). Not covered: a database that answers slowly or half the time.

### 2. Database lost after the dispatch, before the receipt

- **By itself:** the target holds the case. The Record holds `GRANT_SPENT` and `DISPATCH_ATTEMPTED` and no `RECEIPT` for the grant. `Controller.Execute` returned an error and does not retry.
- **Operator sees:** a spent grant with no receipt: `SELECT gs.grant_id FROM grant_spend gs LEFT JOIN execution_receipt r ON r.grant_id = gs.grant_id WHERE r.grant_id IS NULL`.
- **Operator does:** never issue a new grant for the write. The sweeper (`Controller.Recover`) writes the `OUTCOME_UNKNOWN` receipt without dispatching; Outcome then verifies by the idempotency key and finds the case (`ACHIEVED`). **No code outside tests calls `Controller.Recover` at the commit this runbook was written at** (`grep` over `services/core`: its only callers are tests; `orchestrator/recovery` is a different, investigation-level activity: it resumes a stopped investigation from the Record and does not write a receipt). Until a caller is built, this step has no operator command and no schedule; it is raised in `status/PLT-12.md` as a finding for the Founder and EL (who calls it, and at what interval, is a setting no one has chosen).
- **Tested by:** `TestADatabaseFailureAfterTheDispatchLeavesNoReceiptAndRecoveryNeverDispatchesAgain`. See also `TestCrashMatrix`.

### 3. Record store not answering

- **By itself:** the spend's `GRANT_SPENT` append waits until the caller's deadline and fails. The write is stopped before the spend: nothing is spent, nothing is dispatched. The Record holds the `REVALIDATION_PASSED` of the attempt and no `GRANT_SPENT`.
- **Operator sees:** timeouts on writes; the target receives nothing.
- **Operator does:** bring the Record store back. The same grant then runs once. The test stalls the store with a table lock held by another session; the operator's tools for finding and ending a real stall are the database's own and were not exercised.
- **Tested by:** `TestARecordStoreThatStopsAnsweringStopsTheWriteBeforeTheSpendAndNothingIsDispatched`; the older `TestAFailedRecordAppendFailsTheSpend` (an injected ID failure) and `TestAFailedAppendLeavesTheSwitchAsItWas` (the kill switch's own append).

### 4. The target fails before the dispatch (the revalidation read of E7)

- **By itself:** the grant is voided (`GRANT_VOIDED`, reason `REVALIDATION_UNAVAILABLE`); nothing is spent or dispatched; the voided grant never runs again; the ledger raises a recovery request for a voided grant (`TestAVoidGrantRaisesOneRecoveryRequestAndNeverDispatches`).
- **Operator sees:** `GRANT_VOIDED` with that reason; no `GRANT_SPENT`.
- **Operator does:** nothing to the voided grant. When the target is back, Trust issues a new grant, which writes once.
- **Tested by:** `TestAConnectorThatFailsBeforeTheDispatchVoidsTheGrantAndNothingIsWritten` (the target answers 503 to the read).

### 5. The connector's credential is revoked at the target

- **Before the spend (E7 refused):** as entry 4; the target answers 401 and the grant is voided. `TestARevokedConnectorCredentialVoidsTheGrantAtRevalidationAndNothingIsWritten`.
- **Between the spend and the write:** the grant is spent; the target refuses the write (`REJECTED_BY_TARGET`, transport `REJECTED_4XX`) and holds nothing; the spent grant is never dispatched again (a presentation is a replay or a void); Outcome verifies by key: `NOT_ACHIEVED`, one open `recovery_request`. A new grant, once the credential is replaced, writes once. `TestAConnectorCredentialRevokedBetweenTheSpendAndTheWriteWritesNothingAndTheGrantIsNeverRetried`.
- **Operator does:** replace the credential. How is not specified here: the file-mounted secrets are replaced as `docs/runbooks/key-rotation.md` of the `docs` repository describes for the grant keys, and a rotation of the case connector's own credential has no tested procedure.
- **Also covered by older tests:** a receipt signed by a key that is wrong, unknown or revoked is never proof (`TestAReceiptThatDoesNotVerifyIsNeverProof`, `TestAWrongOrUnknownOrRevokedKeyIsInvalid`); a revoked Record signing key's later events are reported untrusted (`TestARevokedKeysLaterEventsAreReportedUntrusted`).

### 6. Timeout after the dispatch, and the target commits but the response is lost

- **By itself:** the receipt is `OUTCOME_UNKNOWN`. The write is never retried blind. Outcome reads the target by the idempotency key: the case is there (`ACHIEVED`) or it is not (`NOT_ACHIEVED` with a recovery request, after which a new grant, with the same key, makes the second dispatch).
- **Operator sees:** a receipt in state `OUTCOME_UNKNOWN`, then a `VERDICT`.
- **Operator does:** nothing, unless the verdict is `UNKNOWN` (the target could not be read), which is a person's.
- **Tested by:** `TestUS06TheTargetCommitsAndTheResponseIsLostThenOutcomeFindsTheCaseByKey`, `TestEC02TheWriteNeverCommittedSoOutcomeVerifiesItAbsent`, `TestRunWriteAfterALostReplyVerifiesByKeyAndNeverDispatchesTwice`, `TestRunWriteRecoversAfterAWriteThatNeverCommittedUnderTheSameKey`, `TestCrashMatrix` (the target commits and the reply is lost, killed at the dispatch).

### 7. Process crash

- **By itself:** a core killed at any boundary leaves the Record as it was committed; nothing is dispatched twice. Before the spend commits the grant is unspent and runs once; after it, the grant is spent and never dispatched again, and the dead attempt needs the sweeper (entry 2).
- **Tested by:** `TestCrashMatrix` (SIGKILL at the spend, after the spend, after the dispatch, with the reply lost, before and inside the receipt transaction, and after the receipt), `TestExactlyOneEffectForEveryCrashPointAndEveryFault`, `TestACrashAtEachBoundaryResumesFromTheRecordAndNeverDispatchesTwice`. Not covered: the crash point "after verify, before the note", which has no hook (`adapters/outcome_e2e/README.md`).

### 8. Duplicate delivery

- **By itself:** a grant presented twice, or at once, is spent once (`TestHundredConcurrentExecutesOfOneGrantDispatchOnce`, `TestTwoResumesAtOnceDispatchTheGrantOnce`); a verification delivered twice returns the stored verdict (`TestUS06TheTargetCommitsAndTheResponseIsLostThenOutcomeFindsTheCaseByKey`, its second delivery); an outbox event whose delivery was not marked is delivered again with the same key (`TestAKillAfterDeliveryAndBeforeTheMarkDeliversTheEventAgain`).
- **Operator does:** nothing.

### 9. Delayed read-back

- **By itself:** a read-back that has not answered by the delivery's deadline ends the delivery with an error. No verdict is stored, no recovery request is opened, and no verdict of success or of absence is given. The delivery is made again with the same verification, and when the target answers it finds the case by key. A read that fails once is retried after a simulated backoff (`TestAReadThatFailsOnceIsRetriedAndStillAchieves`). An effect that appears late after a remedy is caught by the post-remedy watch (`TestTheOriginalsLateSuccessBeforeTheWatchOpensIsCaughtByTheFirstReadAndTheRoomIsNeverReleased`).
- **Operator sees:** an `outcome.verify` outbox event that stays pending; no `VERDICT`.
- **Operator does:** nothing while the target is slow. If it stays pending, the target's read path is the problem.
- **Tested by:** `TestAReadBackThatIsSlowerThanTheDeadlineIsNeitherSuccessNorAbsenceAndTheNextDeliveryFindsTheCase`.

### 10. Restart after a deployment

- **By itself:** a new release starts with no memory. A write the old release left dispatched without a receipt is closed by the sweeper (entry 2) without dispatching, and Outcome verifies it by key. A grant that waits for the same write is refused because the case now exists (`GRANT_VOIDED`, `STATE_CHANGED`). The target ends with one case.
- **A program rolled back to an older image** against a schema that has moved on is refused by the migration runner and changes nothing. The operator sees: `db: migration 0070_outcome_reads_intent_subject_ref.sql was applied but its file is gone: migrations are forward-only` (the file named is the newest the older image lacks). The way back is a restore ([backup-and-restore](backup-and-restore.md)) or a new forward migration, never an edit. A policy release is rolled back by publishing the previous document as the next version; the downgrade is refused and the grants of the bad release are voided at E4 (`POLICY_SUPERSEDED`).
- **Tested by:** `TestARestartedReleaseFinishesWhatTheOldOneStartedAndRepeatsNothing`, `TestAnOlderProgramAgainstTheNewerMigratedSchemaIsRefusedAndTheDatabaseIsUnchanged`, `TestARolledBackPolicyReleaseVoidsTheBadReleasesGrantsAndTheRolledBackReleaseWrites`.

### 11. Partial dependency failure (the target's write path is down, its read path is up)

- **By itself:** the 503 on the create is `OUTCOME_UNKNOWN`; the write is not retried blind; Outcome reads by key and finds nothing: `NOT_ACHIEVED` (`VERIFIED_ABSENT`) with one open recovery request. A new grant, once the write path is back, writes once.
- **Operator sees:** a receipt `OUTCOME_UNKNOWN`, a `VERDICT` of `NOT_ACHIEVED`, an open `recovery_request`.
- **Operator does:** wait for the target; Trust decides the new grant (recovery is bounded by the dispatch budget per key, `TestAnExhaustedRecoveryBudgetNeverExecutesAgainAndEscalatesWhenTrustDoes`).
- **Tested by:** `TestATargetWhoseWritePathIsDownAndReadPathIsUpIsVerifiedByKeyAndNeverRetriedBlind`.

## Rollback or recovery

Each entry says what to do. A failed write is never repaired by editing the Record or a receipt, and a spent grant is never "unspent".

## Not covered

Real network faults between the services (the hostility proxy runs in the benchmark profile), Temporal, provider and speech failures, a failure of the core's mutual TLS, and the behaviour of the running core process as a whole (these tests drive the controller and verifier on the real database and target, as the composition does, but not the composed `cmd/core` binary).

## Source

`services/core/adapters/outcome_e2e/failure_named_test.go`, `failure_helpers_test.go`, `drills_test.go`; the existing tests named above; PERD 27 and 32.4; `status/PLT-12.md`.
