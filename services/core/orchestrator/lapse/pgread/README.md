# services/core/orchestrator/lapse/pgread

Date: 2026-12-06 · Status: built, tested; not yet called by the core process

## What this is for

Reads from Postgres what the clarification timer needs: the facts of one investigation (for `lapse.Rules`, by the node of the latest admitted intent), the next lapse that follows from them, and the list of waiting investigations for the pass after a restart. Postgres is the authority; after a restart timers are re-armed from these reads, never from Temporal history (INV-30).

## Tasks and requirements

- AMB-05 – Clarification timeout, abandonment and resume – Backlog (blocked=true) per tasks.csv. The package comment cites AMB-05 and REQ-AMB-006; INV-12, INV-16, INV-30.

## What is done

- `pgread.go`: `Reader.Facts`, `Reader.NextLapse`, `Reader.Waiting`; `FactsAt` (for a caller that holds the row) and `WaitingAt` (with each row's version). The last activity is an input, an answer, a resume, or the move an answer made. A question for a value (mode SLOT) offers no options, so none expire. State comes from the investigation row (as the tenant's orchestrator login, row-level security); times come from the Record (as the tenant's `record_read` login).
- `pgread_test.go` covers: facts from row and Record, an answer moves last activity, an expiry marks options expired, a new request after expiry is not expired, dormant facts, another tenant is not found and a missing record is an error, next-lapse over the facts, a not-waiting case, the waiting list.

## What is not done

- It reads the whole chain of the tenant each time; there is no index by correlation in this reader.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- Must never write, read a clock or hold a duration (package comment); durations are `lapse.Config`'s and have no default (AGENT-16).

## What it needs

- The Temporal registration and a composition step in `cmd/core`; the durations from configuration; the Founder-level confirmation of the timer values (they are `[ADOPTED DEC-2026-10-17]` per `../README.md`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| lapse | the pure rule that decides which lapse is due | [services/core/orchestrator/lapse](..) |
| workflows | `ClarificationLapse` workflow that calls this reader through a port | [services/core/workflows](../../../workflows) |
| record/chain | Record read helpers | [services/core/record/chain](../../../record/chain) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/lapse/pgread/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`. (needs PostgreSQL).

## Sources and gaps

- Read: `pgread.go` (package comment), `pgread_test.go` test names, `workflows/lapse.go`, `cmd/core/worker.go`.
- tasks.csv says Backlog for AMB-05 while code for the rule, the reader and the workflow exists; the plan row lags the code.
