# services/core/orchestrator/investigations

Date: 2026-12-06 · Status: built; used by cmd/core, recovery and the follow-up resolver

## What this is for

The store of the investigation projection (PERD 28.2). It keeps one row per investigation and moves it one version at a time, appending the `INVESTIGATION_STATE_CHANGED` Record event in the same transaction. The Record comes first: if the append fails, neither the event nor the move remains. The orchestrator runners, the recovery pass and the investigation route use it.

## Tasks and requirements

- STM-01 – Investigation projection... – Done per tasks.csv (slice 2 is this store).
- STM-05 – Recovery of investigations and the stored session – In progress per tasks.csv (`SessionOf`, migration 0036; `status/STM-05-recovery-stored-session.md`).
- STM-07 – no row in tasks.csv; named in code and `status/STM-07-*.md` (verified issuer, migration 0039).
- REQ-STM-001, REQ-AUD-001, REQ-SEC-004; INV-12, INV-30.

## What is done

- `store.go`: `Store.Start` (idempotent per recorded input, confirmed against the Record), `Store.AppendChange` (the orchestrator `Recorder`, compare-and-swap on version), `Store.PrincipalOf`, `Store.Read`, `Store.SessionOf`; `bycorrelation.go`. `move.go` is the one place that moves a row.
- `lapse.go` (AMB-05): `Lapses.Apply` applies the one lapse that is due (`CLARIFICATION_EXPIRED`, or a move to DORMANT or EXPIRED), and `Store.Resume` records `INVESTIGATION_RESUMED` and takes a DORMANT investigation back to INTERPRETING. Each is one transaction with its Record event. A lapse is judged from Postgres and the Record at the core's own clock, while it holds both locks, so it never goes over an answer.
- `inbox.go` (OUT-04): `Store.Accept` puts an inbound event in the inbox once, with `INBOUND_EVENT_RECEIVED` in the same transaction on each conversation about its subject that waits or is under way, or on the latest one when none does; `Store.OpenEvents` and `Store.Settle` say what an event still has to reach and close it.
- `waittrigger.go` (OUT-04): `Store.Trigger` takes a WAITING investigation to EVALUATING once, for a notice or for its time, and keeps the trigger beside it; `Store.Owed` finds the evaluations a stopped process left. `move.go` keeps the time a WAIT named with the move to WAITING, and `AboutOf` reads it for the wait that stands now, never an earlier one's. Migration 0127.
- `repeat.go` (A2160): `Store.Repeat` records the next repeat of an evaluation of an ended wait that failed, or takes the investigation to ESCALATING when the last one failed, with one `OPS_ALERT_RAISED` (`{"reason": "EVALUATION_REPEATS_FAILED", "repeats": n}`) in the transaction of the move. A repeat is one `INVESTIGATION_RESUMED` event whose object is the investigation (`{"investigation_id", "state_version", "repeat"}`); a person's resume names the intent. `RepeatsOf` counts them for one evaluation, so the count is the Record's and outlives a process (INV-30). The caller has Trust record its ESCALATE before it answers that the last one failed (A2315). Example: a pack that states 3 leaves three such events and then the move and the alert.
- Migrations 0025, 0029, 0036, 0039 hold the table and its columns (see `../../migrations/README.md`).
- `store.go`: `Store.Start` (idempotent per recorded input, confirmed against the Record), `Store.AppendChange` (the orchestrator `Recorder`, compare-and-swap on version), `Store.PrincipalOf`, `Store.Read`, `Store.SessionOf`; `bycorrelation.go`.
- Migrations 0025, 0029, 0036, 0039 and 0208 hold the table and its columns (see `../../migrations/README.md`).
- The roles a new row may carry are `edge/session`'s constants (`roles` in `store.go`, PCK-07, A1072); `role_check_test.go` fails if their values and migration 0036's CHECK on `principal_role` part.
- Tests: `store_test.go`, `table_test.go`, `read_test.go`, `bycorrelation_test.go`, `session_columns_test.go`, `issuer_column_test.go`, `lapse_test.go`.

## What is not done

- Per the old note: `Runner.RunRead` did not call `Start` yet when it was written; resume of a stranded run waits on a decision. Not re-checked here; see section 10.

## Blockers and constraints

- No industry or country term in code in `services/core` (INV-14, AGENT-04). The four powers stay separate (BD-05, AGENT-22); `trust`, `execution` and `outcome` internals are not imported across (SoT section 51, `arch-lint.yml`). Tenant and principal come only from the authenticated session (INV-12). `.github/CODEOWNERS` has no line for this folder; a PR that also touches `contracts/`, `packs/` or `AGENTS.md` is Tier 1 (AGENTS.md section 11).
- The database enforces: state is one of the machine's, a new row is RECEIVED at version 0, a row moves by one version, only state, version and time change, no delete, tenant by row-level security with FORCE, only `orchestrator_rw` touches the table. The legality of an arrow stays in the Go machine.

## What it needs

- PostgreSQL with the signing extension for `store_test.go` (the CI database has it); an `Inputs` port that confirms the recorded input.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| orchestrator | the package whose ports these adapters fill | [services/core/orchestrator](..) |
| migrations | 0025, 0029, 0036, 0039, 0208 | [services/core/migrations](../../migrations) |
| record | Record append | [services/core/record](../../record) |
| recovery | reads the stored session | [services/core/orchestrator/recovery](../recovery) |
| resumestate | reads rows | [services/core/orchestrator/portadapters/resumestate](../portadapters/resumestate) |
| cmd/core | composition root | [services/core/cmd/core](../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/investigations/`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`. (needs PostgreSQL; `store_test.go` needs the signing extension).

## Sources and gaps

- Read: old README, `store.go` names, migration headers, `status/STM-05.md`.

## Earlier notes (kept from earlier sessions)

**What it does.** The store of the investigation projection of PERD 28.2 (STM-01 slice 2). Migration `0025_investigation.sql` holds one row per investigation, unique per `(tenant, input_received_ref)`. `Store.Start` makes the investigation of a recorded input or finds the one an earlier call made (idempotent, noema#477; `created` is true for exactly one caller). `Store.AppendChange` is the `orchestrator.Recorder`: in one transaction it locks the row, refuses a change made against another state or version (`ErrStaleVersion`), appends `INVESTIGATION_STATE_CHANGED` as `core-workflows`, and only then moves the row with a compare-and-swap on the version the caller read (SR's note 2 on noema#264). If the append fails, neither the event nor the move remains (the Record comes first, EC-E16).

**REQs.** REQ-STM-001, REQ-AUD-001, REQ-SEC-004. SoT: INV-12, INV-30.

**What the database enforces** (migration 0025): the state is one of the machine's (a test compares the lists); a new row is RECEIVED at version 0; a row moves by exactly one version; a row becomes ESCALATED only from ESCALATING and only when its latest handoff was verified (0208); only the state, the version and the time ever change (column privileges); no delete or truncate; the tenant is the login's (row-level security with FORCE); only the `orchestrator_rw` role touches the table. **What it does not:** the legality of an arrow stays in the Go machine (`transitions.yaml`); the database has no copy of the table.

**Confirmation of the input (reviewer P1 on noema#490).** `Start` makes an investigation only for an input the Record confirms: the store's required `Inputs` port is asked, with the session and the request's reference and correlation, before anything is inserted, and `ConfirmWith(Lookuper)` turns a Record lookup (`record/admission.Reader` through a thin adapter in the composition root) into that confirmation: an `INPUT_RECEIVED` of the session's tenant and principal and the request's correlation. A reference it does not confirm makes no row (`ErrNoRecordedInput`). Reuse of a recorded input with another correlation is refused (`ErrRequest`, reviewer P2).

**The principal (migration `0029_investigation_principal_ref.sql`, A243, A273, A280).** Each row names the principal that started it (`principal_ref`, from the authenticated session, INV-12; never in the orchestrator's UPDATE grant). `Start` refuses another principal's Start of the same recorded input (`ErrRequest`), and `Store.PrincipalOf` returns the principal so a route can refuse another principal's request; an investigation of another tenant, or none, is `ErrNoInvestigation`. `Store.Read` is the read-only method of the investigation route (A243, interim): it returns a `Snapshot` (the state and the principal of the row, in a read-only transaction) and does not decide who may see it; the adapter in `cmd/core/wire_investigations.go` compares the principal with the authenticated session's and treats an empty one as no one's. Rows from before 0029 hold an empty principal (the CHECK is `NOT VALID`): no principal is invented for them.

**Not here (stated).** (1) `Runner.RunRead` does not call `Start` yet: the runner takes an `Investigations` port in the PR that follows noema#465 (the recorded-input check), which changes the same files. (2) Resume of a stranded run: the table has no failure state, and re-running `Trust.Decide` would record a second decision, so resume waits for that to be settled. (3) The Record-backed `Admissions` read of the INPUT_RECEIVED event.

**Tests.** `go test ./orchestrator/investigations/` from `services/core/` (needs PostgreSQL). `table_test.go` is SQL only. `store_test.go` appends signed Record events and so needs the signing extension (the CI database has it).
