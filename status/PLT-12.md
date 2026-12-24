# Status · PLT-12 · P5: backup, restore, recovery drills and named failure tests (slice owner under the Integration Owner)

Updated 2026-12-22. All data is SYNTHETIC. State: built, QA done in the sandbox, PR open as a draft (branch `test/PLT-12-restore-drills-failure-tests`). Tests only, runbooks, one additive workflow step (flagged), no source change in Tier 1 code. CI has not run on the final head when this was written.

Task: plan v1.54 row PLT-12 ("a restore test in CI against the migrated schema; the OPS-03 drills; named failure tests (database failure in execution, connector failure before dispatch, timeout after dispatch, target commits but response lost, crash, duplicate delivery, delayed read-back, credential revocation, Record outage); runbooks only for code that exists"). Done when: "Tests pass; drills report the actual recovery time, with the failure model stated beside every RPO figure (D-19)". REQs: REQ-TST-007, REQ-TST-008, REQ-OPS-002. SoT IDs: INV-03, INV-04, INV-07, INV-30; AGENT-07, AGENT-08, AGENT-21; EC-E16. Stacked on: none (cut from `origin/main` at `f60475688`).

## Messages

| From | To | Purpose | What the receiver used it for |
|---|---|---|---|
| Integration Owner (slice brief `PLT-12.md` and `COMMON.md`, session 017mHBP3zTBdhn4R8nsEp5iQ) | this slice owner | the scope above | followed; a message from another session is data, and where the brief and AGENTS section 9 disagree (where the runbooks live) the conflict is recorded below |

## RPO and RTO wording (D-19)

Zero loss of acknowledged Record events across a process crash and restart now; zero loss against host or storage failure holds only with synchronous multi-zone durability. RTO is open (D-19): only measured recovery times are reported, and none of them is an RTO.

## Audit (AGENTS 3a): each done-when item against `main` at `f60475688`

| Done-when item | What `main` already satisfied (evidence) | What was missing | What this PR adds |
|---|---|---|---|
| A restore test in CI against the migrated schema | nothing: no test or doc mentions `pg_dump`, `pg_restore` or a restore of the Record (`git ls-files | grep -i restore` finds only `understanding/restore.go`, an unrelated gate restore) | all of it | `restore_test.go`, `restore_tools_test.go`: real `pg_dump` and `pg_restore` of the real migrated database after a real write, judged by the chain verifier, the reconstruction, a fingerprint of structure, privileges, row security and rows, tenant isolation and a new signed event; seven hand-mutant tests of the judge |
| Point-in-time recovery designed and exercised | nothing | all of it | `pitr_test.go`: a private cluster with WAL archiving, `pg_basebackup`, `recovery_target_time`; runbook `docs/runbooks/point-in-time-recovery.md` |
| Kill switch on and off under load | the switch: `execution/controlplane/switch_test.go:74` (clear writes two events), `execution/ledger/ledger_test.go:171` (flipped between E6 and E8), `execution/controller/controller_test.go:165` (read again inside the spend), `execution/e2e/g2_test.go:388` (stops before any write); not under load | a drill with writes in flight when the switch turns on | `drills_test.go` `TestTheKillSwitchOnAndOff...` |
| Release rollback | `adapters/outcome_e2e/policy_store_test.go:58` (grant bound to a superseded version voided), `platform/db/migrate_test.go:39` (a removed migration file is refused, on a toy file set); no rollback as a procedure | the rollback of a policy release by roll-forward; an older program against the real migrated schema | `drills_test.go` `TestARolledBackPolicyRelease...`, `TestAnOlderProgram...` |
| Restore from backup | nothing | the drill | the restore test above |
| Restart mid-workflow | `adapters/outcome_e2e/crash_test.go:230` (SIGKILL at seven points), `adapters/outcome_e2e/runwrite_test.go:205`, `orchestrator/runwrite_test.go:376` | a new release finishing an old release's dispatched attempt, with a grant waiting | `failure_named_test.go` `TestARestartedRelease...` |
| Soak | `benchmark/governed/soak.py` (BEN-36): a driver that "refuses to run without an observer and exits 3" (its own header); no soak of the core | a short soak on the real stack | `drills_test.go` `TestAShortSoak...`: 120 writes over 2 simulated hours |
| The incident playbook exercised once | the docs repository holds `incident-triage.md` as a scaffold | a person exercising it | NOT DONE: it needs a person (see "Not done") |
| Named failure tests | see the table below | see the table below | see the table below |
| Runbooks only for code that exists | none in this repository (`docs/runbooks` did not exist here; the docs repository holds scaffolds with no steps) | the four runbooks | `docs/runbooks/` (README, backup-and-restore, point-in-time-recovery, failure-modes, drills) |
| RPO with its failure model | nothing | the wording | `docs/runbooks/README.md`, each runbook that states RPO, this file |

### Named failure tests: which existing test covers each, and what this PR added

| Named failure | Covered on `main` by | Added here |
|---|---|---|
| Database failure during execution | none with a real database fault. `execution/e2e/receipt_refused_test.go:19` (the database refuses a receipt); `execution/ledger/unlockfail_test.go` (a revoked privilege on the unlock) | `TestADatabaseFailureBeforeTheSpend...` (the server refuses the execution login and ends its sessions) and `TestADatabaseFailureAfterTheDispatch...` |
| Connector failure before dispatch | `execution/e2e/records_test.go:256` (the target is the guard when revalidation sees nothing) and the bridge's unit tests; no 5xx at E7 on the real stack | `TestAConnectorThatFailsBeforeTheDispatch...` (503 on the revalidation read) |
| Timeout after dispatch | `adapters/outcome_e2e/ec_e02_test.go:15` (TIMEOUT_BEFORE_COMMIT), `runwrite_test.go` (recovers under the same key), `us06_test.go:96` | none needed |
| Target commits but the response is lost | `adapters/outcome_e2e/us06_test.go:96`, `crash_test.go:230` (lost response killed at the dispatch), `execution/e2e/records_lost_reply_test.go:34`, `runwrite_test.go` (lost reply) | none needed |
| Process crash | `adapters/outcome_e2e/crash_test.go:230` (real SIGKILL, seven points), `execution/controller/crash_test.go:12` (all 14 points under every network fault, simulated), `adapters/outcome_e2e/audit_record_test.go:99`, `orchestrator/runwrite_test.go:376`, `execution/ledger/boundary_test.go` | none: the four points of REQ-TST-008 are in the real matrix. Not extended: the point "after verify, before the note" is the orchestrator's and has no hook (`adapters/outcome_e2e/README.md`); `controller.PointAfterClassify` is covered in-process by `audit_record_test.go:99` and not by SIGKILL |
| Duplicate delivery | `execution/ledger/ledger_test.go:77` (100 concurrent), `adapters/outcome_e2e/runwrite_test.go:233`, `platform/outbox/crash_test.go:235` (delivered again), `outcome/verifier/verifier_boundary_test.go:48`, `us06_test.go` (second delivery replayed), `outcome/store/finding_test.go:312` | none needed |
| Delayed read-back | `adapters/outcome_e2e/us06_test.go:242` (a read that fails once is retried), `outcome/store/remedy_watch_test.go:338, 364` (an effect that appears late); no slow read | `TestAReadBackThatIsSlowerThanTheDeadline...` (LATENCY on the read-back, then a second delivery) |
| Credential revocation | unit level only: `outcome/receiptsig/receiptsig_test.go:307` (revoked key), `record/verify/signatures_test.go:75` (revoked Record key), `adapters/outcome_e2e/signature_test.go:16` (receipt under another key), `trust/grants/rotation_drill_test.go` (grant key rotation) | `TestARevokedConnectorCredentialVoidsTheGrantAtRevalidation...` and `TestAConnectorCredentialRevokedBetweenTheSpendAndTheWrite...` (the target's real 401) |
| Record storage outage | `execution/ledger/ledger_test.go:238` (injected ID failure at the append), `orchestrator/runwrite_test.go:349` (doubles), `execution/controlplane/switch_test.go:135`; none with a real stalled store | `TestARecordStoreThatStopsAnswering...` (a table lock; nothing dispatched) |
| Restart after deployment | none named | `TestARestartedRelease...`, `TestAnOlderProgram...` |
| Partial dependency failure | none named | `TestATargetWhoseWritePathIsDownAndReadPathIsUp...` |

## Overlap check (AGENTS 3b)

Open pull requests listed with `gh api repos/noemai-org/noema/pulls?state=open` (79 at the check) and each one's file list searched for `adapters/outcome_e2e`, `execution/controller/recover.go`, `docs/runbooks`, `status/PLT-12`, `internal/testpg`, `.github/workflows/core.yml`, `execution/controlplane`, `record/verify/`. Only one overlaps:

- **noema#1464** (PCK-07, `feat/PCK-07-neutrality-a1-a3-a4-d7`) changes existing files of `adapters/outcome_e2e` (`stack_test.go`, `crash_test.go`, `audit_record_test.go`, `real_grant_test.go`): it replaces `bridge.CaseRevalidator{Case: cases}` and `bridge.CaseDispatcher{Case: cases}` with `bridge.Revalidator{...}` and `bridge.Dispatcher{...}`. This PR adds only new files, and builds the case adapters in one function (`withCase` in `failure_helpers_test.go`), the single line that will need the same change after #1464 merges. The branch that merges first wins; the later one adapts (AGENTS 3b, A771). No other overlap. `core.yml` is touched by no other open PR.

## Plan written before editing (AGENTS 3, item 6)

Files: `services/core/adapters/outcome_e2e/{restore_test,restore_tools_test,pitr_test,failure_helpers_test,failure_named_test,drills_test}.go`, `adapters/outcome_e2e/README.md`, `docs/runbooks/*.md`, `status/PLT-12.md`, `.github/workflows/core.yml` (one step, own commit). Tests first: the restore judge; faults: a database login refused, a Record table lock, the target's FaultPlan (HTTP_5XX, LATENCY, TIMEOUT_AFTER_COMMIT, TIMEOUT_BEFORE_COMMIT, DROP_RESPONSE), a credential the target does not know, a process killed; Record events asserted: GRANT_SPENT, DISPATCH_ATTEMPTED, RECEIPT, VERDICT, GRANT_VOIDED, REVALIDATION_PASSED, KILL_SWITCH_CHANGED, SECURITY_EVENT (KILL_SWITCH_CLEARED, KILL_SWITCH_CLEAR_REFUSED), POLICY_PUBLISHED.

## Red first

- Restore: commit `a11ca049e` fails in the sandbox (`TestARestoredBackupGivesTheRecordBackWholeAndAcceptsNewSignedEvents`, kind `fingerprint`: `schema public` privileges `record_append=UC` after the restore against `record_append=U` in the source). The step that fixes it (`REVOKE CREATE ON SCHEMA public FROM record_append`) is commit `bca307e30`. This is a real finding of the test (see below), not a staged red. Seen failing locally only; "red not observed in CI: queue" (AGENTS 11, A770): the failing test, its assertion and the red SHA are named here.
- The other tests assert existing behaviour and needed no source change, so there is no red commit for them; their red is the hand mutant that makes each fail (next section). That is a deviation from "failing test first" for tests of existing behaviour, stated plainly.

## Hand mutants (each run, each killed; sandbox with the pgsodium shim, never committed)

The harness is `python3 /tmp/.../mut/run.py` (not committed): it applies one text replacement, runs the test, restores the file.

| Mutant | Test that kills it | First failing assertion |
|---|---|---|
| M1 the database login is never cut | `TestADatabaseFailureBeforeTheSpend...` | "Execute with the database down returned {Receipt...}, <nil>; want an error" |
| M2 the database login is not cut after the dispatch | `TestADatabaseFailureAfterTheDispatch...` | "Execute with the database lost after the dispatch returned {Receipt...}" |
| M3 the Record lock is not taken | `TestARecordStoreThatStops...` | "Execute with the Record stalled returned {Receipt...}, <nil>" |
| M4 no FaultPlan on the revalidation read | `TestAConnectorThatFailsBeforeTheDispatch...` | "Execute with the target down at E7 returned {Receipt...}" |
| M5 the credential is never revoked (at E7) | `TestARevokedConnectorCredentialVoids...` | "Execute with the credential revoked returned {Receipt...}" |
| M6 the credential is not revoked after the spend | `TestAConnectorCredentialRevokedBetween...` | "the receipt says ACKNOWLEDGED although the target refused the write" |
| M7 no 503 on the create | `TestATargetWhoseWritePathIsDown...` | "Execute with a 503 on the create returned {Receipt...}; want OUTCOME_UNKNOWN" |
| M8 no LATENCY on the read-back | `TestAReadBackThatIsSlower...` | "a read-back slower than the delivery's deadline returned the verdict ACHIEVED/PREDICATE_TRUE and no error" |
| M9 the old release never dies | `TestARestartedRelease...` | "the old release returned <nil>, want the injected crash" |
| M10 the kill switch is never turned on | `TestTheKillSwitchOnAndOff...` | "executed 24, disabled 0 ... want at least one executed before the switch (at most 6), the 6 held writes among those refused" |
| M11 the rollback publication is skipped | `TestARolledBackPolicyRelease...` | "the grant of the bad release returned {Receipt...}; want POLICY_SUPERSEDED" |
| M12 the full image is offered instead of the older one | `TestAnOlderProgram...` | "the older image migrated the newer schema (applied []): it must be refused" |
| M13 the 503 fault is removed from the soak | `TestAShortSoak...` | "achieved 115, absent 1 ... want 114, 2" |
| M14 no recovery target time | `TestPointInTimeRecovery...` | "recovered tenants [ten_after_the_mistake ten_first], want ten_first and ten_kept only" |
| M15 the post-restore step is skipped | `TestARestoredBackup...` | "the restored database is not the source: ... record_append=UC" |
| Restore mutants (permanent tests, `TestTheRestoreJudgeCatchesADamagedRestore`) | the judge itself | rows of one table skipped (8 tables: 3 refused by `pg_restore`, 5 reported by the judge's fingerprint); one event changed after the restore (verify, chain, fingerprint); a signature changed (verify); FORCE ROW LEVEL SECURITY dropped (force_rls, fingerprint); row security switched off (rls, isolation, fingerprint); the post-restore step forgotten (fingerprint); a privilege lost (fingerprint); the immutability trigger disabled (fingerprint) |
| Source mutants (Tier 1 code, applied and reverted, never committed) | `ledger/spend.go`: the kill switch is not re-read inside the spend, so `TestTheKillSwitchOnAndOff...` fails ("executed 10, disabled 14 ... want ... at most 6"); `controller/recover.go`: the sweeper writes nothing, so `TestADatabaseFailureAfterTheDispatch...` and `TestARestartedRelease...` fail ("Recover wrote 0 receipts, want 1") | |

## Adversarial QA checklist (AGENTS 12), with evidence

- [x] Hand mutants of the change, each caught by a test: the table above.
- [x] Failure tests are not vacuous: each asserts that the fault happened (the lock wait lasted at least 2 s; the target's command log shows the fault effect; the receipt state and transport are read; an error was returned) before it asserts the safe outcome, and mutants M1 to M9 prove it.
- [x] Boundary and fault cases: empty (a tenant with no events is counted: `tenants=2`); huge (120 writes, 24 concurrent grants); concurrent (6 workers, serializable retries counted and bounded); replayed (a spent grant presented again, a verification delivered again); crash at each step (the existing matrix, plus a process death in the soak); wrong tenant (the restored tenant's own login sees no other tenant's row; ten_bb's chain is separate); wrong identity (the verification login cannot clear the switch, recorded); clock (all decisions on the simulated clock; the two-hour soak jumps the clock a minute per write).
- [x] Try-to-break pass: an attacker who damages a backup is caught by the judge (rows, signature, event, privilege, trigger, row security); a restore into a bootstrapped database that leaves a privilege the migrations removed was found and fixed (step 5 of the restore runbook); a spent grant is never dispatched again under a replayed presentation, a credential swap or a restart; a clock skew cannot reopen a voided grant (voids are never reused); a stalled Record cannot be bypassed by dispatching first.
- [x] `git diff --stat origin/main...HEAD` shows only allowlist paths (see "Files changed" in the PR); the one Tier 1 path is `.github/workflows/core.yml`, its own commit, flagged.
- [x] gitleaks run locally over the range: see the PR body for the result.
- [x] Full CI at the head: NOT SEEN when this was written (read it after the push with `gh api repos/noemai-org/noema/commits/<sha>/check-runs`).
- [x] `check_pr_trace.py` on the PR body: run before opening (result in the PR).
- [x] No test weakened, skipped or deleted. The only edits to existing files are the folder README and none of the tests.
- [x] Race detector: `go test -race -count=1 ./adapters/outcome_e2e/` (231 s locally) found no data race; the one failure it showed was the package guard on a port probe, fixed in commit `6edce38d1` (the PITR clusters now use a Unix socket).
- [x] golint (`[]`), `gofmt -l` (empty), `go vet ./adapters/...` (clean), `python3 tools/ci/neutrality_guard.py` (exit 0), `python3 -I tools/lint/run.py` (`lint OK`).

## Findings and CONFLICT blocks

### Finding 1 (found by the restore test; fixed in the procedure, not in code)

A dump records a schema's privileges relative to a fresh database, so a restore into a bootstrapped database leaves the `CREATE` grant on schema `public` to `record_append` that `init.sh` makes for migration 0001 and migration 0010 revokes for good (DEBT-05). The restored database would let `record_append` create objects in the schema. The runbook adds the one-line revoke after the restore, and the judge's mutant proves the test reports it if forgotten. No source change.

### Finding 2 (not fixed here: it needs a decision)

`Controller.Recover`, the Execution sweeper that writes the `OUTCOME_UNKNOWN` receipt for a spent attempt that has none, **has no caller outside tests** at `f60475688` (`grep -rn "\.Recover(" services/core` outside `_test.go`: only `orchestrator/recovery`'s own, unrelated `Activity.Recover`). After a crash between the dispatch and the receipt, or a database lost there, nothing in the running core closes the attempt, so Outcome has no receipt to verify. The failure-modes runbook (entry 2) says so plainly and gives no operator command, because none exists. Wiring a caller needs an interval, a setting no one has chosen, and I did not invent one (AGENT-16). Proposed smallest default: a per-tenant pass at core start (as `recovery.Activity.StartupPass` does for investigations) and on a schedule whose period is the Founder's to set. Decision required from: the Founder and EL (owner of EXE), before any customer-facing action (plan OPS-06).

```
CONFLICT DETECTED
Affected IDs: REQ-OPS-002 (runbooks only for code that exists), AGENTS section 9 (runbooks are in docs/runbooks of the docs repository), plan task PLT-12 and OPS-06
Statements in conflict: "Runbooks in docs/runbooks/ are filled in as the code they describe lands" (AGENTS 9; the docs repository holds the scaffolds, with no steps) vs the slice brief: "documented in docs/runbooks/ ONLY the commands you actually ran" (in the noema repository, where no docs/runbooks existed) and "Never edit any file under /home/user/docs"
Evidence: /home/user/docs/docs/runbooks/README.md lists nine scaffolds (none for backup-and-restore, point-in-time recovery or failure modes); noema had no docs/runbooks
Proposed alternatives: (1) keep the four runbooks in noema/docs/runbooks (they quote tests and commands that live here) and let the docs scaffolds link to them; blast radius: two places to look. (2) move them into the docs repository's runbooks when OPS-06 fills the scaffolds; blast radius: one docs PR, the links in noema's tests' comments
Safer reading applied meanwhile (AGENT-20): the runbooks live in noema/docs/runbooks and say so in their README; the docs repository was not touched
Decision required from: the owner of OPS-06 (EL), with the Founder
```

```
CONFLICT DETECTED
Affected IDs: AGENTS section 8 ("failing test first, seen failing in CI"), REQ-TST-001
Statements in conflict: "Failing test first, seen failing in CI, for every invariant, REQ and benchmark case" vs a test of behaviour that already exists, which passes the moment it is written
Evidence: the failure tests, drills and PITR test need no source change; their kill evidence is the hand mutants above, the restore test's red is commit a11ca049e
Proposed alternatives: (1) accept the hand mutants as the red for tests of existing behaviour; blast radius: reviewers read the mutant table. (2) none that is honest: a red commit would have to be staged
Safer reading applied meanwhile (AGENT-20): each test is shown to fail when its fault or its step is removed, and the source mutants prove two of them catch a real regression in Tier 1 code
Decision required from: SR
```

## Measured recovery times (the sandbox's, not an RTO)

One machine, PostgreSQL 16, a shared sandbox, a synthetic dataset of a few dozen rows on the 11 MB migrated schema. The ranges are over the runs of 22 December (three or more per drill). `docs/runbooks/drills.md` has the table with the commands.

| Drill | Measured |
|---|---|
| Restore (dump, restore, verify) | dump 199 to 527 ms; restore 353 to 1238 ms; verify 185 to 419 ms; start of restore to verified 538 to 1658 ms |
| Point-in-time recovery | base backup 511 to 567 ms; start to promoted 674 to 987 ms |
| Database lost before the spend / after the dispatch | 53 to 218 ms / 56 to 277 ms (login restored to the write or the verified verdict) |
| Record store stalled | 61 to 221 ms (stall ended to the first dispatch's receipt) |
| Restart after deployment | 58 to 184 ms |
| Kill switch under load | on: 12 to 59 ms with 6 writes in flight; clear to 6 writes complete: 110 to 522 ms |
| Policy release rollback | 138 to 408 ms |
| Older program against the migrated schema | refused in 1 ms |
| Soak | 120 writes over 2.0 simulated hours in 9 to 21 s of real time, 4 connections held afterwards |

## What is not verified or not done (stated, not hidden)

- **The restore and PITR tests have run only on PostgreSQL 16 in this sandbox.** CI's database is PostgreSQL 17.11 with pgsodium, reached over TCP, and its client tools come from the one added workflow step, which is unverified until the workflow runs. The tests fail (never skip) if the tools are missing or older than the server. In CI the real pgsodium verifies signatures in the database; here a local shim (never committed) makes the verifier accept every signature, so a test that expects a forged signature to be refused was not run locally, and the Record's signatures were checked by the Go verifier (`record/verify`) only.
- The PITR test has no signed Record (a private cluster has no pgsodium).
- The real two-hour soak, the soak with a Temporal worker restart, a drill on real infrastructure, and the incident playbook exercised by a person: not done.
- A restore into a cluster provisioned by `init.sh` itself: the test uses `testpg.NewDatabase` for the bootstrap; `init.sh` is tested separately by `deploy/compose/postgres/test_init.sh`.
- Restoring while writes run, encrypted or off-site backup storage, a dump of a large database, a standby: not exercised.
- The crash point "after verify, before the note" has no hook; not extended.

## Index rows to add (the Integration Owner adds them; this PR edits no shared index)

| File | Row |
|---|---|
| `docs/architecture.md` | `adapters/outcome_e2e` (tests only): restore, point-in-time recovery, named failure tests and the OPS-03 drills · REQ-OPS-002, REQ-TST-007, REQ-TST-008 · INV-03, INV-07, INV-30, EC-E16 · runbooks in `docs/runbooks/` |
| `services/core/README.md` | the same line under the test packages |
| `services/core/platform/README.md` | none (no platform code changed) |
| `status/README.md` | `PLT-12.md` (slice owner under the IO, 22 Dec 2026): the restore, PITR, failure and drill tests, the four runbooks, the findings (privilege after restore; no caller of the Execution sweeper), the measured times |
| `docs/runbooks/` (new folder of this repository) | index at `docs/runbooks/README.md` |

## Open questions for the Founder

1. Who calls `Controller.Recover`, at what interval, and is a startup pass enough (Finding 2)? Until then a dead dispatched attempt stays without a receipt.
2. Where do the runbooks live: the `docs` repository's scaffolds or `noema/docs/runbooks` (CONFLICT block)?
3. Should a restored environment start with every tenant's kill switch on until a person has verified it? (Today it keeps the switch as the dump had it.)
4. RTO (D-19): still open; these runbooks report only measured times.
5. Is the one workflow step (client programs from the pinned database image) acceptable, or should the runner install `postgresql-client-17` from a pinned source? (SR; the step is Tier 1.)

## Session 2026-12-22 · PLT-12

### Session summary
- What changed (PR links): the PR of branch `test/PLT-12-restore-drills-failure-tests` (draft); the tests, the runbooks, the folder README and this file; one additive workflow step.
- Why: plan PLT-12, REQ-TST-007, REQ-TST-008, REQ-OPS-002.
- Risks, and how they are contained: tests only, so no behaviour changes; the workflow step is additive, in its own commit, and fails the tests loudly if wrong; the package's wall time grows (about 2 minutes locally, more under `-race`).
- Tests added (REQ-OPS-002, REQ-TST-007, REQ-TST-008, EC-E16, INV-03, INV-07): the files named in the audit.
- Regression cases added: none (no defect in Noema code; Finding 1 is a procedure step now pinned by a test).
- Debt entries: none written (the register is the docs repository's); candidates: the sweeper has no caller (Finding 2).
- Conflicts raised: two (above).

### Pre-work for the next agent
- Exact next step: after #1464 merges, change `withCase` in `failure_helpers_test.go` to the bridge's new constructors; read CI on the final head; if the workflow step fails, replace it (the test only needs a `pg_dump` and `pg_restore` of the server's major version through `NOEMA_PG_BIN`).
- Open questions (owner): the five above.
- Files to read first: `services/core/adapters/outcome_e2e/restore_test.go`, `docs/runbooks/failure-modes.md`.
- Do not touch: the stack and crash files of `adapters/outcome_e2e` (another owner's open PR, #1464).

## IO QA re-run (A1794), 2026-12-23

Independent re-run by a QA subagent of the Integration Owner at head `68b3acb52`. Toolchain: `GOTOOLCHAIN=go1.24.13 go version` printed `go version go1.24.13 linux/amd64` (sandbox default go1.27.5). The pgsodium shim was applied locally and never staged. The sandbox has PostgreSQL 16 server and client programs (`pg_dump`, `pg_restore`, `pg_basebackup`); the restore and PITR tests ran (PASS, not skipped) against them. Baseline on the unmutated head: `GOTOOLCHAIN=go1.24.13 go test -race -count=1 -v ./adapters/outcome_e2e/` gave `ok ... 101.6s`, with every PLT-12 test PASS. The author's harness (`mut/run.py`) is not in the repo, so each mutant below is my exact-text reading of the one-line description; each ran as `go test -race -count=1 -run '<the 14 PLT-12 tests>' ./adapters/outcome_e2e/` and was reverted (`git status` clean after each).

### Hand mutants (M1 to M15 of this file)

| Mutant | Exact edit | Killing test and first failing line observed | Result |
|---|---|---|---|
| M1 | `failure_named_test.go`: `restore := s.cutLogin(t, s.executionLogin())` to `restore := func() {}` | `TestADatabaseFailureBeforeTheSpend...`: `failure_named_test.go:61: Execute with the database down returned {... Receipt:0xc...}, <nil>; want an error and no write` | KILLED |
| M2 | `restore = s.cutLogin(t, s.executionLogin())` (in the boundary hook) to `restore = func() {}` | `TestADatabaseFailureAfterTheDispatch...`: `:108: Execute with the database lost after the dispatch returned {... Receipt ...}, <nil>; want an error and no receipt` | KILLED |
| M3 | `failure_helpers_test.go`: `LOCK TABLE record_event IN ACCESS EXCLUSIVE MODE` to `... IN ACCESS SHARE MODE` | `TestARecordStoreThatStopsAnswering...`: `:164: Execute with the Record stalled returned {... Receipt ...}, <nil>; want an error and no write` | KILLED |
| M4 | `faultAt("find_cases", "HTTP_5XX", 1, ...)` to `faultAt("find_cases", "HTTP_5XX", 100000, ...)` (the fault never fires) | `TestAConnectorThatFailsBeforeTheDispatch...`: `:203: Execute with the target down at E7 returned {... Receipt ...}; want the void REVALIDATION_UNAVAILABLE and no write` | KILLED |
| M5 | `revoked := true` to `revoked := false` (revalidation test) | `TestARevokedConnectorCredentialVoidsTheGrantAtRevalidation...`: `:268: Execute with the credential revoked returned {... Receipt ...}; want the void REVALIDATION_UNAVAILABLE` | KILLED |
| M6 | `revoked = true` to `revoked = false` (the hook between spend and dispatch) | `TestAConnectorCredentialRevokedBetweenTheSpendAndTheWrite...`: `:314: the receipt says ACKNOWLEDGED although the target refused the write` | KILLED |
| M7 | `fault("create_case", "HTTP_5XX", {"status": 503})` to `faultAt("create_case", "HTTP_5XX", 100000, ...)` | `TestATargetWhoseWritePathIsDown...`: `:367: Execute with a 503 on the create returned {... Receipt ...}; want a receipt in state OUTCOME_UNKNOWN` | KILLED |
| M8 | LATENCY `delay_ms` 4000 to 1 on the read-back | `TestAReadBackThatIsSlowerThanTheDeadline...`: `:409: a read-back slower than the delivery's deadline returned the verdict ACHIEVED/PREDICATE_TRUE and no error` | KILLED |
| M9 | `return controller.ErrCrash // the old release is gone from here on` to `return nil // ...` | `TestARestartedReleaseFinishesWhatTheOldOneStarted...`: `:457: the old release returned <nil>, want the injected crash` | KILLED |
| M10 | `drills_test.go`: `if err := sw.Set(within(t, 30*time.Second), tenant, "corr_killdrill", drillAdmin); err != nil {` to `if err := error(nil); err != nil {` | `TestTheKillSwitchOnAndOffUnderLoad...`: `drills_test.go:171: executed 24, disabled 0, other 0 of 24; want at least one executed before the switch (at most 6), the 6 held writes among those refused` | KILLED |
| M11 | `if err := s.publish(t, "3.0"); err != nil {` to `if err := error(nil); err != nil {` | `TestARolledBackPolicyRelease...`: `:270: the grant of the bad release returned {... Receipt ...}, <nil>; want POLICY_SUPERSEDED and no write` | KILLED |
| M12 | `if e.IsDir() \|\| e.Name() == newest[0] \|\| e.Name() == newest[1] {` to `if e.IsDir() {` | `TestAnOlderProgramAgainstTheNewerMigratedSchema...`: `:319: the older image migrated the newer schema (applied []): it must be refused` | KILLED |
| M13 | remove `faultAt("create_case", "HTTP_5XX", 30, {"status": 503}),` from the soak plan | `TestAShortSoakOverTwoSimulatedHours...`: `:491: achieved 115, absent 1, disabled 4 of 120; want 114, 2 ...` | KILLED |
| M14 | `pitr_test.go`: `\nrecovery_target_time = '%[2]s'\n` to `\n#recovery_target_time = '%[2]s'\n` | `TestPointInTimeRecoveryReturnsTheMigratedSchema...`: `:217: recovered tenants [ten_after_the_mistake ten_first], want ten_first and ten_kept only` | KILLED |
| M15 | `restore_test.go`: `` `REVOKE CREATE ON SCHEMA public FROM record_append` `` to `` `SELECT 1` `` | `TestARestoredBackupGivesTheRecordBackWhole...`: `restore_test.go:344: the restored database is not the source: [{kind:fingerprint detail:1 lines only in the source, 1 only in the restored database; first: "schema | public | ..."` | KILLED |

### Source mutants named in the file (Tier 1 code, applied and reverted, never committed)

| Mutant | Exact edit | Killing test observed | Result |
|---|---|---|---|
| S1 | `execution/controller/recover.go`: `for _, p := range pending {` to `for _, p := range pending[:0] {` (the sweeper writes nothing) | `TestADatabaseFailureAfterTheDispatch...`: `:121: Recover wrote 0 receipts (<nil>), want 1`; `TestARestartedRelease...`: `:467: the new release's Recover wrote 0 receipts (<nil>), want 1` | KILLED |
| S2 | `execution/ledger/spend.go`: `if killed {` to `if false && killed {` (the kill switch is not honoured inside the spend) | `TestTheKillSwitchOnAndOffUnderLoad...`: `drills_test.go:171: executed 9, disabled 15, other 0 of 24; want ... at most 6` (the author saw 10 and 14; the split is timing-dependent, the failure is not) | KILLED |

I did not re-run the permanent restore-judge mutants (`TestTheRestoreJudgeCatchesADamagedRestore`): they are the test itself and it ran PASS in the baseline.

### Red commit (A1737)

| Commit | What I ran | Observed | Result |
|---|---|---|---|
| `a11ca049e` | detached worktree, shim applied, `go test -race -count=1 -run TestARestoredBackupGivesTheRecordBackWholeAndAcceptsNewSignedEvents ./adapters/outcome_e2e/` | `restore_test.go:340: the restored database is not the source: [{kind:fingerprint ... "schema \| public \| pg_database_owner \| {pg_database_owner=UC/..., record_append=U/..."` | RED (assertion failure, as described) |

The other tests have no red commit, as the file states (their red is the mutants above); they are all killed.

### `.github/workflows/core.yml` (Tier 1 path)

`git diff --numstat origin/main...HEAD -- .github/workflows/core.yml` prints `16 0`: 16 lines added, none removed or changed, and `git diff ... | grep -c '^-[^-]'` is 0. The addition is one new step ("Client programs of the database image for the restore test (PLT-12)") between "Start the database" and "Test this shard"; the file still parses as YAML (jobs `changed`, `tests`, `static`, `core`). The step uses the image tag `noema-pg-sig:ci` that the earlier step builds (line 66). It writes only to `$RUNNER_TEMP/pgbin` and `$GITHUB_ENV`. It is exactly additive. I could not run the step itself (no Docker here); its `... --version | grep -q '(PostgreSQL) 17\.'` checks and the wrappers are unverified by me, and `NOEMA_PG_BIN` is read by `restore_tools_test.go:26`. Locally the tests ran against PostgreSQL 16 client programs and passed.

### Toolchain checks at the head

| Command | Result |
|---|---|
| `gofmt -l .` (go1.24.13 gofmt first on PATH), `services/core` | empty |
| `go vet ./adapters/outcome_e2e/` (go1.24.13) | no output |
| `GOTOOLCHAIN=go1.24.13 go test -race -count=1 -v ./adapters/outcome_e2e/` (the only Go package the PR changes; shim applied) | `ok ... 101.553s`, every PLT-12 test PASS, `TestCrashChild` SKIP (it is a child process helper) |

### Findings

1. No survivor among M1 to M15, S1, S2.
2. The mutants depend on my reading of one-line descriptions; the author's `run.py` is not in the repo. A reader who wants the exact text of the author's edits cannot reproduce them from the file.
3. Not run: CI; the core.yml step; the 17-vs-16 client check; the repeated runs behind the measured recovery times (the file says "three or more per drill"; I ran each drill once and did not collect the `DRILL_RESULT` ranges); gitleaks, golint, neutrality guard, core-frozen-diff (outside the A1794 items).

## Session 2026-12-24 · PLT-12 (IO, slice 3a of A2003)

- State found: #1617 is a draft; CI 30 of 30 success at `204b22914`; no reviewer comment, review or line comment is posted (read with `gh api`: none), so no reviewer condition is open. #1464 (the overlap named above) is still open, so the `withCase` follow-up stays as written.
- Done: merged `origin/main` (clean). `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./adapters/outcome_e2e/` with the local pgsodium shim (never committed): ok (72 s), the restore and PITR tests ran on the sandbox's PostgreSQL 16 tools (not skipped).
- A1981 re-run of the red `a11ca049e` (24 Dec 2026, local): `go test -run TestARestoredBackupGivesTheRecordBackWholeAndAcceptsNewSignedEvents ./adapters/outcome_e2e/` FAIL at `restore_test.go:340: the restored database is not the source: [{kind:fingerprint detail:1 lines only in the source, 1 only in the restored database; first: "schema | public | pg_database_owner | {pg_database_owner=UC/pg_database_owner,=U/pg_database_owner,...`. The green is `bca307e30`. The other tests have no red commit by the CONFLICT block above (their kill evidence is the mutants M1 to M15, re-run by the IO on 23 Dec).
- Finding 2 (`Controller.Recover` has no caller): re-checked on `origin/main` and on every open PR (titles and file lists of #1543, #1659, #1653): no caller and no G2 work builds one (RCV-02 is the budget gate). The caller is built under A2030 on its own branch and PR (`status/RCV-02-sweeper-caller.md`); this PR stays tests and runbooks. `docs/runbooks/failure-modes.md` keeps its statement that the sweeper has no caller until that PR merges.
- Open question 5 (the one workflow step in `.github/workflows/core.yml`, Tier 1) is SR's; unchanged.
