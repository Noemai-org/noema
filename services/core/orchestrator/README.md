# services/core/orchestrator

Date: 2026-12-06 · Status: built (state machine, read runner, write runner); several parts open

## What this is for

The orchestrator owns the investigation: a state machine of 21 states (PERD 28.2) and SHADOWED, the end of a SHADOW case (A2137, TRU-RELEASE-2c: Trust recorded the decision it would have made; nothing is explained, escalated or sent; entered only from EVALUATING; nothing leaves it; the PERD text does not name it yet, and `test_transitions.py` names it as the one ruled addition) kept as data in `transitions.yaml`, the commands that move it, and the runners that walk a customer request through Trust, Execution, Outcome and the explanation. It decides nothing itself; it reaches the four powers only through the ports in `ports.go`. The input gateway and `cmd/core` call it; the subfolders hold its store, its timers, its recovery pass and the adapters that fill its ports.

## Tasks and requirements

- STM-01 – Investigation projection: transitions.yaml (PERD 28.2), guarded commands, optimistic lock – Done per tasks.csv. REQ-STM-001.
- STM-02 – Pending or unknown never collapses into a terminal state – Backlog per tasks.csv (code has `stm02_test.go` and `collapse_test.go`; see section 10).
- STM-03 – Composition and orchestrator write path for US-01 and US-06 – Backlog (blocked=true) per tasks.csv (code has `runwrite.go`).
- STM-04 – The core's Temporal worker – In progress (blocked=true) per tasks.csv. STM-05 – Recovery of investigations – In progress per tasks.csv. EXP-01 – Template-only explanations – In progress per tasks.csv.
- REQs cited by the code or old README: REQ-STM-001, REQ-STM-002, REQ-RCV-003, REQ-AUD-001. SoT: INV-03, INV-07, INV-12, INV-30, BD-10, AGENT-07, AGENT-21.

## What is done

- `table.go` + `transitions.yaml` (the table as data), `machine.go` (`Machine.Apply`: stale version, unlisted arrow and refusing guard are refused), `ports.go` (ports), `conversation.go` (read runner `RunRead`), `runwrite.go` (write runner `RunWrite`, `ResumeWrite`, recovery budget), `runanswer.go` (`ContinueAfterAnswer`: a fresh evaluation after an answer, AMB-05), `unresolved.go` (`askUnresolved`: an intent that is not resolved is put to Trust with no evidence and takes the arrow of its decision, AMB-02), `escalation.go` (starts the escalation workflow after a recorded ESCALATE, A827).
- `table.go` + `transitions.yaml` (the table as data), `machine.go` (`Machine.Apply`: stale version, unlisted arrow and refusing guard are refused), `ports.go` (ports), `conversation.go` (read runner `RunRead`), `runwrite.go` (write runner `RunWrite`, `ResumeWrite`, recovery budget), `recoverwrite.go` (`RecoverWrite`, the recovery pass's resume: a handoff or a hold, never a dispatch, A1953), `escalation.go` (starts the escalation workflow after a recorded ESCALATE, A827).
- `table.go` + `transitions.yaml` (the table as data), `machine.go` (`Machine.Apply`: stale version, unlisted arrow and refusing guard are refused), `ports.go` (ports), `conversation.go` (read runner `RunRead`), `runwrite.go` (write runner `RunWrite`, `ResumeWrite`, recovery budget), `runanswer.go` (`ContinueAfterAnswer`: a fresh evaluation after an answer, AMB-05), `escalation.go` (starts the escalation workflow after a recorded ESCALATE, A827).
- Tests: `machine_test.go`, `table_internal_test.go`, `conversation_test.go`, `runwrite_test.go`, `runwrite_budget_property_test.go`, `stm02_test.go`, `collapse_test.go`, `escalation_test.go`, `session_role_test.go`, and `test_transitions.py` (run by `make contracts-validate`).
- Built subfolders: `investigations/` (store), `lapse/` (timer rule), `publicstage/`, `recovery/`, `verdictlifecycle/`, `portadapters/` (adapters).

## What is not done

- A crash while the state is EVALUATING or RECOVERING returns `ErrNotResumable` and the investigation stays stuck (debt note below).
- The RECOVERY_REQUESTED event of the state-machine document is not written by the runner; whether the Record can rebuild a RECOVERING case is unconfirmed.
- A plan of more than one grant is not built. Voided-grant counts across crashes are not derived from the Record (debt, below).

## Blockers and constraints

- No industry or country term in code in `services/core` (INV-14, AGENT-04). The four powers stay separate (BD-05, AGENT-22); `trust`, `execution` and `outcome` internals are not imported across (SoT section 51, `arch-lint.yml`). Tenant and principal come only from the authenticated session (INV-12). `.github/CODEOWNERS` has no line for this folder; a PR that also touches `contracts/`, `packs/` or `AGENTS.md` is Tier 1 (AGENTS.md section 11).
- `INPUT_RECEIVED` is written by the input gateway, never by the orchestrator (A161). The recovery budget `MaxDispatchesPerKey` is configuration passed by the composition (`PERDMaxDispatchesPerKey` = 2, PERD v1.23 section 30.2, REQ-RCV-003, [ADOPTED DEC-2026-10-17]); agents never change a safety threshold (REQ-AGT-005, AGENT-16).
- `runfollowup.go` (A1973): a person's next message on an open investigation is interpreted as the next version of its intent and evaluated alone; nothing dispatched is touched.
- No state is set by assigning a field; a guard may refuse a listed arrow and can never allow an unlisted one. A timeout, a 5xx or silence is OUTCOME_UNKNOWN (INV-07).
- An UNKNOWN that the Record contradicts (Trust recorded another decision for this very input, INV-21) stays in BLOCKED_UNKNOWN as every UNKNOWN does. Its move says so (`Change.Contradicted`), and the store then writes one `OPS_ALERT_RAISED` event with it (`investigations/move.go`, A1964). ESCALATED is never written for it: no handoff was delivered (A1850).

## What it needs

- Trust, Execution and Outcome adapters under `portadapters/`; the decisions the plan lists (the Architect's ruling on the debt items below was asked on noema#576, per the old note); a Record-derived count of voids.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| investigations | projection store | [services/core/orchestrator/investigations](investigations) |
| lapse | clarification timer rule | [services/core/orchestrator/lapse](lapse) |
| recovery | recovery pass | [services/core/orchestrator/recovery](recovery) |
| verdictlifecycle | verdict to state table | [services/core/orchestrator/verdictlifecycle](verdictlifecycle) |
| publicstage | state to public stage | [services/core/orchestrator/publicstage](publicstage) |
| portadapters | adapters that fill the ports | [services/core/orchestrator/portadapters](portadapters) |
| workflows | Temporal workflows (escalation, clarification timer) | [services/core/workflows](../workflows) |
| cmd/core | composition root | [services/core/cmd/core](../cmd/core) |
| transitions.yaml | the state machine as data | [services/core/orchestrator/transitions.yaml](transitions.yaml) |
| vendored PERD 28.2 | text the table is tested against | [services/core/orchestrator/perd-28-2-state-machine.md](perd-28-2-state-machine.md) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../.github/workflows/core.yml) |
| `arch-lint.yml` workflow | CI check of the import boundaries (SoT section 51) | [.github/workflows/arch-lint.yml](../../../.github/workflows/arch-lint.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/...`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`. The table check `test_transitions.py` runs under `make contracts-validate`.

## Sources and gaps

- Read: old README, `doc.go`, file list, `escalation.go` header, test names, tasks.csv rows, `status/STM-05.md`.
- Contradiction: tasks.csv lists STM-02 and STM-03 as Backlog; code and tests for both exist. The Steward writes status; not changed here.

## Earlier notes (kept from earlier sessions)

**What it does.** Investigation projection, transition table and commands.

**REQs.** REQ-STM-001.

**Status.** G1 slice (11 Nov 2026): `ports.go` and `conversation.go`, the read-only runner of US-01 (`Runner.RunRead`: RECEIVED, INTERPRETING, EVALUATING, EXPLAINING, COMPLETED; every move applied by the Machine and recorded before the run goes on). STM-01 slice 1 built (7 Nov 2026): the table reader (`table.go`) and the pure state machine (`machine.go`). The projection table, the optimistic-lock store and the `INVESTIGATION_STATE_CHANGED` Record event are built in `investigations/` (migration 0025). The import rules and prohibitions are in `doc.go`. `INPUT_RECEIVED` is written by the input gateway, never by the orchestrator (A161, relayed, to be committed): `RunRead` refuses a turn whose `InputReceivedRef` is not a Record event ID (`recev_` and 2 to 32 letters or digits) with `ErrNoInputReceived`, before it records or runs anything. The shape proves nothing, so `RunRead` also asks the `Admissions` port (a Record read as the session's tenant) for the event the reference names and runs only if it is an `INPUT_RECEIVED` of the session's tenant and principal and the turn's correlation; a missing event, a failed lookup or any mismatch is refused the same way.

**Write path (14 Nov 2026, A204, relayed).** `WriteRunner` (`runwrite.go`) adds `RunWrite` and `ResumeWrite` over three more ports, `WritePorts{Executor, Verifier, Journal, Bindings}`, so `NewRunner` and the read path are unchanged. An ALLOW that writes walks PLANNED, EXECUTING (recorded after `Execute` returns), AWAITING_VERIFICATION, then EXPLAINING and COMPLETED on ACHIEVED, AWAITING_EXTERNAL_OUTCOME on PENDING_EXTERNAL, and RECOVERING then EVALUATING on NOT_ACHIEVED and PARTIALLY_ACHIEVED (a fresh snapshot, a new decision and grant), and RECOVERING and a stop on UNKNOWN (`ErrOutcomeUnknown`) and on COMPENSATED (`ErrCompensated`, A224: the write happened and was then undone): a new grant could apply the same write twice. A lost reply is a `ReceiptUnknown`: verified by key, never dispatched again. A voided grant returns to EVALUATING. The recovery budget is an argument with no default; when it is spent a further allowed write is `ErrRecoveryBudgetSpent`. `ResumeWrite` continues from the stored projection and asks the Journal what the Record holds for the grant. Adapters (STM-03): `portadapters/executor` (over the Execution Controller), `portadapters/verifier` (over Outcome) and `portadapters/journal` (the Record-backed Journal: GRANT_SPENT and DISPATCH_ATTEMPTED, chain verified). **Debt, stated (for the Steward; the Architect's ruling is asked on noema#576):** (1) **Closed by A216 (relayed): the recovery budget.** `WriteConfig{MaxDispatchesPerKey}` is configuration (the composition passes `PERDMaxDispatchesPerKey` = 2, PERD v1.23 §30.2 and REQ-RCV-003, [ADOPTED DEC-2026-10-17], OD-P-32); the count is derived from the Record (the Journal counts GRANT_SPENT events of the grant's idempotency key), so a crash and a resume cannot reset it. When the key is exhausted the runner still asks Trust: ESCALATE (REQ-RCV-003) takes the existing arrows (EVALUATING to ESCALATING, then ESCALATED once the handoff is verified, A1869; the public stage is `unavailable`), and any other allowed write is refused with `ErrRecoveryBudgetSpent` and not executed. **Dependency (C1, the Trust adapter):** Trust must itself decide ESCALATE once the key's dispatches reach the limit (it reads the Record); the runner is only the backstop. Voided grants are not dispatches and leave no GRANT_SPENT: this run counts them in memory, so a crash resets that count and a void loop across crashes is unbounded (nothing is dispatched by a void; debt, closing test: a Record-derived count of voids). (2) A crash while the projection is EVALUATING or RECOVERING returns `ErrNotResumable` and the investigation stays stuck. (3) The RECOVERY_REQUESTED event of the state-machine document is not written by the runner (only the state change is): whether the Record can reconstruct a RECOVERING case is unconfirmed. (4) The decision is supplied by the caller to `ResumeWrite`; loading it from the Record is the Trust adapter's work. Not built: a plan of more than one grant.

**How it works.** `LoadTable()` reads the embedded `transitions.yaml`; `Machine.Apply(inv, cmd)` refuses a command made against another version (`ErrStaleVersion`), then an arrow that is not in the table (`*IllegalTransitionError`), then a refusing guard (`ErrGuardRefused`), and otherwise returns the investigation at `Version + 1` and the `Change` for the Record. A guard can refuse a listed transition and can never allow an unlisted one.

**Tests.** `go test ./orchestrator/...` from `services/core/`: the table equals the file, each unlisted pair is refused, a random-command property, malformed tables fail closed.

`transitions.yaml` is the state machine of PERD §28.2 as data (REQ-STM-001); `perd-28-2-state-machine.md` is the vendored PERD text it is tested against (`test_transitions.py`, run by `make contracts-validate`).

**Bindings (15 Nov 2026, Codex P1 on noema#576).** `ResumeWrite` takes the decision and the stored projection from its caller, so before it reads, moves or dispatches anything it asks `Bindings.Bound` whether the decision, its one grant and the intent belong to this turn's correlation and the session's tenant and principal. `ErrNotBound` is the refusal; any other error means it could not tell. Both stop the resume with nothing executed or verified. The Trust adapter implements `Bindings` over Trust's own records; the runner does not build without it.

**A spent dispatch budget (A216, A217, A224; noema#678).** `ReceiptBudgetSpent` is a receipt class of its own: the Executor adapter returns it when the database refuses the dispatch (the key's budget is used up, A153). Nothing was spent or dispatched, so the runner does not verify. Like a voided grant it takes the existing arrow PLANNED to EVALUATING and asks Trust again (docs#206 option b, relayed, not yet committed; no new arrow), and Trust's own T12 decides ESCALATE (EVALUATING to ESCALATING). Each spent receipt counts in the run's void count, so re-evaluation is bounded by `MaxDispatchesPerKey`; if Trust still allows a write at the limit the run stops with `ErrRecoveryBudgetSpent`. The grant expires by TTL. Trust escalates earlier, at T12, when the ledger's count is already at the limit (noema#572).

**A continuation of an agent's proposal (BEN-39 P6b, A1678, A1684; 2026-12-21).** `ContinueAfterConfirmation` admits on the turn's own recorded INPUT_RECEIVED or, for an agent's proposal, its PROPOSAL_RECEIVED, with the same tenant, principal, correlation and request checks. `RunWrite`, `ResumeWrite` and `RunRead` still take INPUT_RECEIVED only. Who may answer a confirmation is the confirmation route's and Trust's check, made before the ACCEPT is recorded.

**ESCALATED means the handoff arrived (EXE-18; A1869, A1879, A1882, A1891).** Only ESCALATING reaches ESCALATED. The table has no other arrow to it: a gate rejection after its retries, the clarification round limit, a blocked unknown and an explanation go to ESCALATING through a new ESCALATE decision. The move is made only when Outcome verified the handoff (`handoff_verified`): the end of a case asks once, and the Outcome watch's sweep (`cmd/core/compose_handoff_arrivals.go`) moves the investigation when the proof comes later, for example when an operator opens the item. Migration 0208 refuses every other move to ESCALATED, whoever writes it. A tenant with no handoff setting stays ESCALATING.
