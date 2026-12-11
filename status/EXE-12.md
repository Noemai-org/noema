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
