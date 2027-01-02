# Status · DEBT-121 (G2) · the benchmark's memory writer has a login of its own

Updated 2026-12-28. Debt entry DEBT-121 is proposed in docs#451 (EL's second finding on noema#1844, MEM-01, A2164). Not closed: this PR is the database half; the Compose half follows it.

## State: the database half is built and tested locally on PostgreSQL 17; CI, the independent read of migration 0235 and the Compose half are open; the D10 departure is approved (ruling 5 of 28 Dec 2026, see the 28 Dec 2026 section).

## Session 2026-12-28 05:00 WAT · DEBT-121

### Audit before the build (AGENTS section 3a)
| Closure condition of the entry | What `main` satisfies | Missing |
|---|---|---|
| The service has a login of its own | nothing: `cmd/memoryrecorder` reads the orchestrator's DSN file (`deploy/compose/bench-memory-recorder.yml`, noema#1844, not merged) | a group role, a mapping power, a login per tenant |
| ... that can only call `memory_observation_record` | the function accepts `orchestrator_rw` members only (`migrations/0021_memory_observation.sql`) | a second accepted group with `EXECUTE` and no table privilege |
| ... with a test on a real PostgreSQL that it is refused every read and write of intents, decisions, grants, Record events and execution state | `memory_observation_test.go` shows the orchestrator login cannot read memory; nothing shows a login narrower than the orchestrator | the tests of this PR |

Overlap check (AGENTS 3b): paths edited are `services/core/migrations/` (new file only), `services/core/internal/testpg/testpg.go`, `services/core/platform/db/` (tests), `deploy/compose/postgres/init.sh` and `assert_roles.sql`. No open pull request edits the last four. Open PRs claim migration numbers up to 0231 (#1904); this PR takes 0235 and is renumbered at merge if another file merges first (A2304).

### Session summary
- What changed: migration `0238_memory_writer_login.sql` (group role `memory_writer_rw`, power `memory_writer` in `tenant_login`, `memory_observation_record` accepts the group, `EXECUTE` granted to it and nothing else); `init.sh` creates the role and its `CONNECT`; `assert_roles.sql` checks it; `testpg` knows the group; the grant matrix lists it (no grant on any table).
- Why: DEBT-121. The writer today holds the orchestrator's login, which reads and writes intents, waits, investigations, inbound events and the outbox, and appends Record events as the orchestrator.
- Risks, and how they are contained: a second principal may call the one memory write path. It takes the tenant from its login, holds no table privilege, no other function and no group membership, and is refused when it also belongs to Trust, Execution, Outcome or Evidence. **It differs from D10 of 7 Nov 2026 ("writer role `orchestrator_rw` only"): see the CONFLICT block in the pull request. The pull request stays a draft until that is decided.**
- Tests added (REQ-MEM-001, REQ-SEC-004, INV-12, INV-29): `TestTheMemoryWriterLoginRecordsAnObservationInItsOwnTenant`, `TestTheMemoryWriterLoginIsRefusedEverythingElse`, `TestTheMemoryWriterLoginCannotWriteAnotherTenantAndNoOtherPowerGainsTheFunction`, `TestAMemoryWriterLoginThatIsAlsoAnotherPowerIsRefused` in `platform/db/memory_writer_login_test.go`; `TestEveryTenantTableHasOnlyTheReviewedGrants` now covers the role.
- Regression cases added: none (a debt closure, no benchmark failure).
- Debt entries: DEBT-121 stays OPEN until the Compose half lands.
- Conflicts raised: D10 (above).

### Hand mutants (each caught)
1. The function stops accepting the writer's group: `TestTheMemoryWriterLoginRecordsAnObservationInItsOwnTenant` fails.
2. `GRANT SELECT ON public.tenant TO memory_writer_rw`: the grant matrix and `TestTheMemoryWriterLoginIsRefusedEverythingElse` fail.
3. The `trust_rw` exclusion removed from the function: `TestAMemoryWriterLoginThatIsAlsoAnotherPowerIsRefused` fails (the first draft of the tests did not catch it; the fourth test was added).

### Try-to-break pass
- A login of the group names another tenant: the function has no tenant argument and the mapping binds the login to one tenant (test 3).
- The group's login also joins another power: refused (test 4).
- The group's login calls a Record function, reads a table or reads memory: refused for every table of the catalog and every non-trigger function but the one (test 2).
- A deployment whose `init.sh` did not create the role: the migration stops with a message naming `init.sh`; nothing is half-applied.

## Pre-work for the next agent
- Exact next step: after a decision on D10, the Compose half: the writer's own secret per tenant, a DSN step for it (the pattern of the policy publisher, A799), `bench-memory-recorder.yml` and `netcheck` pointing at it, and the entry's removal in `debt.md`.
- Open questions (Founder): amend D10 to name a second writer for the benchmark, or retire the service (the entry's other removal condition).
- Files to read first: `services/core/migrations/0238_memory_writer_login.sql`, `services/core/platform/db/memory_writer_login_test.go`.
- Do not touch: `0021_memory_observation.sql` (never edited), the orchestrator's path through `record/memory`.

# Session 2026-12-28 16:20 WAT · DEBT-121 (BO1 fork, Founder order of 28 Dec 2026)

## Session summary
- What changed ([#1957](https://github.com/Noemai-org/noema/pull/1957)): merged `main` (`a27d88f95`); the migration is renumbered `0232` to `0235` (the unclaimed number after [#1837](https://github.com/Noemai-org/noema/pull/1837)'s `0232`; open claims on 28 Dec 2026: 0230 [#1774](https://github.com/Noemai-org/noema/pull/1774), 0231 [#1828](https://github.com/Noemai-org/noema/pull/1828), 0232 [#1837](https://github.com/Noemai-org/noema/pull/1837), 0233 [#1903](https://github.com/Noemai-org/noema/pull/1903), 0234 [#1904](https://github.com/Noemai-org/noema/pull/1904), 0236 [#1839](https://github.com/Noemai-org/noema/pull/1839), 0237 [#1841](https://github.com/Noemai-org/noema/pull/1841)); a paragraph for it in `services/core/migrations/README.md`; the file header and `init.sh` comment name the new number.
- Why: ruling 7 of 28 Dec 2026 (every open migration renumbers above main's highest, 0229, at merge in merge order; the first to merge keeps its number) and the order to renumber after [#1837](https://github.com/Noemai-org/noema/pull/1837).
- The D10 conflict: ruling 5 of 28 Dec 2026 approves the departure (a login of its own, refused everything but one function, is narrower than D10). The Steward records it; the Founder's merge of that record is the decision. This section is not that record.
- Risks, and how they are contained: a rename only; no SQL body changed. The renumber may collide again; the later pull request to merge renumbers (A2304).
- Tests added: none (a rename; the four existing tests of the migration are unchanged and run in CI).
- Debt entries: DEBT-121 stays open until the Compose half lands.

## Review findings at head `f6ca312d3`
| Finding | Source | Action |
|---|---|---|
| Resolve the D10 conflict before applying | Codex review | Approved by the Founder (ruling 5); the Steward's record is the remaining step |
| Effective privileges on a real PostgreSQL (SET ROLE, PUBLIC grants, owner, search_path, tenant predicates); upgrade; wire the secret | Codex review | Privileges: the four tests read the catalog (CI runs them; not run in this session, no PostgreSQL 17.11 with pgsodium as root). Wiring the secret is the Compose half, not built |
| Condition 1: D10 departure needs a committed decision | SR2 | Ruling 5 approves; Steward's record pending (owner: Steward) |
| Condition 2: independent migration read and `TestEveryTenantTable` on PostgreSQL | SR2 | Not run here (needs PostgreSQL 17.11 as a non-root user); CI runs it; the read is C1's, not claimed |
| Condition 3 (non-blocking): a database with no `memory_writer_rw` stops with a clear message; run notes | SR2 | Answered: the migration stops naming `init.sh`; the README paragraph now says the role is created by `init.sh` |

## Attack pass
- Renumber collision: another file with `0235` on `main` would make `Migrate` apply both by name; the later pull request renumbers (A2304); no other open PR claims 0235 (SUPERSEDED 29 Dec 2026: the UI-08 dashboard branch claims 0235, so this file is now 0238) (read of every open PR's file list, 28 Dec).
- Out-of-order merge: `migration_order_test.go` proves a database holding a higher number takes a lower one later with an identical catalog; this migration touches one function and one CHECK, neither touched by 0230 to 0237 as claimed (read of their file names only; the SQL was not compared).
- A reference left on the old number: grep of the tree for `0232` returns only [#1837](https://github.com/Noemai-org/noema/pull/1837)'s own claim text and unrelated hashes.
- A hand-edited generated file: none.

## Pre-work for the next agent
- Exact next step: the Compose half after the Steward records D10; renumber again at merge if another file takes `0238` first.
- Do not touch: `0021_memory_observation.sql`.

# Session 2026-12-29 · DEBT-121

## Session summary
- What changed ([#1957](https://github.com/Noemai-org/noema/pull/1957)): merged `main`; the migration is renumbered `0235` to `0238` in the Founder's merge order (A2383). The `0235` claim in the earlier section was wrong: the open UI-08 dashboard branch claims `0235` (`0235_console_dashboard_analytics.sql`), `0236` and `0237` are SEC-24 and TRU-RELEASE-2b/2c claims, and `0230` to `0234` are UI-08. `0238` is free on every open branch (read of `git diff origin/main...<branch> -- services/core/migrations` for every remote branch). Main's highest is `0229`.
- Renamed file `services/core/migrations/0238_memory_writer_login.sql`; the header comment, the README entry and the `deploy/compose/postgres/init.sh` comment name `0238`. No test or Go file names the number (searched `services/core`).
- Why: ruling 7 of 28 Dec 2026 and A2383 (first to merge keeps its number; this one is renumbered at merge in merge order).
- Risks, and how they are contained: a rename of an unmerged migration is safe because nothing applied it; `go vet ./platform/db/... ./internal/testpg/...` is clean.
- Tests added: none (rename only). Not run here: `TestEveryTenantTable` and the DB tests need PostgreSQL 17.11 and a non-root user (this container has PostgreSQL 16 and runs as root); CI runs them.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read CI at the new head; renumber again only if another file takes `0238` first.
- Open questions (owner): C1's independent read of the migration and EL's read (see the PR comments); the Steward's D10 record.
- Do not touch: the migration body after it merges.

# Session 2027-01-02 18:00 WAT · DEBT-121

## Session summary
- What changed ([noema#1957](https://github.com/Noemai-org/noema/pull/1957)): R60. Merged `main`; the power list is main's (with `console_read`) plus `memory_writer_rw` in `deploy/compose/postgres/init.sh`, `internal/testpg/testpg.go` and `adapters/outcome_e2e/pitr_test.go`; the migration is renumbered `0238` to `0241` (main's highest is 0240; R47). The README entry follows main's 0239.
- Why: the Architect's ruling R60 and R47.
- Risks: another open PR also claims 0241 ([noema#2124](https://github.com/Noemai-org/noema/pull/2124)); duplicates between unmerged PRs are allowed and the later to merge renumbers (A2237).
- Tests: the existing `memory_writer_login_test.go` (REQ-MEM-001, REQ-SEC-004, INV-12), run at the new number.

## Pre-work for the next agent
- Exact next step: EL rereads; renumber at merge if another file takes 0241 first.
