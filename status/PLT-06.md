# Status · PLT-06 (Core Engineer 1) · migrations, roles, and the database the tests run on

Updated 2026-11-01. Plan task PLT-06 (owner C1+AG; REQ-DATA-001, REQ-SEC-004).

## Session 2026-11-01 17:10 WAT · PLT-06

### Session summary
- What changed (PR links): the `core` CI job now tests against a PostgreSQL 17.11 service container, pinned by the same digest as `deploy/compose`. It sets `NOEMA_TEST_DATABASE_URL`, refuses to run if the server is not 17.11, and runs `go test -race`. Branch `chore/PLT-06-core-ci-pg17`.
- Why: until now `internal/testpg` used the `ubuntu-24.04` runner's own PostgreSQL 16, so migrations, roles and the Record were never tested in CI on the major the stack runs. Approved by the Architect on 1 Nov 2026, to merge before noema#107.
- Risks, and how they are contained: trust authentication on a job-local container holding synthetic data only, so no secret is added. `-race` lengthens the job (about 30 s locally).
- Tests added: none. The existing suite now runs on 17.11 with the race detector.
- Regression cases added: the version guard fails the job if the server is not 17.11. Shown locally: with `EXPECTED_POSTGRES=16.9` the step exits 1.
- Debt entries: none.
- Conflicts raised: none.

### Pre-work for the next agent
- Exact next step: the Founder's approval and merge; then merge `main` into noema#107 so its CI runs on 17.11.
- Open questions (owner): none.
- Files to read first: `.github/workflows/core.yml`, `services/core/internal/testpg/testpg.go`.
- Do not touch: noema#94, noema#90 (held, DEBT-01).

## Messages

### 2026-11-01 (time not recorded) accepted · Architect (through the Technical Co-Founder's session) → Core Engineer 1
- Purpose: approval for a separate small PR adding a PostgreSQL 17.11 service container and `-race` to `.github/workflows/core.yml`, to merge before noema#107.
- Receiver used it for: this pull request.
- Evidence (PR or commit): this pull request.

## Session 2026-12-25 09:00 WAT · PLT-06 (G2): migration numbers above the highest on `main` (A2151)

### Session summary
- What changed (PR links): noema#1830. `main`'s highest migration is 0102. Seven of G2's migrations had lower numbers and move up, text otherwise unchanged except for the numbers and rulings they name: 0074 to 0121, 0075 to 0122, 0076 to 0123, 0078 to 0124, 0079 to 0125, 0085 to 0126, 0104 to 0127. References to them in code, tests, Compose files and documents follow.
- Why: A2151 keeps A113's strict ascending order. A renumber needs no new read (A1226).
- Left alone: HO's files (0080 to 0084, 0090 to 0098) and IO's (0100, 0101, 0103) keep the names they have in this tree. Their owners renumber them; 0103 to 0120 is free for that.
- Risks, and how they are contained: a database that stopped at `main`'s migrations must reach the same schema as a new one. A temporary test on PostgreSQL 17.11 built both and compared the catalogues: equal. No function is defined both by a renumbered file and by one of HO's or IO's.
- Tests added: none. The existing migration, role and store tests run on the new numbers.
- Debt entries: none. Conflicts raised: none.

### Pre-work for the next agent
- Exact next step: at the merge of noema#1830, read `main`'s highest number again. If it is above 0120, renumber these seven again.

# Session 2026-12-25 14:21 WAT · PLT-06

- What changed: release A+C moved to 0103 to 0116. The three copies this release carries from noema#1790 moved with it: `principal_suspension` 0100 to 0117, `confirmation_refusal_noted` 0101 to 0118, `principal_id_one_format` to 0119. The text is unchanged except for the numbers.
- Why: 0117 reads `tenant_class`, which release A now makes in 0106. Under its old number a fresh database stopped at "relation tenant_class does not exist" (seen in `platform/db`, every test).
- noema#1790 still has the old numbers and stops the same way once release A merges. Its owner renumbers there; the two sets of files must end byte-identical, or only one of them merges.

# Session 2026-12-26 22:35 WAT · PLT-06

## Session summary
- What changed (noema#1830): `0214`, `0215` and `0216` are `main`'s files again, byte for byte. This release had renumbered the migration numbers in their comments, and `Migrate` refuses a file that changed after it was applied, so a database that `main` migrated could not take the release. SR2 found it and reproduced it; G2's own upgrade check had used this branch's copies and missed it.
- Why: REQ-DATA-001; AGENTS section 7 (a migration is never edited after merge).
- Risks, and how they are contained: the comments of the three files name the placeholder numbers they had on `main`. They stay so.
- Tests added (REQ-DATA-001, US-20): `TestNoMergedMigrationIsEdited` (the checksum of each migration on `main`), `TestADatabaseThatMainMigratedTakesThisReleaseAndEqualsANewOne`, and `TestAPolicyPublishedAfterTheSpendDoesNotUndoTheWriteAndNothingIsSentAgain` in `adapters/outcome_e2e`.
- Regression cases added: the first two. Red seen at `31cc49603` (three files named).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after a pull request with a migration merges, add its line to `platform/db/testdata/merged_migrations.sha256`. A line there is never changed.
- Files to read first: `services/core/platform/db/merged_migrations_test.go`.
- Do not touch: any migration that is on `main`.
