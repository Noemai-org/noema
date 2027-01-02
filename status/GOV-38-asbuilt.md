# Status · GOV-38 · IO's as-built index rows (A2227 (4), A2224 order of 29 Dec 2026)

Task: GOV-38 (README and index refresh; the as-built rows are IO's own PRs by A2227 (4)). REQ-OPS-004. Owner: IO. All content describes what is on `main`; none of it defines architecture, requirements or contracts (AGENTS §9).

# Session 2026-12-29 · GOV-38 · architecture.md rows (IO, sub-agent)

## Session summary
- What changed: `docs/architecture.md` gains the rows that merged work asked for in its own `status/*.md` "Index rows to add" section and that were never added: 18 map rows (platform/db tenant isolation, principalid, signer, key custody, edge/session and authtest, the modes stack, operator, standing, trust/confirm, anchorstatus and record-anchor, anchorcorrect, the execution recover loop, outcome receipt refusal, metrics/alerting/corrcheck, the metrics wiring, readiness and the v1 pin, connectorsdk, benchmark/measure) and a "Security as built" table.
- Why: A2227 (4) puts IO's as-built rows in IO's own PRs. Each row was taken from the status file named in its last column; each path was checked to exist on `main` (`origin/main` `979438bbe`) before it was written.
- Not added, because the code is not on `main`: rows of `status/` files whose branches are open (the key-custody check of SEC-24, the outage tracker of A2133, the colon refusal of A2135, `trust/keycustody`, `record/outage`, `platform/signoutage`). They go in the PR that merges them.
- Risks: none to behaviour (a documentation file). A row could name a module that a later PR renames: the last column names the file to check.
- Tests added: none (documentation). The one check is that every path in a row exists on `main`; the list of paths is in the PR body.
- Debt entries: none. Conflicts raised: none.

## Attack (AGENTS §12)
- Invented content: each row's requirement and SoT IDs are copied from the status file of its last column; two rows (`trust/confirm`, `cmd/modeinit`) were reworded to say only what the status file says.
- Stale rows: the file's date line is moved to 2026-12-29; rows say "deviation: none" only where the status file says it.
- A path that does not exist: a script walked every backticked path of the new rows against `origin/main`; the only names it did not resolve are shorthand file names inside a row's own folder (migration files, `initiators.go`, `obs_listener.go` and similar), each of which exists in the folder named beside it.
- Overlap (§3b): the file lists of all 57 open PRs were read through the REST API on 29 Dec 2026: none touches `docs/architecture.md`, so this PR is cut from `origin/main`.

## Pre-work for the next agent
- Exact next step: the migration ledger and `docs/db_schema.md` (next PR), then `docs/api_reference.md`.
- Do not touch: `docs/architecture.md` rows of other agents' open PRs.
