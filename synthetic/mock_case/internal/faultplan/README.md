# synthetic/mock_case/internal/faultplan

Date: 2026-12-06 · Status: built

## What this is for

Reads a FaultPlan (`contracts/schemas/fault-plan.v1.json`) and decides, call by call, which fault applies. Faults aimed at other components are counted and ignored; a plan that names an effect or target it cannot apply is refused, so a typo cannot become a plan that injects nothing.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- Requirements it cites: REQ-ENV-004, REQ-ENV-005; PERD §37.1.

## What is done

- `plan.go` (about 900 lines with tests), tests `plan_test.go`, `contract_test.go` (runs every valid and invalid schema fixture), `effects_test.go`.

## What is not done

- Nothing recorded as missing for this package.

## Blockers and constraints

- SYNTHETIC (AGENT-25); imports nothing from `services/`.
- Go standard library plus what `synthetic/mock_case/go.mod` lists; a new dependency needs approval (AGENT-14).

## What it needs

- Nothing beyond the module's own settings.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| sibling packages | see the [internal index](../README.md) | [synthetic/mock_case/internal](..) |
| module README | behaviour and settings of the whole service | [synthetic/mock_case](../..) |

## How to run its tests

From the repository root: `make env-mock-case-test`. Inside the module, `go test -race ./internal/faultplan/...` (the Makefile and the workflow run `go test -race` over `./...`).

## Sources and gaps

- Read: the package's Go files and doc comment, test names, the module README. I did not run any test.
