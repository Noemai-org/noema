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


# Session 2026-12-05 21:00 WAT · EXE-12 (SR finding: a repeat overwrote who changed the brake)

## Session summary
- What changed (PR noema#1177): red `29a1f43c` (`TestARepeatThatChangesNothingLeavesTheAttributionAlone`: a repeat engage or clear moved `changed_by` and `changed_at`); the green makes `kill_switch_scope_apply_t` update only when the state changes (`v_prev IS DISTINCT FROM p_on`). The 0055 header, the migrations README line and the test comment now cite the committed records (A829 in DEC-2026-12-02-architect-rulings-a826-a831; A835 and A837 in DEC-2026-12-03-architect-rulings-a835-a842) in place of "relayed, not yet committed".
- Why: A866 (an idempotent repeat writes no Record row, so the row must not name an operator who changed nothing); SR's correction of 5 Dec.
- Risks, and how they are contained: 0055 is unmerged, so it is edited in place. The function still writes no Record event: the state change and its event commit together in the route's transaction (EL, noema#1157; SR's condition 1). A repeat engage at the route records its own event there and changes nothing else in this table.
- Tests added: REQ-EXE-008, INV-03. Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step (EL, noema#1157): the route records the event of a repeat engage itself; this function reports the previous state and nothing more.
- Do not touch: the tenant switch (0017, 0042).
