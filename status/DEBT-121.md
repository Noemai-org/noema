# Status · DEBT-121 (G2) · the benchmark's memory writer has a login of its own

Updated 2026-12-28. Debt entry DEBT-121 is proposed in docs#451 (EL's second finding on noema#1844, MEM-01, A2164). Not closed: this PR is the database half; the Compose half follows it.

## State: the database half is built and tested locally on PostgreSQL 17; CI, the independent read of migration 0232 and a decision on D10 (below) are open.

## Session 2026-12-28 05:00 WAT · DEBT-121

### Audit before the build (AGENTS section 3a)
| Closure condition of the entry | What `main` satisfies | Missing |
|---|---|---|
| The service has a login of its own | nothing: `cmd/memoryrecorder` reads the orchestrator's DSN file (`deploy/compose/bench-memory-recorder.yml`, noema#1844, not merged) | a group role, a mapping power, a login per tenant |
| ... that can only call `memory_observation_record` | the function accepts `orchestrator_rw` members only (`migrations/0021_memory_observation.sql`) | a second accepted group with `EXECUTE` and no table privilege |
| ... with a test on a real PostgreSQL that it is refused every read and write of intents, decisions, grants, Record events and execution state | `memory_observation_test.go` shows the orchestrator login cannot read memory; nothing shows a login narrower than the orchestrator | the tests of this PR |

Overlap check (AGENTS 3b): paths edited are `services/core/migrations/` (new file only), `services/core/internal/testpg/testpg.go`, `services/core/platform/db/` (tests), `deploy/compose/postgres/init.sh` and `assert_roles.sql`. No open pull request edits the last four. Open PRs claim migration numbers up to 0231 (#1904); this PR takes 0232 and is renumbered at merge if another file merges first (A2304).

### Session summary
- What changed: migration `0232_memory_writer_login.sql` (group role `memory_writer_rw`, power `memory_writer` in `tenant_login`, `memory_observation_record` accepts the group, `EXECUTE` granted to it and nothing else); `init.sh` creates the role and its `CONNECT`; `assert_roles.sql` checks it; `testpg` knows the group; the grant matrix lists it (no grant on any table).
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
- Files to read first: `services/core/migrations/0232_memory_writer_login.sql`, `services/core/platform/db/memory_writer_login_test.go`.
- Do not touch: `0021_memory_observation.sql` (never edited), the orchestrator's path through `record/memory`.
