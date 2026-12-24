# EXE-10 · a tenant's kill switch is seen by the running core, with no restart

Updated 2026-12-23. All data is SYNTHETIC. Owner: C1 (plan row EXE-10; rulings A297, A309).

## Task card
- Task: EXE-10 · REQ-EXE-008, REQ-OPS-002 (PUS-06) · SoT: INV-03, INV-17 · Needs: EXE-06.
- Done when (plan): a change of a tenant's kill switch (on, then off) is seen by the running core: with it on, PUS-06 still gives 0 GRANT_ISSUED events and no dispatch; with it off, writes resume; no restart in either direction.
- Allowlist: `services/core/cmd/core/exe10_switch_no_restart_test.go`, this file. Test only: no production file changes.

# Session 2026-12-23 · EXE-10 · G2

## Why no listener process is needed
The plan row is titled "listener". The core reads `tenant.kill_switch` from PostgreSQL each time it is needed and keeps no copy: T3 (`orchestrator/portadapters/trust/killswitch.go`), the Decision Record writer inside its own transaction (`trust/recorder/recorder.go`), E6 (`execution/ledger/ledger.go`, `WritesEnabled`) and again inside the spend, E8 (`execution/ledger/spend.go`). So the next read sees a change, and there is nothing to notify. REQ-EXE-008 asks for exactly this (read on every spend, never cached). A listener would add a cached copy that can go stale.

## Audit
| Done-when item | What `main` satisfied | What this adds | What is missing |
|---|---|---|---|
| Switch on: 0 GRANT_ISSUED | `trust/recorder/kill_switch_test.go` (the Trust writer alone; the switch set by SQL) | The same, in one running core with Execution, the switch set by the control plane's own code | Nothing |
| Switch on: no dispatch | `execution/ledger/ledger_test.go` (hand-made grants; the switch set by SQL) | An unspent grant that Trust issued is voided WRITES_DISABLED; the target's own command log does not grow | Nothing |
| Switch off again: writes resume | Trust writer only; `execution/controlplane/switch_test.go` reads the column with SQL | The write that Trust refused is granted, dispatched and acknowledged after the clear | Nothing |
| No restart in either direction | No test | The same T3, Trust and Execution objects are used throughout; nothing is rebuilt | The test runs the composed parts in one process, not the built `core` binary |

## Session summary
- What changed (PR links): one new test file (this PR).
- Why: no test on `main` showed dispatch stopping and then resuming in the same running objects.
- Risks, and how they are contained: none to the product; no production file changes.
- Tests added (REQ-EXE-008, REQ-OPS-002, PUS-06, INV-03): `TestEXE10TheRunningCoreStopsAndResumesDispatchWithTheTenantsSwitchAndNoRestart`. **It passed at its first run: the behaviour was already on `main`, so no red commit is possible.** The mutants below are the proof that it can fail.
- What is real in it: PostgreSQL with the tenant's own logins; T3's `Writes` from `buildWritesInput`; the Decision Record writer behind `trustport.RecorderAdapter`; the Execution side from `buildExecutionSide`, asked through the worker's executor; `controlplane.Switch`; the synthetic case target's own binary. What is a stand-in: the plan and intent reads, and fixed evidence facts.
- Regression cases added: none (no defect found). Debt entries: none. Conflicts raised: none.

## Overlap
The two files are new. No open pull request touches them. The test uses helpers of `cmd/core/rcv04_g2_partial_test.go`.

## Adversarial QA
- (a) Hand mutants of the production reads, each restored after its run:

| Mutant | Result |
|---|---|
| 1. The Trust writer ignores the switch | Killed: Trust issues a grant while the switch is on |
| 2. The Trust writer keeps the first value it read | Killed: the same |
| 3. The Trust writer stays off once it has seen "on" | Killed: no grant after the clear |
| 4. T3 keeps its first answer | Killed: T3 says enabled while the switch is on |
| 5. T3 stays off once it has seen "on" | Killed: T3 says disabled after the clear |
| 6. E6 keeps its first answer (E8 still reads) | Killed: the grant passed revalidation while the switch is on |
| 7. E6 stays off once it has seen "on" | Killed: the new grant is voided after the clear |
| 8. E6 and E8 both ignore the switch | Killed: the write is dispatched while the switch is on |
| 9. E8 alone ignores the switch | Not killed here, because E6 stops the grant first. Killed by the existing `execution/ledger` test `TestKillSwitchFlippedBetweenE6AndE8VoidsTheGrant` |

- (b) Boundary and fault cases. Replayed: the voided grant is presented again after the clear and gives no receipt and no dispatch. Concurrent: a change between E6 and E8 is the existing ledger test named above. Wrong tenant and wrong identity: existing `TestPUS06AnotherTenantsSwitchDoesNotAffectThisTenant`, `TestVerifierCannotClearAndTheRefusalIsRecorded`. Crash at a step, empty and huge: not applicable, a test-only change.
- (c) Try to break it. A grant issued before the switch is set and **not presented while it is on** can still be spent after the clear, until it expires: the tenant switch keeps no time of its last engage, as the scoped brake does (migration 0073). This is the open question already named in `status/EXE-12.md`; this test does not assert either answer.
- (d) `git diff --stat origin/main...HEAD`: the two files above. (e) gitleaks and (f) CI: see the PR body. (g) `check_pr_trace.py`: see the PR body.

## Pre-work for the next agent
- Exact next step: review of this test; the Steward then moves the row.
- Open questions (owner): should setting the tenant switch also end the grants that are open at that moment (Architect; named in `status/EXE-12.md`)?
- Files to read first: `services/core/cmd/core/exe10_switch_no_restart_test.go`, `services/core/execution/controlplane/switch.go`.
- Do not touch: DEBT-50 (stronger sign-in for the clearing role) stays as the register says.
