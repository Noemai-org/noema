# Status · EXE-06 (Core Engineer 1) · tenant kill switch, Trust side

Updated 2026-11-17. Plan task EXE-06: owner C1; REQ-EXE-008, REQ-OPS-002; Needs SEC-04 (Done in `docs/poc/execution/tasks.csv` when read); done when "PUS-06 passes: 0 GRANT_ISSUED events while the switch is on". Scope for this slice is ruling A297, relayed by the user and interim until committed (AGENTS.md section 2, item 3): the Trust-side refusal only.

## State (2026-12-18 audit, A1477): every done_when item is satisfied on main; nothing is left to build. Slices 1 to 4 below are merged. The older line "slice 1 built locally, EXE-06 is not Done" is superseded by the audit table.

Built: `recorder.Writer.Write` refuses a request with steps with `ErrWritesDisabled` while the request's tenant has `kill_switch` on, before anything is written. Not built (outside A297): the ops-API listener, the clear path with the operator identity (migration 0017 says EXE-06 adds the control plane's ops login to its rule, ruling A71), `KILL_SWITCH_*` events. The "Done when" is therefore not claimable: PUS-06's grant half is tested at the writer; the end-to-end case (switch set through the ops API, then a case that issues no grant, reads and explanations still answering) is not.

## Session 2026-11-17 17:48 WAT · slice 1: the Trust-side refusal

### Session summary
- What changed (PR links): none yet (local commits only). `services/core/trust/recorder/recorder.go` (`ErrWritesDisabled`; the read and the refusal in `Write`), `kill_switch_test.go`, `doc.go`, and `services/core/trust/README.md`.
- Why: INV-03 and REQ-EXE-008: no grant is issued while the kill switch is on. Execution already voids a grant at spend when the switch is on (E6, E8); this stops the grant being issued at all.
- Risks, and how they are contained: (1) a check-then-write window. The read is a plain `SELECT` on the caller's transaction at READ COMMITTED; the Trust login has SELECT only on `tenant` (migration 0001), so it cannot `FOR SHARE` the row, and a switch turned on after the read and before the commit is not seen. Execution's re-read inside the spend voids such a grant (existing tests: `TestKillSwitchFlippedBetweenE6AndE8VoidsTheGrant`, `TestG2TheKillSwitchStopsTheCaseBeforeAnyWrite`); not proved again here. Closing the window in Trust would need a privilege or a lock the Trust login does not have: a migration, not done. (2) The switch is read only when the request has steps, so a decision with no step records as before. (3) A switch that cannot be read (no row, a database error) is an error and writes nothing; it is never read as off. That path has no test of its own: for a tenant with no row the database already refuses the write, so no test can tell the two apart; it is by reading only. (4) A retry of a stored decision with steps is refused while the switch is on (the check is before the stored decision is read): safer, and no grant of a stored decision is returned to a caller while the tenant is stopped.
- Tests added (REQ-EXE-008, REQ-OPS-002, INV-03; PUS-06), `trust/recorder/kill_switch_test.go`, real PostgreSQL with per-tenant `trust_rw` logins: (a) switch on, one step and two steps: `ErrWritesDisabled`, zero `GRANT_ISSUED`, zero decision rows, grants and Record events; (b) the refusal is made before the first write, checked inside the caller's own transaction; (c) switch on, an ALLOW with no step, a REJECT and a WAIT each still write their record and `DECISION_MADE`, no grant; (d) switch off is normal, on stops the next write, cleared writes again, two `GRANT_ISSUED` in all; (e) another tenant's switch does not affect this tenant, in both directions, and a tenant's own switch stops it; (f) the switch is read at write time inside the caller's transaction: READ COMMITTED sees a flip made after the transaction began; REPEATABLE READ sees its snapshot (pinned, see risk 1).
- Red run (before the fix, local, commit `0a16a69e`): the four tests (a), (d), (e), (f) failed on behaviour (`one step: err <nil>, want ErrWritesDisabled`; `3 GRANT_ISSUED events while the switch is on, want 0`); (c) and the no-step half of the rest passed already, as intended (they guard against over-blocking). Test (b) was added with the fix; it fails on the red commit's code (no refusal) and on the mutant below.
- Mutants (each of `recorder.go`, each killed): check removed; check inverted; the switch read for any other tenant; the switch read across all tenants; refusing even with no step; refusing only from two steps; the check moved after the decision write (killed only by (b)). Not run: a read made outside the transaction (the `Writer` has no pool, so it cannot be written without adding one).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

### Pre-work for the next agent
- Exact next step: the control plane (SEC-04's ops identity, an ops listener, the set and clear paths, `KILL_SWITCH_CHANGED` and `KILL_SWITCH_CLEARED` events, the 0017 rule extended to the ops login by a migration, next free number per noema#183) and then PUS-06 end to end through the real Trust and Execution path. The ledger of migration numbers is on noema#183; 0029 and 0030 are taken.
- Open questions (owner): (1) the check-then-write window in Trust (Architect, EL): accept Execution's re-read as the closing guard, or give a role a lock on the tenant row in a migration. (2) Where the Trust intake maps `ErrWritesDisabled` to the public error `WRITES_DISABLED` (errors.v3) and whether the T3 step (`trust/intake/gates.go`, UNKNOWN `WRITES_DISABLED`) already stops the request first; I did not read the intake. (3) A297 is relayed and interim: it counts once committed.
- Files to read first: `services/core/trust/recorder/recorder.go` (`Write`), `kill_switch_test.go`, `services/core/execution/ledger/spend.go`, `services/core/migrations/0017_kill_switch_set_only.sql`.
- Do not touch: `execution/controller` (A297), the migrations.

## Messages
### 2026-11-17 sent/accepted · user (relaying A297) → Core Engineer 1
- Purpose: scope of EXE-06 for now: only the Trust-side refusal in `recorder.Writer.Write`; stop and report if a migration or a contract change is needed.
- Receiver used it for: the slice above. A migration was not needed (the Trust login can read `tenant.kill_switch`), and no contract change (`WRITES_DISABLED` is already an errors.v3 code).
- Evidence (PR or commit): local commits on `prep/exe06-killswitch`.

## Session 2026-11-25 · EXE-06 slice 2: the control plane (C1; A633, A666)

### Session summary
- What changed (PR links): noema#980 (draft). `migrations/0042_kill_switch_control_plane.sql`, `execution/controlplane/` (`Switch.Set`, `Switch.Clear`), `platform/db/kill_switch_control_plane_test.go`, the policy pin in `tenant_row_security_test.go`, one row in `migrations/README.md`.
- Why: REQ-EXE-008 (a control-plane operation; the Record names who changed the switch; a refused clear is on the Record), ruling A71, A633 and A666 ("as designed", migration 0042).
- Design: the control plane's login is the tenant's admin emitter login that 0011 provisions; `kill_switch_apply_t` is the one runtime path that clears, and it takes the tenant from the login. The Go type runs the function and appends `KILL_SWITCH_CHANGED` (and for a clear `SECURITY_EVENT KILL_SWITCH_CLEARED`) in one transaction, so the Record and the switch change together; C-VERIFY's clear is `ErrForbidden` with `SECURITY_EVENT KILL_SWITCH_CLEAR_REFUSED`.
- Risks, and how they are contained: (1) the database cannot tell a person from a process, so any process holding the tenant's admin login can clear; the listener's role check is the control and is not in this slice (named gap). (2) A second admin login mapped in the same tenant by the migrator would also clear; provisioning is the migrator's alone (`provision_emitter_login`). (3) The Record event is appended after the function call inside the transaction (the function returns the previous state for the payload); a failed append rolls the change back (test). (4) The migration adds two `tenant` policies for `record_append`; they match only an admin login's own tenant, and the pinned policy set test is extended, not weakened.
- Tests added (REQ-EXE-008, REQ-OPS-002, REQ-AUD-001, INV-03, INV-11, INV-12, EC-E16): in `controlplane`: set, verifier set, clear with two events, refused clear, unidentified caller, failed append both directions, tenant with no login, the next Trust and Execution transaction sees the change, incomplete switch. In `platform/db`: the function sets and clears its own tenant and returns the previous state, no direct privilege, no other login class may call it, EXECUTE only for `record_emitter`.
- Red: `2f05f64f` (tests and a stub that returns `ErrNotBuilt`; the function did not exist). One test passes on the red by design: the admin login has no direct privilege on `tenant` (a guard on an existing property).
- Mutants (each of `switch.go`, each killed): the role check removed; the SECURITY_EVENT of a clear removed; the append error swallowed.
- Regression cases added: none (not a bug fix). Debt entries: none new; see the open choices in the PR body. Conflicts raised: none.

### Pre-work for the next agent
- Exact next step: the ops listener (SEC-04 matrix, noema#505 route spelling) that maps a verified session to `controlplane.Caller` and calls `Switch`; EXE-10 (the running core learns the change without a restart); then PUS-06 end to end and OPS-03's drill. TST-03 is separate.
- Open questions (owner): whether C-VERIFY's setting path should move to the function (Architect); whether the event payload members `previous` and `role` belong in the Record contract (Architect).
- Files to read first: `migrations/0042_kill_switch_control_plane.sql`, `execution/controlplane/switch.go`, `migrations/0017_kill_switch_set_only.sql`, `migrations/0011_provision_emitter_login.sql`.
- Do not touch: `trust/**` and `outcome/**` internals (SoT section 51); the guard test of 0017.


# Session 2026-12-18 · EXE-06 · audit of main (C1; A1477 rule 1)

## Audit table

Task row (`docs/poc/execution/tasks.csv`): REQ-EXE-008, REQ-OPS-002; done when "PUS-06 passes: 0 GRANT_ISSUED events while the switch is on". Main read at `ae9161e2a`. Test results are read from the tests' code and from the merged PRs' green CI; the DB-backed tests do not run in this session's container (`schema "pgsodium" does not exist`), so CI at the merge head is the run evidence, not a local run.

| done_when item | What main already satisfies | Missing |
|---|---|---|
| 0 GRANT_ISSUED events while the switch is on (Trust side) | PR noema#703 (merged): `trust/recorder/recorder.go:63-65` (`ErrWritesDisabled`) and `:270-277` (the read of `tenant.kill_switch` on the caller's transaction, before the first write, for a decision with steps). Tests, real PostgreSQL, per-tenant `trust_rw` logins: `trust/recorder/kill_switch_test.go:67` (no grant, nothing written, 0 `GRANT_ISSUED`), `:99` (refusal before the first write, in the caller's transaction), `:128` (a decision with no step still records), `:162` (read at every write; off means normal), `:194` (another tenant's switch does not apply), `:236` (read inside the caller's transaction at write time). | none |
| The same at Execution (a grant issued before the switch is voided, nothing dispatched) | `execution/ledger/spend.go:88-94` (tenant switch read in the spend transaction, `WritesDisabled`); `execution/controller/controller.go:149` and `:229-230` (`VoidWritesDisabled`). Tests: `execution/ledger/ledger_test.go:171` (`TestKillSwitchFlippedBetweenE6AndE8VoidsTheGrant`), `execution/controller/controller_test.go:165`, `execution/e2e/g2_test.go:388` (`TestG2TheKillSwitchStopsTheCaseBeforeAnyWrite`). | none |
| Set and clear exist, only an operator clears, the Record names who | noema#980 (merged): migration `0042_kill_switch_control_plane.sql`, `execution/controlplane/switch.go`; tests `controlplane/switch_test.go:38` (set, the Record names the person), `:74` (clear writes two events), `:98` (a verifier cannot clear, the refusal is recorded), `:114` (unidentified caller changes nothing), `:135` (a failed append leaves the switch as it was), `:170` (the next transaction of Trust and Execution sees the change). `platform/db/kill_switch_test.go:19` and `:59` (no runtime login can clear). noema#797 (merged) added the `KILL_SWITCH_CLEARED` and `KILL_SWITCH_CLEAR_REFUSED` security kinds. | none |
| The route that an operator uses | noema#1013 and #1044, #1055 (merged): `cmd/ops` main and the mTLS listener (`cmd/ops/opslistener/listener.go`); noema#1125 (merged): the freeze route. `cmd/core/compose_writes_test.go:297` shows the composed writes read the tenant's own switch. | none |
| T3 stops a write step at the gate | `trust/intake/a1257_step_test.go:61`; `orchestrator/portadapters/trust/writes.go` and `killswitch.go` (WRITES_DISABLED). A confirmation still resolves while the switch is on: `trust/recorder/confirmrequest_test.go:389`. | none |

Conclusion: EXE-06 is complete on main. No code is built in this task; this file is the whole change. The board row says "In progress"; the Steward owns `tasks.csv` and I have not edited it.

## Overlap with #1516 (A1477 rule 2)

`git diff origin/main...origin/integ/gw1 -- <path>` for the paths this task reads: `trust/recorder/recorder.go` (38 lines changed: the packet binding, A1337; the kill-switch read at `:270-277` is untouched), `execution/ledger` (two test files only), `execution/controller/controller.go` (key fields and `SlotKey`, no kill-switch line), `execution/controlplane` and `cmd/ops/opslistener` (no change), `cmd/ops/main.go` (one `strings.TrimSpace`). I edit none of them, so this task is cut from `origin/main` and is not stacked.

## Not done

Nothing that the done_when names. Not run: the DB-backed tests above (container without pgsodium); CI at the merge heads is their evidence.

## Pre-work for the next agent
- Exact next step: the Steward sets the board row from the table above. The scoped brake (EXE-12) is a separate task.
- Do not touch: migrations 0017 and 0042 (guard tests).
