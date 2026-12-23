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
