# Status · GOV-38 · IO's as-built rows: the migration ledger and `docs/db_schema.md` (A2227 (4))

Task: GOV-38 (README and index refresh; the as-built rows are IO's own PRs by A2227 (4)). REQ-OPS-004, REQ-DATA-001. Owner: IO. The files describe what is on `main` (`979438bbe`); they define nothing (AGENTS §9).

# Session 2026-12-29 · GOV-38 · ledger and database schema (IO, sub-agent)

## Audit (AGENTS §3a)

| Item | What `main` has | What this PR adds |
|---|---|---|
| The migration ledger of `services/core/migrations/README.md` | 48 rows (0001 to 0048); 98 migration files exist | 50 rows for the files with no row (0049 to 0073, 0102, 0199 to 0229), taken from each file's header; the date and status line |
| `docs/db_schema.md` | none ("generated from the migrations", AGENTS §9; no generator exists in `tools/`) | the file: 57 tables, columns and the migration that added each |
| a generator | none; a new tool needs approval (AGENT-14) | none added; the file says how it was made and that the next migration's PR adds its columns |

## Session summary
- What changed: the two files above and this one.
- Why: A2227 (4): IO's as-built rows (architecture, migration ledger, database schema) go in IO's own PRs. `status/REC-07.md` and `status/SEC-21-1b.md` named `docs/db_schema.md` rows to add.
- Not added: migrations on open branches (they take their numbers at merge, A2304); the ledger's rows for them go in the PR that merges them.
- Tests added: none (documentation). Debt: none. Conflicts raised: none.

## Attack
- Invented content: every ledger row's text is the file header's own words (shortened); where a header carried no description (0066, 0067, 0069, 0102, 0199, 0213 to 0216, 0228, 0229) the row was written from the header's next lines. The task column is the header's own task and ruling IDs.
- Counts: 57 `CREATE TABLE` statements in the files, 57 tables in `db_schema.md`. Only `emitter_registry` and `signing_key` have no `tenant_id` column (checked on the output, not assumed).
- Dropped and renamed columns: `ADD COLUMN`, `DROP COLUMN` and `RENAME COLUMN` were applied in file order (0063 renames `limit_minor` to `limit_magnitude` and `amount_minor` to `magnitude`; the output shows the new names).
- Overlap (§3b): the file lists of the 57 open PRs were read on 29 Dec 2026: none lists `docs/db_schema.md`; five open PRs list `services/core/migrations/README.md` ([#1957](https://github.com/Noemai-org/noema/pull/1957), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1685](https://github.com/Noemai-org/noema/pull/1685), [#1610](https://github.com/Noemai-org/noema/pull/1610)). Their rows are for their own migrations, below 0229 or renumbered at merge; mine are inserted after row 0048 and in the header line. Where a merge conflicts, the one that merges second resolves it by keeping both sides' rows (A771: I do not edit their branches). This PR is cut from `origin/main` because none of those five holds what this PR needs.
- A migration number: this PR adds no migration.

## Pre-work for the next agent
- Exact next step: the PR that adds a migration adds its ledger row and its columns here.
- Do not touch: another open PR's migration rows.
