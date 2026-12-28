Task ID: TST-11 (assigned by the Steward, A1456; the work merged in noema#1531 under the provisional name TST-FLK-02).

# Session 2026-12-17 · TST-11 (was provisional TST-FLK-02; real ID from the Steward, A1456) · platform/db test timeout (IL)

## Session summary
- What changed: `testpg.NewMigratedDatabase` (one template database per test binary, migrated and pgsodium-bootstrapped once, copied with `CREATE DATABASE ... TEMPLATE` per test); `platform/db`'s `migrated`/`migratedDSN` use it. Tests of the runner itself still call `testpg.NewDatabase` and migrate by hand. No timeout, setting or retry changed.
- Why (A1445): `tests (0)` of core.yml hit `panic: test timed out after 10m0s` in `platform/db` on noema#1516 (job 154515658811, run 50112664692; runs 50103608485, 50101907683, 50079434245 too) and passed on a re-run.
- Cause, measured from CI logs: `platform/db` is one serial package (no `t.Parallel`, 351 tests, 115 call `migrated`). Each of those 115 creates a database, runs the pgsodium bootstrap (`CREATE EXTENSION`) behind a server-wide advisory lock (`internal/testpg/testpg.go`, `bootstrapSigning`, lock 7770001) and then runs all 64 migrations again (`platform/db/schema_test.go`, `migratedDSN`). Shard 0 runs about four test binaries at once against ONE Postgres container (`.github/workflows/core.yml`, "Test this shard"), so the package's wall time follows the load of its neighbours: 290 s and 299 s with a quiet shard (runs 50107230547, 50113312620), 526 s twice with a heavy one (runs 50110843931, 50031477014; `trust/recorder` 239 s, `intakesources` 135 to 172 s beside it), and over 600 s on the four timeouts. `tools/ci/go_shard_weights.json` still says 107 s (the 12 Nov figure), so the shard balance does not know this.
- Local measurement (no pgsodium here, Postgres 16, `-race`, 4 cores): before 171 s, after 97 s for the package, with the same 61 failures, all of them "pgsodium not installed" in this container (same names before and after). A migration run is 210 ms and a database create 25 ms here; the CI cost of the extension install and the lock is not measurable here, so CI is the evidence for the pgsodium part.
- Risks, and how they are contained: a copy must not share rows with another and must not re-run the migrations; two tests pin both (`template_copy_test.go`). The template carries the extension and the disabled event triggers; only the database-level `pgsodium.enable_event_trigger = 'off'` setting is not copied, so it is set again on each copy. Whether the copy path holds under pgsodium is shown by CI at the head.
- Tests added: `TestMigratedTestDatabasesShareOneMigrationRun` (red first, `dcb17ab68`), `TestMigratedTestDatabasesDoNotShareRows` (REQ-TST-001, REQ-TST-004).
- Not done: other packages that migrate per test (`orchestrator/...`, `trust/recorder`) could use `NewMigratedDatabase` too; each needs its own task. The shard weight file is Steward/EL's. `platform/db` stays about 100 s of serial work locally: the slow tests are role-permission tests of 2 to 8 s each.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read the `tests (0)` time of `platform/db` at the head; if still over 200 s in CI, measure per test with `-v` on a CI run.
- Open questions (Steward): the real task ID (this one is provisional, like TST-FLK-01).
- Files to read first: `services/core/internal/testpg/testpg.go`, `services/core/platform/db/schema_test.go`.
- Do not touch: EL's branches (noema#1516).

# Session 2026-12-18 · TST-11 (was provisional TST-FLK-02) · A1468 lock release (IL)

## Session summary
- What changed: the template build of `testpg.NewMigratedDatabase` runs in `buildTemplate`, which releases `templateMu` with `defer`; a `t.Fatalf` (it ends the goroutine) in the first build no longer leaves the lock held. Red `91b0b3960`: `TestAFailingTemplateBuildDoesNotBlockTheNextCaller` ("the next caller is blocked: a failed template build left the template lock held"). No timeout change, no retry.
- Follow-ups: the shard weight file (`tools/ci/go_shard_weights.json`, still 107 s for `platform/db`) belongs to the Steward; other packages that migrate per test may adopt the helper, each under its own task. Task IDs for both are the Steward's to give.


# Session 2026-12-18 · TST-11 · follow-up 2: other packages adopt `testpg.NewMigratedDatabase` (IL)

## Session summary
- What changed: `trust/recorder` (`newWorld`), `record/chain` (`newWorldKeys`, `newPropDB`): each called `testpg.NewDatabase` and then `db.Migrate(all migrations)` in every test; each now calls `testpg.NewMigratedDatabase` with the same migrate function (the helper of noema#1531: one template per test binary). Test files only; no behaviour of the code under test changes.
- Why: follow-up named in noema#1531 (A1468, A1477). These are three of the slowest packages in the latest main run of `tests` (run 50286143582, 18 Dec): `trust/recorder` 197 s, `record/chain` 179 s, with `platform/db` 225 s (the last already fixed by noema#1531; its time varies with the load of the shard, 128 s to 225 s).
- Not adopted, on purpose: `outcome/store` (`newWorldFrom` migrates a caller-chosen set of migrations for upgrade tests, so one template of all migrations does not fit), and every package that migrates a subset or passes its own `fs.FS`. Those stay on `NewDatabase`.
- Risks: a template carries the extension and the migrated schema, and `pgsodium.enable_event_trigger` is set again per copy (the helper's code). A test that relied on a database with no `schema_migration` rows applied at a given time would see the template's; none of the three packages reads `applied_at`.
- Evidence: CI at the head (`tests (0)`, `(1)`, `(2)`); the before and after times of these packages are read from the job logs and written in the PR. A local run cannot show the pgsodium path.
- Tests added: none (a refactor with no behaviour change; the existing tests of the three packages prove it). Regression cases: none. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: read the three packages' times at the merged head; if they dropped, the next candidates by time are `orchestrator/portadapters/trust` (220 s), `cmd/core` (198 s) and `platform/redaction` (192 s), each needing its own look at how it migrates.
- Do not touch: `testpg.NewMigratedDatabase`'s single-template rule (a second key is refused).

### Follow-up 2 measured (head f5208ce25, run 50340694553, 31 checks success)

| Package | Before (main run 50286143582) | After (this head) |
|---|---|---|
| trust/recorder | 197 s | 95.7 s |
| record/chain | 179 s | 84.7 s |

`platform/db` took 263.9 s in this run's `tests (1)` on a loaded runner (main run: 225 s), so the weight file `tools/ci/go_shard_weights.json` (107 s) is stale; refreshing it needs `tools/ci/` approval and is not done.
