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
