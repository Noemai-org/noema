# services/core/orchestrator/lapse

Date: 2026-12-06 · Status: pure rule built and tested; the timer runs on the core worker

## What this is for

The pure rule of the clarification timers: given an investigation's facts and "now", it says which lapse is due, if any (expire the options, go dormant, or expire the investigation). It reads no clock, store or timer. A Temporal timer asks it; Postgres stays the authority (INV-30).

## Tasks and requirements

- AMB-05 – Clarification timeout, abandonment and resume – Backlog (blocked=true) per tasks.csv.
- REQ-AMB-006 (US-11; EC-T06, EC-C03 in part). SoT: AGENT-16, INV-30.

## What is done

- `lapse.go`: `Config.Next(Investigation, now)`; `Rules` gives the Config of an investigation by its intent's node (A1972); `due.go`: `NextDue`. Tests: `lapse_test.go`, `due_test.go`, `from_limits_test.go`.
- `pgread/` reads the facts from Postgres; `workflows/lapse.go` has the `ClarificationLapse` workflow.
- `cmd/core/compose_lapses.go` registers and starts the timer, `orchestrator/investigations/lapse.go` applies a lapse, and `cmd/core/answer_resume.go` resumes an investigation when its person answers.

## What is not done

- A person who comes back after EXPIRED does not yet get a new investigation linked to the old one (REQ-AMB-006); the answer is refused.

## Blockers and constraints

- No industry or country term in code in `services/core` (INV-14, AGENT-04). The four powers stay separate (BD-05, AGENT-22); `trust`, `execution` and `outcome` internals are not imported across (SoT section 51, `arch-lint.yml`). Tenant and principal come only from the authenticated session (INV-12). `.github/CODEOWNERS` has no line for this folder; a PR that also touches `contracts/`, `packs/` or `AGENTS.md` is Tier 1 (AGENTS.md section 11).
- All durations are configuration with no default (AGENT-16; `[ADOPTED DEC-2026-10-17]`: 10 minutes, 30 minutes, 72 hours per the old note).

## What it needs

- Wiring in `cmd/core`; configuration values; the plan row for AMB-05 to be unblocked.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| pgread | Postgres facts reader | [services/core/orchestrator/lapse/pgread](pgread) |
| workflows | `ClarificationLapse` | [services/core/workflows](../../workflows) |
| orchestrator | the package whose ports these adapters fill | [services/core/orchestrator](..) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/lapse/`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: old README, file list, `workflows/lapse.go`, `cmd/core/worker.go`.
- tasks.csv says Backlog; the rule, reader and workflow exist in code.

## Earlier notes (kept from earlier sessions)

**Implements:** REQ-AMB-006 (US-11; EC-T06, EC-C03 in part). **Owning task:** AMB-05.

The pure rule of the clarification timers: `Config.Next(Investigation, now)` says which lapse is due, if any. All durations are configuration with no default (AGENT-16; `[ADOPTED DEC-2026-10-17]`: 10 minutes, 30 minutes, 72 hours). It reads no clock, no store and no timer: a Temporal timer asks it and Postgres stays the authority (INV-30).

| State | Due | Action |
|---|---|---|
| `AWAITING_CLARIFICATION` | options issued at least `OptionsTTL` ago, not yet expired | `EXPIRE_OPTIONS` (append `CLARIFICATION_EXPIRED`; no state change) |
| `AWAITING_CLARIFICATION` | last activity at least `DormantAfter` ago | `GO_DORMANT` (to `DORMANT`) |
| `DORMANT` | last activity at least `ExpireAfter` ago | `EXPIRE` (to `EXPIRED`, terminal) |
| any other | never | none |

Tests: `go test ./orchestrator/lapse/`. Not here: the Temporal timer, the Postgres read of the facts, the write of a lapse and the resume (see "What is done").

`due.go`: `NextDue`, the time of the next lapse (the instant at which `Next` first answers something). `pgread/`: the Postgres read behind the timer (`Facts`, `NextLapse`, `Waiting`); the timer itself is `workflows.ClarificationLapse` (AMB-05, second slice).
