# EXE-12 · N5 emergency brake

State: In progress (first commit: the route and request list for IL and BO, A837).

# Session 2026-12-03 WAT · EXE-12

## Session summary
- What changed: `docs/brake-route.md` (route, body, response vocabulary, pre-approved request list, fixed lock order). No code.
- Why: A835 (start now; the build PR states the lock order) and A837 (the first commit posts the route, body, response vocabulary and request list for IL and BO).
- Risks, and how they are contained: documents only; the route is a proposal until the Architect confirms section 6 of the file.
- Tests added: none yet. Regression cases: none yet. Debt entries: the helper's certificate-breadth entry belongs to the helper's PR (A837). Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the CON-09 contract pass (Fri 4 Dec) lands the contracts; then the red tests for the scope table, the race (two orders), the compare-and-set and the dispatcher recheck, then the Tier 1 migration and the engine (Mon 7 Dec).
- Open questions (owner): confirm the path and vocabulary of `docs/brake-route.md` section 6 (Architect).
- Files to read first: `docs/brake-route.md`; OD-P-152 in the docs repository; `services/core/cmd/ops/opslistener/listener.go`; `services/core/execution/controlplane`.
- Do not touch: the existing `kill-switch:set` and `:clear` routes.

---

# Session 2026-12-05 06:10 WAT · EXE-12

## Session summary
- What changed (PR noema#1177): first commit only (A837): `services/core/cmd/ops/SCOPED_BRAKE.md` (route, body, answers, lock order) and `scoped_brake_requests.json` (the pre-approved request list for IL's helper and BO's `benchmark/` copy). No code yet.
- Why: N5, scoped emergency brake (plan v1.35 §10; A837 asks for the interface first so the helper is built from it).
- Risks, and how they are contained: a proposal only; nothing in it takes effect until the PR merges, and the scope sits in the path so a body can never carry an identity (INV-12).
- Tests added: none yet (red commit follows). Regression cases: none. Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: red tests for a scoped engage (open grants voided, new ones refused, queued work cancelled, in-flight work fenced and reconciled, Record names scope and operator); then the green; contract change is optional `scope_kind`/`scope_key` on the kill-switch payloads (OD-P-160 row 3).
- Open questions (EL, Architect): whether the scope key shapes are the tenant's own id shapes; OD-P-152.
- Files to read first: `services/core/cmd/ops/opslistener/listener.go`, `SCOPED_BRAKE.md`.
- Do not touch: the tenant routes' behaviour.

# Session 2026-12-05 03:00 WAT · EXE-12 (slice 1, database half)

## Session summary
- What changed (PR noema#1177): red `bd6c8be4` (`kill_switch_scope_test.go`, 6 tests), then the green: migration `0055_kill_switch_scope.sql` (table `kill_switch_scope`, `kill_switch_scope_apply_t`, policies, immutability triggers, FORCE row security), one test for a non-admin emitter login, a `changed_by` assertion and a test that a second change reads the state the first left.
- Why: N5 (A829, A835, A837). The scope is the unit the brake acts on; the tenant switch stays as it is.
- Risks, and how they are contained: the table has no direct write path for any login (only the definer function writes), the tenant comes from the admin login and never from an argument (INV-12), rows are never deleted. Hand mutants: 18 run, 11 killed (10 at first, `changed_by` after one assertion was added) and 7 equivalent: the `PUBLIC` revoke and a second EXECUTE grant, the explicit non-admin check (a caller without the admin mapping is refused with the same SQLSTATE 42501 by row security or by the missing privilege), two `record_append` policies set to `true` (no login reaches the table except through the function, which filters on the admin login's tenant), the empty `changed_by` check (`session_user` is never empty) and `FOR UPDATE` (the `ON CONFLICT` insert already waits for an open change to the row; the lock stays as the stated intent and the test proves the behaviour).
- Tests added (REQ-EXE-008, INV-11, INV-12): 7 in `platform/db/kill_switch_scope_test.go`.
- Regression cases added: none (new feature). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the ledger spend refuses an engaged CAPABILITY or PRINCIPAL scope (same transaction as the spend, lock order tenant then scope, A835); engage voids open grants of the scope, cancels queued work and fences in-flight work; listener routes; `scope_kind` and `scope_key` on the kill-switch payloads (contract change, AGENT-15).
- Open questions (Architect, EL): an `AGENT` scope has no field on the grant to match against (`Grant` carries `PrincipalID` and `CapabilityID` only); the scope row exists but nothing can enforce it until a grant carries an agent id.
- Files to read first: `migrations/0042_kill_switch_control_plane.sql`, `cmd/ops/SCOPED_BRAKE.md`.
- Do not touch: the tenant switch (0017, 0042).

# Session 2026-12-05 15:00 WAT · EXE-12 (A866: no AGENT scope)

## Session summary
- What changed (PR noema#1177): red `2853dad7` (the kind test refuses `AGENT`; it failed on `'AGENT' 'agt_1' was accepted`); the green drops `AGENT` from the table's check, from the README paragraph and from the 0055 header. The route proposal files (`cmd/ops/SCOPED_BRAKE.md`, `scoped_brake_requests.json`) are removed: A866 rules EL's route (`POST /v1/ops/tenants/{tenant}/brakes/principal/{principal}:engage`, scope in the path, no body) and gives the route, the lock order and the engine to EL's noema#1157; this PR owns the scope table and the apply function only.
- Why: A866. The POC has three scopes: `TENANT` (on the 0042 switch, untouched), `CAPABILITY` and `PRINCIPAL`.
- Risks, and how they are contained: 0055 is unmerged, so it is edited in place (the number stays a claim, A865: 0055 is this PR's); no `AGENT` row can be written. The open question about a grant agent id is closed by the ruling.
- Tests added: the `AGENT` refusal in `TestTheKindIsClosedAndTheKeyIsAnIdentifier`. Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step (EL, noema#1157): merge this branch into yours (no rebase), then the spend-side refusal, void, cancel and fence, and the route.
- Do not touch: the tenant switch (0017, 0042).


# Session 2026-12-08 14:10 WAT · EXE-12 (C2 as co-author under A1021; EL owns)

## Session summary
- What changed (PR noema#1157): red `b3f956a7` (a repeated engage appends no new Record row; a failing Record does not stop a repeat); the green makes `Engage` commit without appending when `kill_switch_scope_apply_t` returns that the scope was already engaged. `SCOPED_BRAKE.md` now says what the code does about locks (a spend takes the tenant's advisory lock, an engage takes none, ordering rests on the Record chain append and the serializable spend's retry) and tells operators that a well-formed name that matches nothing still answers 200. Main is merged (a merge, no rebase; the only conflict was the migrations README).
- Why: SR's P2 on this PR and A866 ("an idempotent repeat is a 200 with no new Record row"); A835 (the document says what the code does).
- Risks, and how they are contained: P0 path (execution). A repeat changes no state, so it needs no Record row and no ordering; a first engage still appends in the same transaction as the row (EC-E16, `TestAScopeDoesNotEngageWhenTheRecordCannotTakeTheEvent`). The earlier test that asserted a second row with previous true is replaced, as SR's finding rules; no other assertion was touched.
- Tests added (REQ-EXE-008, A866, EC-E16): `TestEngagingAnEngagedScopeIsAllowedAndWritesNoNewRecordRow`, `TestARepeatEngageNeedsNoRecordAppend`.
- Regression cases added: `execution/controlplane/engage_test.go`. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EL owns the PR; the route's repeated-engage answer is a 200 with no new row, so the opslistener test of a repeat (if any) should assert the same.
- Open questions (owner): none.
- Files to read first: `services/core/execution/controlplane/switch.go`, `services/core/cmd/ops/SCOPED_BRAKE.md`.
- Do not touch: migration 0055.

# Session 2026-12-05 21:00 WAT · EXE-12 (SR finding: a repeat overwrote who changed the brake)

(Restored from this branch by the session of 22 Dec: the merge of main resolved the file to main's text, and this section was this branch's own.)

## Session summary
- What changed (PR noema#1177): red `29a1f43c` (`TestARepeatThatChangesNothingLeavesTheAttributionAlone`: a repeat engage or clear moved `changed_by` and `changed_at`); the green `d6df8b00` made `kill_switch_scope_apply_t` update only when the state changes (`v_prev IS DISTINCT FROM p_on`), and the 0055 header, the migrations README line and the test comment cited the committed records.
- Why: A866; SR's correction of 5 Dec.
- Risks: the edit was made in 0055 itself while 0055 was unmerged. noema#1157 then merged 0055 at `9a04e51c` on 9 Dec, so the edit became an edit of a merged migration (SR's NOT READY of 11 Dec). Superseded by the session below.

## Pre-work for the next agent
- Do not touch: the tenant switch (0017, 0042).

# Session 2026-12-22 11:30 WAT · EXE-12 (A1707: the repeat fix moves to forward migration 0073)

## Session summary
- What changed (PR noema#1177): main merged (merge commit `f082c58c`, no rebase); the conflicts in `migrations/README.md` and this file were resolved to main's text, and `0055_kill_switch_scope.sql` was restored to main's bytes (`git diff origin/main -- services/core/migrations/0055_kill_switch_scope.sql` is empty). At `f082c58c` the test `TestARepeatThatChangesNothingLeavesTheAttributionAlone` fails (the red for A770: main's function still updates on a repeat). The green adds `0073_kill_switch_scope_repeat_keeps_attribution.sql`: `CREATE OR REPLACE FUNCTION kill_switch_scope_apply_t` with the `IF v_prev IS DISTINCT FROM p_on` guard, everything else 0055's word for word, and the owner, REVOKE from PUBLIC and EXECUTE for `record_emitter` stated again. New structural test `TestTheReplacedApplyFunctionKeepsItsOwnerDefinerAndGrants`. The README cites the committed records for 0055 and adds the 0073 line.
- Why: A1707 (DEC-2026-12-22-rulings-a1689-a1716 §6: a new forward migration, never edit 0055); SR's NOT READY of 11 Dec; A866. Number 0073: 0071 is the highest on main and 0072 is claimed by noema#1541 and noema#1580 (A1733).
- Risks, and how they are contained: Tier 1 migration path (Record-owned function). CREATE OR REPLACE keeps the owner and privileges; the new test pins owner, SECURITY DEFINER, search_path and the EXECUTE grants, so a replacement that dropped any of them fails. No table, policy, index or role changes. The function still writes no Record event; noema#1157's Engage records the change in the same transaction (SR's condition 1).
- Tests added: `TestTheReplacedApplyFunctionKeepsItsOwnerDefinerAndGrants` (REQ-EXE-008, INV-12); `TestARepeatThatChangesNothingLeavesTheAttributionAlone` (REQ-EXE-008, INV-03) now proves 0073.
- Adversarial QA (local, Postgres 16 with pgsodium through testpg): hand mutants of 0073, each caught: (1) guard replaced by `IF true` → the repeat test fails; (2) SECURITY DEFINER dropped → four apply tests fail (permission denied); (3) EXECUTE also to PUBLIC → the structural test fails; (4) search_path setting dropped → the structural test fails; (5) owner changed to `execution_rw` → four apply tests fail. Boundary and fault cases already covered by 0055's tests and still green: a never-seen scope (row created, previous false), a null state, a non-admin emitter login (42501), the other tenant, a held-open concurrent change. `git diff origin/main --stat`: the migration, its README, the test and this file only. gitleaks over `origin/main..HEAD`: no leaks. `TestEveryTenantTable` and `tools.packcheck.test_manifest -k hard_code` pass; `execution/controlplane` and `cmd/ops` tests pass.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step (EL): ask SR once for the Tier 1 read at the final head, and an independent role read of 0073 (A685; C2 read 0055).
- Open questions (owner): none.
- Files to read first: `migrations/0073_kill_switch_scope_repeat_keeps_attribution.sql`, `migrations/0055_kill_switch_scope.sql`.
- Do not touch: migration 0055; the tenant switch (0017, 0042).

# Session 2026-12-23 06:30 WAT · EXE-12 (noema#1177, renumber)

## Session summary
- What changed (PR links): noema#1177 merged `origin/main` at `ef305b191` (no rebase; the migrations README conflict keeps both entries, main's `0072_record_event_v6_signing_label.sql` first), then renamed `0073_kill_switch_scope_repeat_keeps_attribution.sql` to `0074_kill_switch_scope_repeat_keeps_attribution.sql`.
- Why: noema#1580 merged with 0072 and noema#1541 now claims 0073 (A1733); a renumber needs no re-read (A1226).
- Risks, and how they are contained: the number changes only in comments: the file's first line and its "The number" comment (now: 0072 is on main from noema#1580, 0073 is noema#1541's), the two README entries (0055's "replaced by" and this file's own), and two comments in `platform/db/kill_switch_scope_test.go`. The non-comment lines of the old and new file are identical (`diff` empty). Migration 0055 is not touched. Earlier sections that say 0073 are kept as written.
- Ordering: the runner accepts a gap (main already lacks 0002, 0009, 0022, 0051, 0057), so on main alone 0074 runs after 0072.
- Tests added: none (rename only). Regression cases added: none. Debt entries: none. Conflicts raised: none.
- QA: `go vet ./...` clean; `go test -count=1 ./platform/db/...` passed against a local Postgres 16 with pgsodium (TestEveryTenantTable included); the hard_code packcheck passed; gitleaks over `origin/main..HEAD` found no leaks.

## Pre-work for the next agent
- Exact next step: A1769: after noema#1541 merges, merge main here and make 0074 carry forward 0073's epoch stamping (a SQL change: one more independent read).
- Open questions (owner): none.
- Files to read first: `services/core/migrations/0074_kill_switch_scope_repeat_keeps_attribution.sql`.
- Do not touch: migration 0055.

---

# Session 2026-12-18 · EXE-12 residuals (C1; A1477; EL owns noema#1177, this is a separate PR)

## Audit table (A1477 rule 1)

Task row: REQ-EXE-008, REQ-OPS-002; done when "A scoped engage voids open grants, refuses new ones, cancels queued work and fences in-flight work, which is reconciled and never re-dispatched; the Record names the scope and the operator; the documentation states the limit". Main read at `ae9161e2a`; `integ/gw1` (noema#1516) at `2ce21b3b8`. DB-backed tests run in CI only (no pgsodium here).

| done_when item | What main already satisfies | Missing (built here) |
|---|---|---|
| A scoped engage exists, per capability or principal, by an operator | noema#1157 (merged): migration `0055_kill_switch_scope.sql`; `execution/controlplane/switch.go:92-113` (`Switch.Engage`); `cmd/ops/opslistener/brakes_test.go`; no AGENT scope (A866). | none |
| Voids open grants | `execution/ledger/spend.go:99-103` (`scopeMarks` and `brake.Stopped` since this PR; `engagedScopes` before): a spend in an engaged scope returns `WritesDisabled`; the controller voids with `GRANT_VOIDED` reason `WRITES_DISABLED` (`controller.go:149`, `:229-230`); tests `execution/ledger/scope_spend_test.go:20,38,54,68`. | **R2:** the void was only while the scope was engaged. A clear before the grant's expiry brought every grant back. Built: migration 0072 `last_engaged_at`; `brake.Stopped`; the spend refuses a grant issued at or before the last engage of a covering scope. |
| Refuses new ones | Execution refuses at spend. The tenant switch is refused at Trust (`trust/recorder/recorder.go:270-277`). | **R1:** Trust issued new grants into an engaged scope (`trust_rw` had no SELECT on `kill_switch_scope`). Built: 0072 grants `trust_rw` SELECT of its own tenant's rows; `trust/recorder/scopebrake.go` `refuseIfScopeEngaged`, called after the tenant-switch check; `ErrWritesDisabled`, nothing written. |
| Cancels queued work | There is no queue object: work that waits is an ISSUED grant that is not yet spent. | Covered by R1 (no new one) and R2 (every open one is dead for good). Named in the PR body as the reading of "queued". |
| Fences in-flight work, reconciled, never re-dispatched | A spent grant is never spent twice (`grant_spend` unique, `ledger.go`); a lost reply is `OUTCOME_UNKNOWN` and the verifier reads (`outcome/effectverify`), with no retry without a new grant (AGENT-08). | **R3 (a test):** no test engaged a brake while a write was in flight. Built: `execution/controller/inflight_engage_test.go` (engage at `PointAfterSpend` and `PointAfterDispatch`: one dispatch, a receipt; a second presentation sends nothing, with the switch on and after it is cleared). It passes on the unchanged controller, so it is a regression case, not a red. |
| The Record names the scope and the operator | `execution/controlplane/switch.go:92-113` (`KILL_SWITCH_CHANGED` with `scope_kind`, `scope_key`, actor `admin:<principal>`); `execution/controlplane/engage_test.go`. | none |
| The documentation states the limit | `cmd/ops/SCOPED_BRAKE.md`: "stops future work, not a committed external change". | none (EL's noema#1177 edits that area; not touched here) |

## Overlap with #1516 (A1477 rule 2)

Paths I edit and what `git diff origin/main...origin/integ/gw1 -- <path>` says:
- `services/core/trust/recorder/recorder.go`: CHANGED on integ/gw1 (packet binding, A1337). I add 3 lines at `:276-280`, away from those hunks.
- `services/core/execution/ledger/spend.go`: not changed there. `execution/brake/*`, `execution/controller/*_test.go` (new file only), `platform/db/*` (new test file only), `migrations/` (0072 new; integ/gw1 holds 0071, README.md changed there: I append a row at the end).
- Stacking: this PR is **stacked on `integ/gw1` (#1516)** because of `recorder.go` and the migration number. It does not include noema#1177 (EL's edit of 0055: a repeat engage leaves `changed_by` and `changed_at`); 0072 replaces the function with the same repeat rule, so both orders of merge give one function.

## Design, and the risk I know

- The epoch is `clock_timestamp()` at the engage; the grant's `created_at` is `now()` of its Trust transaction. A Trust transaction that began before the engage statement and commits after it is stopped (the safe side). A Trust transaction that began after the engage statement but read the scope before the engage committed (READ COMMITTED) can issue a grant that survives a later clear. That needs an engage and an issue in the same few milliseconds, and the grant is stopped for as long as the scope stays engaged. `trust_rw` cannot take a row lock on the scope (a lock needs UPDATE), so I did not close it; I name it.
- The tenant's own switch (0017, 0042) has no epoch: a grant issued before a tenant engage and not spent before the clear is spendable again. That is EXE-06 and out of this task; it is the same defect and the same fix would apply (open decision for the Architect).
- Rows that exist before 0072 take the epoch: an engage that was cleared before the migration is not remembered.


## Adversarial QA (A1477 rule 4)

**(a) Hand mutants** of `execution/brake/epoch.go` (`Stopped`), each run with `go test ./execution/brake` and each killed: (1) `!issuedAt.After(last)` to `issuedAt.Before(last)` (a grant issued at the engage instant slips through): killed by `TestAClearedScopeStillStopsAGrantIssuedBeforeItsLastEngage`, "the same instant"; (2) the engaged flag ignored: killed by `TestAnEngagedScopeStopsAGrantWhenIssued`; (3) the epoch ignored (`m.Engaged` only): killed by the cleared-scope test; (4) everything stops (`true`): killed by `TestAClearedScopeDoesNotStopAGrantIssuedAfterItsLastEngage` and the never-engaged test; (5) coverage ignored (another capability or principal stops): killed by `TestAScopeOfAnotherCapabilityOrPrincipalStopsNothingEvenWhenEngagedLater`; (6) the lock order reversed (principal before capability): killed by `TestTheCapabilityScopeIsReportedBeforeThePrincipalScope`. Six run, six killed. Mutants of the SQL and of `scopebrake.go` need the database: they run in CI only, so I did not run them by hand and claim none. What the DB-backed tests pin, by their own assertions: a repeat engage and a clear leave `last_engaged_at` (`TestAScopeRemembersItsLastEngageAcrossAClearAndARepeat`); Trust reads its own tenant's scopes and nothing else, and cannot write them (`TestTrustReadsItsOwnTenantsScopesAndNeverWritesThem`); the refusal covers a capability scope, a principal scope and one covered step of two (recorder tests); the spend refuses at the instant and a second after, and not before (ledger tests).

**(b) Boundary and fault cases.** Empty: a decision with no step is recorded while a scope is engaged (`TestADecisionWithNoStepStillRecordsWhileAScopeIsEngaged`); a scope never engaged has the epoch and stops nothing (`TestAScopeNeverEngagedStopsNothing`); no marks stop nothing. Huge: the Trust query takes arrays (`ANY($2)`), one statement for any number of steps. Concurrent: the spend reads the marks inside its serializable transaction (`spend.go`, A835), so an engage that commits between the read and the commit fails one of the two with 40001 and the retry sees it (`scope_spend_test.go:54,68`, unchanged and in CI). Replayed: a second `Write` of a decision that already has grants is refused at the same place as the tenant switch (before the stored decision is read), so an engage also stops a replay of an old ALLOW from returning its grants again. Crash at each step: the Trust refusal is before the first statement that writes, so there is nothing to undo; the in-flight cases cross every boundary `PointAfterSpend` and `PointAfterDispatch` of the controller (`inflight_engage_test.go`), and the grant is dispatched once. Wrong tenant: another tenant's scope does not stop this tenant's write (`recorder`) or spend (`ledger`), and Trust reads only its own tenant's rows (`platform/db`). Wrong identity: the principal compared is the step's, which Trust took from the authenticated session (INV-12); a scope key that is not in the grammar cannot be stored (the table's check).

**(c) Try to break it.** (1) Clear then re-present an old grant: refused by the epoch (ledger test). (2) Engage during the issue: a Trust transaction that began before the engage statement and commits after it is stopped by the epoch; one that began after it but read the scope before the engage committed can issue a grant that survives a clear. Named under "Design, and the risk I know"; it needs the same few milliseconds and the grant is stopped for as long as the scope is engaged. (3) Clear the scope and engage again in one second: the second engage moves the epoch, so every grant issued before it is dead (the DB test). (4) A repeat engage as an attack to push the epoch forward and kill fresh grants: a repeat leaves the epoch (the DB test), so the epoch moves only on a real change of state, by the operator. (5) Make the read fail: a scope that cannot be read is an error and `Write` returns it, never "not engaged" (`scopebrake.go`; the other direction of the same rule as the tenant switch). (6) Use the tenant switch to avoid the check: the tenant switch is read first and refuses first. (7) The agent's own credentials: none of `trust_rw`, `execution_rw` can write the scope table (`TestOnlyTheAdminLoginAppliesAScopeAndNobodyWritesTheTableDirectly`, `TestTrustReadsItsOwnTenantsScopesAndNeverWritesThem`).

**(d) Diff and allowlist.** `git diff --stat origin/integ/gw1...HEAD` shows only: `services/core/execution/brake/{epoch.go,epoch_test.go}`, `execution/controller/inflight_engage_test.go`, `execution/ledger/{spend.go,scope_spend_test.go}`, `migrations/{0072_kill_switch_scope_epoch.sql,README.md}`, `platform/db/kill_switch_scope_epoch_test.go`, `trust/recorder/{recorder.go,scopebrake.go,kill_switch_scope_test.go}`, `status/EXE-12.md`. The EXE-12 allowlist is the execution and trust-recorder paths, the migration and the status file; no `cmd/core`, `cmd/ops` or pack path is touched.

**(e) gitleaks:** clean over `origin/integ/gw1..HEAD` (checksum-pinned binary, `tools/ci/gitleaks_range.py`).

**(f) CI** at the final head: see the PR body.

**(g) `check_pr_trace.py`:** passes on the PR body.

**Red and green evidence.** Red `52fb1e388` (brake stub; the DB-backed tests and the clock lint repaired in `9e88156d3`); CI observed the failure at `execution/brake` (three tests failing on their first assertions, run 50339506283, job `tests (1)`); the DB-backed reds were still queued when the green was pushed (A770: the failing job was seen; the migration is the fix for the DB-backed ones, which fail on the missing column, a statement error that CI reports as a test failure when it runs). Green `6d2a8f422`, then `392c06951` (neutrality guard).

**Not done.** (1) Cancelling queued work is read as "an unspent grant is dead"; there is no queue object. (2) The tenant switch has no epoch (EXE-06). (3) `kill_switch_scope_engage_t` of noema#1168 needs the epoch line (commented there). (4) The BEN-33 runner drivers (`brake`, `agent_action`) are IL's.

# Session 2026-12-22 11:25 WAT · EXE-12

## Session summary
- What changed (PR links): noema#1541. Merged `origin/main` into `feat/EXE-12-scope-epoch2` (merge commit `454ef8fc6`, no rebase; ruling A1745). The base is now `main`. The merge was clean, no conflict: `trust/recorder/recorder.go`, which #1516 also changed, merged textually and in meaning (the scoped brake's `refuseIfScopeEngaged` still runs right after the tenant's kill switch, inside `len(r.Steps) > 0`, before the first statement that writes). `git diff --stat origin/main...HEAD` is the same 12 files as before. No code change of this PR's own.
- Why: A1745 (merge main today, re-run CI). The `benchmark`, `checks` and `regression-link` reds were inherited from `integ/gw1`; at the merge head they are green.
- Risks, and how they are contained: migration number. Main's highest is 0071 and holds no 0072, so this PR keeps `0072_kill_switch_scope_epoch.sql` (A1733: #1541 and #1580 share 0072, whichever merges second renumbers; #1580 is not merged).
- Tests added: none in this session (merge only).
- Regression cases added: none. `regression-link`: this PR is not a fix PR (no `fix` label, branch `feat/`, no "fix" in the title), so the check asks for no `Regression case:` line; it is green.
- Debt entries: none.
- Conflicts raised: none.

## Adversarial QA (this session: a merge of main, no behaviour change)
- (a) Hand mutants: none new; the six of the earlier section stand (the merge changed no line of this PR's own).
- (b) Run locally on the merge head against a local Postgres: `go vet ./trust/... ./execution/... ./platform/db/...` clean; `go test -count=1 ./trust/... ./execution/...` all pass; `go test ./platform/db -run 'TestEveryTenantTable|KillSwitch|Scope|Epoch'` pass (including `TestAScopeRemembersItsLastEngageAcrossAClearAndARepeat`, `TestTrustReadsItsOwnTenantsScopesAndNeverWritesThem`); the DB-backed recorder and ledger scope tests pass (`TestAGrantIssuedBeforeAnEngageIsStillStoppedAfterTheClear`, `TestAnEngagedScopeThatCoversAStepIssuesNoGrantAndWritesNothing` and the rest).
- (d) `git diff --stat origin/main...HEAD`: the 12 allowlist paths listed in the earlier section, nothing else.
- (e) gitleaks over `origin/main..HEAD`: no leaks. `tools.packcheck.test_manifest -k hard_code`: OK. No `testdata/rapid` file.
- (f) CI: read at the final head; see the PR body.

## Pre-work for the next agent
- Exact next step: EL asks SR once for the Tier 1 read at the green head (migration: plus one independent role read, EL or C1 not the author of the SQL). If #1580 merges first with 0072, this PR renumbers to the next free number (a rename; no SQL change, no fresh independent read, A1226).
- Open questions (owner): the tenant switch has no epoch (EXE-06; Architect), as named above.
- Files to read first: `services/core/trust/recorder/scopebrake.go`, `services/core/execution/brake/epoch.go`, `services/core/migrations/0072_kill_switch_scope_epoch.sql`.
- Do not touch: migration 0071 and earlier (on main).

# Session 2026-12-23 06:25 WAT · EXE-12 (noema#1541, renumber)

## Session summary
- What changed (PR links): noema#1541 merged `origin/main` at `ef305b191` (no rebase; the migrations README conflict keeps both entries, main's `0072_record_event_v6_signing_label.sql` first), then renamed `0072_kill_switch_scope_epoch.sql` to `0073_kill_switch_scope_epoch.sql`.
- Why: noema#1580 merged first with migration 0072; ruling A1733 (whichever merges second renumbers). A renumber needs no re-read (A1226).
- Risks, and how they are contained: the rename changes the number only, in the file's header comment, its README entry and four Go comments (`execution/ledger/spend.go`, `execution/ledger/scope_spend_test.go`, `platform/db/kill_switch_scope_epoch_test.go`, `trust/recorder/scopebrake.go`). No SQL statement changed: the file's body with `0072` replaced by `0073` in comment lines equals the new file byte for byte (`diff` empty). Earlier sections of this file that say 0072 are kept as written; they describe the head they were written at.
- Ordering: main's migration numbers already have gaps (0002, 0009, 0022, 0051, 0057), so the runner tolerates a gap; 0073 runs after main's 0072.
- Tests added: none (rename only). Regression cases added: none. Debt entries: none. Conflicts raised: none.
- QA: `go vet ./...` clean; `go test -count=1 ./platform/db/...` passed against a local Postgres 16 with pgsodium (TestEveryTenantTable and both 0073 tests included); `go test ./execution/... ./trust/recorder/...` passed; the hard_code packcheck passed; gitleaks over `origin/main..HEAD` found no leaks; `git diff --stat` of the renumber commit touches only the six files above.

## Pre-work for the next agent
- Exact next step: EL asks SR once for the Tier 1 read at the green head (plus the one independent migration read).
- Open questions (owner): none.
- Files to read first: `services/core/migrations/0073_kill_switch_scope_epoch.sql`.
- Do not touch: migration 0055 and 0072 (on main).

# Session 2026-12-23 12:00 WAT · EXE-12 (noema#1177: 0074 carries 0073's epoch stamping; A1769, A1826)

## Session summary
- What changed (PR noema#1177): main merged after noema#1541 (merge `b6445410b`, no rebase; the conflicts in `migrations/README.md` and this file keep both sides, main's 0073 entry first). Red `ee9c3426a`: new `platform/db/kill_switch_scope_chain_test.go`, `TestAfterTheWholeChainAnEngageStampsTheEpochAndARepeatKeepsTheAttribution`; it fails at the red (an engage leaves `last_engaged_at` at the epoch), and so does 0073's own `TestAScopeRemembersItsLastEngageAcrossAClearAndARepeat`, because 0074 ran after 0073 and replaced `kill_switch_scope_apply_t` without the stamping. Green: 0074's `UPDATE` now carries 0073's `last_engaged_at = CASE WHEN p_on THEN clock_timestamp() ELSE last_engaged_at END`; the header and the README entry say why.
- Finding: 0073 already carries the same `IF v_prev IS DISTINCT FROM p_on` guard, so after the green 0074's function body is 0073's word for word (comments aside; checked with `diff`). 0074 adds only the restated OWNER, REVOKE and GRANT lines (no-ops) and the tests. No meaning conflict between 0073 and 0074. 0055 and 0073 are not touched.
- Why: A1769, A1826 (interim rulings, relayed): "#1177 gets the epoch clause in 0074".
- Risks, and how they are contained: Tier 1 migration SQL change after C2's read (A1836), so SR reads again and one more independent read of 0074 is needed. The structural test still pins owner, SECURITY DEFINER, search_path and grants.
- Tests added: `TestAfterTheWholeChainAnEngageStampsTheEpochAndARepeatKeepsTheAttribution` (REQ-EXE-008, INV-03, INV-12). Regression cases: the same test. Debt entries: none. Conflicts raised: none.
- Adversarial QA (local Postgres 16 with pgsodium through testpg): hand mutants of 0074, each caught: (1) guard to `IF true` → the chain test, 0073's epoch test and the repeat test fail; (2) stamping on every change (`last_engaged_at = clock_timestamp()`, a clear moves it) → the chain test and 0073's test fail; (3) stamping with a time an hour back → both fail; (4) the stamping removed (the red itself) → both fail. Boundary cases: a never-seen scope, a repeat engage, a repeat clear, a clear after an engage, the other tenant and concurrency stay covered by 0055's and 0073's tests, all green. `go vet ./...` clean; `go test -count=1 ./platform/db/... ./execution/... ./trust/... ./cmd/ops/...` pass (TestEveryTenantTable included); hard_code packcheck OK; gitleaks over `origin/main..HEAD`: no leaks. `git diff origin/main --stat`: 0074, the migrations README, the two `platform/db` test files and this file.

## Pre-work for the next agent
- Exact next step (EL): SR re-read (migration SQL change) and one more independent read of 0074 (C2, A1836); then noema#1168's 0075 carries both.
- Open questions (owner): none.
- Files to read first: `migrations/0073_kill_switch_scope_epoch.sql`, `migrations/0074_kill_switch_scope_repeat_keeps_attribution.sql`.
- Do not touch: migrations 0055 and 0073.

# Session 2026-12-24 17:00 WAT · EXE-12 (noema#1177: migration 0074 withdrawn)

## Session summary
- What changed (PR noema#1177): `0074_kill_switch_scope_repeat_keeps_attribution.sql` is removed; it was never on `main`. The body of its function equals 0073's (compared by script, comments and white space aside), its owner and its grants too, so it changed nothing and would only have cost a read (SR2's note; SoT §52). The two tests stay and now hold 0073 and every later replacement to both properties. The number 0074 is free and is left as a gap.
- Why: A1826 asked for 0073's epoch clause to be carried into 0074 so that 0074 would not undo it. With no 0074 there is nothing to undo.
- Tests added: none; none weakened. Regression cases, debt entries, conflicts: none.
# Session 2026-12-24 · EXE-12 · G2 (the whole-tenant switch keeps its epoch; stacked on noema#1177)

## Audit (done_when against `main`, for this card)
| done_when | What `main` satisfied | What this adds | Missing |
|---|---|---|---|
| a scoped engage voids open grants | 0073 and `execution/brake/epoch.go`: a grant issued at or before the engage is not spent, also after the clear (`TestAGrantIssuedBeforeAnEngageIsStillStoppedAfterTheClear`) | the same for the whole tenant (0076; A1959) | nothing |
| refuses new ones | `trust/recorder/scopebrake.go` for a scope, the tenant's switch in `trust/recorder/recorder.go` | nothing | nothing |
| cancels queued work | an unspent grant is the only thing a write waits as; it is dead by the epoch | the tenant-wide case of it | nothing |
| fences in-flight work, reconciled, never re-dispatched | `execution/controller/inflight_engage_test.go` on a simulated store | nothing here | the same on the real store, with the Outcome verifier (the next pull requests) |
| the Record names the scope and the operator | `KILL_SWITCH_CHANGED` with `scope_kind` and `scope_key` | nothing | the clear of a scope (the next pull request) |
| the documentation states the limit | `cmd/ops/SCOPED_BRAKE.md`, one sentence | nothing | corrected in the next pull request |

## Session summary
- What changed (branch `feat/EXE-12-tenant-epoch`): migration 0076 (`tenant.kill_switch_engaged_at` and the trigger `tenant_kill_switch_epoch`); `execution/ledger/spend.go` reads it with the switch and gives it to `brake.Stopped` as the tenant's mark.
- Why: A1959; REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-17. Clearing the whole-tenant switch brought back every grant that was open when the tenant was stopped, by the Record verifier after a chain break or by an operator.
- Risks, and how they are contained: Tier 1 migration (SR and one independent read, A685). The guard on who may clear (0017, 0042) is another trigger and is not touched; no privilege changes. The stamp is the trigger's, so every path that engages is covered, also the verifier's plain UPDATE. A database clock that jumps back cannot move the mark back.
- Red: `cab6c1618`: "the old grant after the clear: {Spent:true ...}, err <nil>; want WritesDisabled", for both ways of stopping the tenant.
- Tests added: `platform/db/kill_switch_tenant_epoch_test.go` (four), and in `execution/ledger/scope_spend_test.go` `TestAGrantIssuedBeforeATenantWideStopStaysDeadAfterTheOperatorClears` and `TestAnotherTenantsStopIsNotThisTenants`. Regression cases added: the first of the two. Debt entries: none. Conflicts raised: none.
- `newWorldDSN` in `execution/ledger/world_test.go` is the same helper noema#1168 adds, byte for byte, so the two merge without a conflict.

## Adversarial QA
- Hand mutants, 6: the stamp on a repeat, the mark lost at a clear, a hand-written mark kept, the upgrade's stamp removed, the tenant's mark left out of the spend are each killed by a named test; the epoch read without its tenant survives because row security (0030) already hides every other tenant's row from the login.
- Wrong tenant: another tenant's stop and clear leaves this one's grants alone. Wrong identity: trust, execution, outcome and the Record verifier cannot write the mark; a superuser's plain UPDATE of it is undone by the trigger.
- Upgrade: a tenant stopped when 0076 runs takes the clock then. A tenant stopped and cleared before 0076 is not remembered; the grants of that time have expired or are open to a spend as before.
- `TestEveryTenantTable` passes. Overlap: the open pull requests noema#1584 to noema#1597 and noema#1625 also edit `execution/ledger/spend.go` (other lines; it merges textually) and the two test files (a conflict of added text); noema#1168 adds the same test helper.

## Pre-work for the next agent
- Exact next step: SR and one independent read of 0076 after noema#1177 merges.
- Open questions (owner): none.
- Files to read first: `migrations/0076_tenant_kill_switch_epoch.sql`, `execution/ledger/spend.go`.
- Do not touch: migrations 0006, 0017, 0042, 0073, 0074.

# Session 2026-12-24 · EXE-12 · G2 (the operator clears a scope; queued and in-flight work; stacked on `feat/EXE-12-tenant-epoch`)

## Audit (done_when against `main`, for this card)
| done_when | What `main` satisfied | What this adds | Missing |
|---|---|---|---|
| a scoped engage voids open grants and refuses new ones | migration 0073, `trust/recorder/scopebrake.go`, the spend | the refusal of a grant issued under the brake, on the composed stack (`TestAnUnknownWriteUnderAnEngagedScopeHandsOffAndNoGrantOfTheScopeIsDispatched`) | nothing |
| cancels queued work | nothing on the composed stack | `TestAWriteQueuedWhenItsScopeIsEngagedIsCancelledAndStaysCancelledAfterTheClear`: a decided write that waits is an open grant; it is voided `WRITES_DISABLED`, also after the clear | nothing: there is no other queue of writes |
| fences in-flight work, which is reconciled and never re-dispatched | `execution/controller/inflight_engage_test.go`, on a simulated store and target | `TestAWriteInFlightWhenItsScopeIsEngagedIsReconciledByReadingAndNeverDispatchedAgain` (capability and principal): PostgreSQL, the target's own binary, the reply really lost, the scope engaged before the verification; receipt `OUTCOME_UNKNOWN`, verdict `ACHIEVED` by a read, one dispatch, no second one under the brake or after the clear. When the target cannot be read the verdict stays `UNKNOWN` and the run hands off | nothing |
| the Record names the scope and the operator | the engage | the clear: `KILL_SWITCH_CHANGED` and `SECURITY_EVENT` `KILL_SWITCH_CLEARED` with `scope_kind`, `scope_key` and the actor `admin:<certificate name>` | nothing |
| the documentation states the limit | one sentence | `cmd/ops/SCOPED_BRAKE.md`: the effect on open, queued, new and in-flight work, what the brake does not do, and who may clear | nothing |

## Session summary
- What changed (branch `feat/EXE-12-scope-clear`): `execution/controlplane/scope.go` (`Engage` moved, `Disengage` new), `cmd/ops/opslistener/brakes.go` (`:clear` on the scoped route), the runbook and its request file, three READMEs, the in-flight proof in `cmd/core/exe12_inflight_test.go`.
- Why: A1959 replaces the "engage only" words of A866; REQ-EXE-008, REQ-OPS-002, REQ-SEC-006; INV-03, INV-07, INV-11, INV-12, INV-17.
- Risks, and how they are contained: a clear is a wider act than an engage. It needs the ops listener's verified client certificate, a role that may clear, and the admin emitter login; the verification role is refused and the refusal is recorded; Trust and Execution have no privilege on `kill_switch_scope_apply_t`. A clear revives no grant (0073, 0076).
- Red: `803c3b157`: `:clear` answered 400 `bad_request`, and the control plane had no clear. The in-flight tests passed on their first complete run: they prove what the code already did, so they have no red; their mutants are below.
- One test case was replaced, not dropped: "a clear" stood in the list of refused actions; `:release` now stands there, and the refusals of a clear have their own tests.
- Tests added: `cmd/ops/opslistener/brakes_test.go`, `execution/controlplane/disengage_test.go`, `cmd/core/exe12_inflight_test.go`. Debt entries: none. Conflicts raised: none (A1959 is the ruling on A866).

## Adversarial QA
- Hand mutants, 13: 10 in the clear (role check, repeat, engage for clear, tenant scope, event dropped, actor and scope dropped, body accepted, certificate not checked, any action read as a clear) and 3 for the in-flight proof (the epoch ignored, the engaged state ignored, a lost reply read as acknowledged), each killed by a named test.
- Two clears at once record one change (`-race`). A crash between the change and its event leaves the scope engaged. Wrong tenant: the login serves one tenant.
- A certificate names a machine-held key, so the operator is as strong as that key's custody; the signed operator identity is TRU-22's work.

## Pre-work for the next agent
- Exact next step: SR reads this after `feat/EXE-12-tenant-epoch` merges.
- Open questions (owner): none.
- Files to read first: `cmd/ops/SCOPED_BRAKE.md`, `execution/controlplane/scope.go`.
- Do not touch: the database guard on who may clear (0017, 0042, 0073).

# Session 2026-12-24 21:40 WAT · EXE-12 · the switch works over the ops listener

## Session summary
- What changed: `execution/controlplane/switch.go`: the act inside the transaction uses the context with the switch's own deadline.
- Why: the free rehearsal of the G2 adversarial cases got 500 from the ops listener for every brake. The listener passes the request's context, which has no deadline; the Record refuses an append without one, so the whole act was undone. No kill switch and no scoped brake could be set or cleared over that route. The earlier tests gave a context with a deadline, which hid it.
- Risks, and how they are contained: none new; the act and its event are still one transaction (EC-E16).
- Tests added (REQ-EXE-008, REQ-OPS-002, REQ-AUD-001): `TestAnActWithoutACallersDeadlineIsMadeAndRecorded`, `TestEngagingAScopeWithoutACallersDeadlineIsMadeAndRecorded`.
- Regression cases added: the two tests. Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants: `inTx` gives the caller's context to the act again: both tests fail. The act ignores a failed append: `TestAFailedAppendLeavesTheSwitchAsItWas` fails.
- The other places of the core that append inside a transaction helper were read (`cmd/ops/freezes.go`, `trust/modes/modestore`, `outcome/handoff`): each sets the deadline before its helper.

## Pre-work for the next agent
- Exact next step: noema#1770 merges this branch: its `scope.go` uses the same helper.
- Open questions (owner): none.
- Files to read first: `services/core/execution/controlplane/switch.go`.
- Do not touch: nothing further.
# Session 2026-12-25 00:20 WAT · EXE-12 · G2 (a clear moves the mark)

## Session summary
- What changed: in migration 0076 (not merged yet) a clear also moves the mark of the last stop, for the whole tenant (`tenant_kill_switch_epoch`) and for a scope (`kill_switch_scope_apply_t`, 0073's body with that one change). No Go behaviour changes; two comments.
- Why: found by G2's adversarial review. A decision can read "not stopped" just before a stop is committed and commit its grant just after, with an issue time later than the engage. The spend refused it while the stop was in force, and the clear then made it spendable. With the mark at the clear, every grant issued before the clear stays dead (INV-03, REQ-EXE-008, A1959).
- Risks, and how they are contained: it stops more, never less. A decision that began before a clear and ends after it issues a grant that is refused, and is made again.
- Tests added: `TestAGrantIssuedWhileAStopIsInForceStaysDeadAfterTheClear` (tenant, capability, principal; the real functions and the operator's login). Three existing assertions said that a clear leaves the mark where the engage put it. They now say that it moves to the clock at the clear, never back, and that a repeat of the clear changes nothing.
- Hand mutants, each caught: the tenant's mark only at an engage; the scope's mark only at an engage; the mark moved by a repeat.
- Regression cases added: `services/core/execution/ledger/scope_spend_test.go`. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR and the one independent read of 0076, which had not been read by C1 yet.
- Open questions (owner): none.
- Files to read first: `migrations/0076_tenant_kill_switch_epoch.sql`.
- Do not touch: migrations 0006, 0017, 0042, 0073.

# Session 2026-12-25 13:45 WAT · EXE-12 · G2 · a certificate alone never clears a scoped brake (A2165; SR2 on noema#1830)

## Session summary
- What changed: `POST …/brakes/{kind}/{key}:clear` answers 403 `PERSON_REQUIRED` and asks nothing of the control plane. A2165 amends A1959: a clear needs the person's own fresh sign-in. noema#1828 brings that sign-in and gives the same answer without it.
- Until noema#1828 merges, an engaged scope stays engaged, as on `main`. That holds for a scope a tripwire engaged too (EXE-13).
- Not changed: the tenant's own `kill-switch:clear` on `main` still takes a certificate alone. A2165 covers it, and noema#1828 closes it.
- Test: `TestACertificateAloneNeverClearsAScope`, seen failing first, locally (200, and the scope was cleared). It replaces the test of the rule that A2165 withdrew.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: merge noema#1828 after this release; its `brakes.go` and `brakes_test.go` replace these.

# Session 2026-12-26 11:35 WAT · EXE-12 · G2 · an authorised person clears a scoped brake (A2165, A2223)

## Session summary
- What changed: `POST …/brakes/{kind}/{key}:clear` clears one scope for the person whose operator token the request carries, beside the operator certificate. The token is the one that a mode change and the opening of a handoff already use (`trust/operator`, OD-P-321): permission `brake.clear`, bound to the tenant, the scope kind and the scope key, used once.
- Why: A2165 stopped a certificate from clearing a scope, and no other route could. A scope that was engaged, by a person or by a tripwire, had no way back.
- Fails closed: with no operator settings the answer is still 403 `PERSON_REQUIRED`; with no step-up policy it is 403 `STEP_UP_REQUIRED`. No value is set here (AGENT-16).
- Record: a clear names `operator:<name>`; a known person who may not clear is recorded as `KILL_SWITCH_CLEAR_REFUSED` with the reason. The token is spent in the same transaction as the change (migration 0105, no new migration).
- Tests: `cmd/ops/brakes_test.go` (real PostgreSQL), `cmd/ops/opslistener/brake_clear_test.go`, `trust/operator/brake_test.go`. `TestACertificateAloneNeverClearsAScope` is unchanged and passes.
- Hand mutants, each caught: no permission check; no step-up check; the token not spent; the Record naming the certificate's role; the scope kind out of the hash; the certificate alone passed on; the route not wired.
- Not changed: the tenant's own `kill-switch:clear` still takes a certificate alone, as on `main`. noema#1828 closes it.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: noema#1828 brings the console's own sign-in for the same act. Its `brakes.go` and `controlplane` changes overlap this one; the second to merge takes the first in.

# Session 2026-12-26 17:00 WAT · EXE-12, EXE-10 (A2268: only a person clears a stop)

## Session summary
- What changed (PR noema#1830): red `51d01bd18`, then the green. The tenant's `kill-switch:clear` accepted the operator's certificate alone. It now needs the person's own token (`brake.clear`, a fresh sign-in, made for that clear), as a scope's clear does: 403 `PERSON_REQUIRED` without one. The check is in the control plane (`controlplane.Switch.Clear` and `Disengage`, `person.go`), so code inside the process cannot clear without a person either.
- Why: A2268; REQ-EXE-008, REQ-OPS-002, INV-03, INV-12.
- Risks, and how they are contained: a process with no operator settings clears nothing (AGENT-16); it can still stop. The token is spent in the transaction of the clear (INV-17). A refused clear is on the Record with its reason and spends nothing.
- Tests added: `execution/controlplane/person_clear_test.go`; `cmd/core/exe12_brake_no_restart_test.go` (the composed core stops and resumes for a capability and for a principal with no restart); the tenant's clear in `cmd/ops/brakes_test.go` and `cmd/ops/opslistener`. The EXE-10 no-restart test, the in-flight tests and the drills now clear as a person. One test went: a certificate alone clears the switch, which was the defect; the test that it never does replaces it.
- The composed test first counted every command at the target; a scope is read inside the spend, after the read that revalidates the grant, so that read may still arrive. It counts writes now. A mutant that has Trust ignore the scope fails it.
- Mutants: twelve, each caught (the four conditions of the check, the joined fault, the scope's check, the tenant branch, the permission, the fresh sign-in, the two route guards, the scope the route asks for).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads the change (Tier 1: execution and the ops listener).
- Open questions (owner): none.
- Files to read first: `services/core/cmd/ops/SCOPED_BRAKE.md`, `services/core/execution/controlplane/person.go`.
- Do not touch: the certificate's right to stop.

# Session 2026-12-27 21:00 WAT · EXE-12

## Session summary
- What changed (PR links): noema#1830, one push round for the findings of SR, SR2 and C1 on `5a1c2ef0c`. Red `d0be22be9`, green `e0dba5742`.
- Why: migration 0221's `UPDATE public.tenant ... WHERE kill_switch` is a silent no-op for the migration login. The tenant table forces row security (0030), the migration login is not a superuser and has no BYPASSRLS, and no policy names it, so the UPDATE matches no row and says nothing. A tenant that is stopped when the file runs then keeps the epoch (1970), and the grants open at that stop come back at its clear (INV-03). The old test (`TestASwitchThatIsOnWhenTheMigrationRunsTakesAnEpochThen`) runs as a superuser, which bypasses row security, and could not see it. Verified by the new test failing at `d0be22be9`: the engaged tenant has 1970-01-01 after the upgrade.
- Fix: the migration's owner lifts `FORCE ROW LEVEL SECURITY` for that one statement and puts it back, in the file's own transaction (`ALTER TABLE` takes the table's strongest lock, so no other session reads the table without the force). The file was never merged, so it is not an edit of a merged file; it needs one more independent read (A685).
- Also in this push: `testdata/merged_migrations.sha256` lists 0217 and 0218 (their bytes are `origin/main`'s, checked with `git show origin/main:`); the migrations README says how 0224 aborts on a database that already holds two questions of one round and the query that finds them (the SQL is not edited); `contracts/README.md` says minor 4.14 holds two additive changes.
- Risks, and how they are contained: if the migration login does not own the table the `ALTER` fails and the migration stops with an error (not silent). A mutant that drops the closing `FORCE` fails four tests (`TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant`, `TestEveryTenantTableRefusesCrossTenantAccessForEveryRoleThatReachesIt`, `TestTenantForcesRowSecurityWithOnePolicyPerRoleGroup`, `TestForcedRowSecurityOnTenantDoesNotBreakForeignKeyChecksOfANonSuperuserOwner`). A mutant that drops the opening `NO FORCE` fails the new test.
- Tests added (REQ, INV, US or EC IDs): `TestASwitchThatIsOnWhenTheNonSuperuserMigrationLoginRunsTakesAnEpochThen` (REQ-EXE-008; INV-03, INV-17). `nonSuperLogin` was split out of `nonSuperMigrated` (a test helper, no behaviour change).
- Regression cases added: the same test.
- Debt entries: none.
- Conflicts raised: none new.

## Pre-work for the next agent
- Exact next step: SR and one independent reader read the changed 0221 (A685).
- Open questions (owner): none.
- Files to read first: `services/core/migrations/0221_tenant_kill_switch_epoch.sql`, `services/core/platform/db/kill_switch_tenant_epoch_nonsuper_test.go`.
- Do not touch: `0224_one_question_per_round.sql` (its SQL is not edited, A685).

# Session 2026-12-28 · EXE-12 · the Record of a clear names the person (A2268; audit question)

## Audit (AGENTS §3a, §3b)
| Question | What `main` already asserts | Missing |
|---|---|---|
| Clear writes events naming the person (tenant) | `switch_test.go` `TestAdminClearsTheSwitchWithTwoEvents`: actor `operator:<person>` | the payload role, the object, the spent-token row |
| Same for a scope, with the scope | `disengage_test.go` `TestAnOperatorClearsAScope...`: actor, `scope_kind`, `scope_key` | the payload role (proof the person check passed) |
| No person / no `brake.clear` / stale sign-in: nothing changes, refusal on the Record | `person_clear_test.go` `TestOnlyAPersonWho...` | who the refusal names (person vs certificate) |
| Replayed sign-in writes nothing | `TestAPersonsTokenClearsOneStopOnce` | the spent row's `spent_by` |
| Malformed person, person on the verify role | nothing | added |
| A refusal or a failed append leaves the token unspent | nothing | added |

Overlaps (§3b): open PRs list checked; none touches `services/core/execution/controlplane` (the PRs that touch `cmd/ops` are the corrections ones, not the brake clear). Cut from `origin/main`. Non-test code is not edited.

## Session summary
- What changed: four tests added to `services/core/execution/controlplane/person_clear_test.go` (the file was already on main with three; none edited).
- Tests added: `TestAClearOnTheRecordNamesThePersonTheScopeAndThatTheCheckPassed`, `TestARefusedClearOnTheRecordNamesWhoAsked`, `TestAMalformedPersonClearsNothingAndWritesNothing`, `TestARefusedOrUnrecordedClearLeavesTheTokenUnspent` (REQ-AUD-001, REQ-EXE-008; INV-03, INV-12, INV-17; EC-E16; A2268). Real PostgreSQL, no fakes.
- Result: they passed at once (no defect in non-test code, so there is no red commit). Hand mutants, each caught: (a) actor `admin:` instead of `operator:` (new test and four old ones); (b) `scope_key` dropped from the event (new test and three old); (c) a Record event written before the person check (five tests); (d) a spent sign-in accepted twice (three tests, one new); (e) `brake.clear` check dropped (`TestOnlyAPersonWho...`); (f) fresh sign-in check dropped (two tests); (g) role `OPERATOR` replaced by `ADMIN` (only the two new tests catch it).
- Observation, not a defect: the tenant's own clear carries no `scope_kind`; the scope is the tenant and is named by the event's object reference (the tenant). The test pins that. Adding `scope_kind: TENANT` would change a payload; not done (not in the allowlist, a decision for EL).
- The control plane has no certificate field: the principal is the person's token name, set in `cmd/ops/brakes.go`; the certificate's subject is never passed in, so "principal, not subject" is proved by the actor and role of the event, and by the composed test in `cmd/ops`.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads (Tier 1 path, test only).
- Open questions (EL): whether a TENANT scope word belongs in the clear's payload.
- Files to read first: `services/core/execution/controlplane/person.go`.
- Do not touch: the certificate's right to stop.
