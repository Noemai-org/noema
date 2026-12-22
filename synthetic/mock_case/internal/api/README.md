# synthetic/mock_case/internal/api

Date: 2026-12-06 · Status: built; the largest package (about 4,700 lines with tests)

## What this is for

Serves both of mock-case's APIs as two handlers on two listeners: the case API for the core's adapter and the truth and control API for the benchmark runner. Prohibited operations have no route, no handler and no entry in either API description. Tests here are the main proof of the module's behaviour.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- ENV-17 – mock-case atomic conditional complaint create (A185) – Done
- ENV-14 – G0-N (TEN-03, TEN-04, AT-14 tests live here) – In progress, blocked true
- Requirements it cites: REQ-ENV-008 (what must be absent); REQ-ENV-002 (credential separation); A185 (conditional complaint).

## What is done

- `caseapi.go`, `benchapi.go`, `webhookapi.go`, `server.go`, `pipeline.go` (fault pipeline); `openapi.json` and `openapi-bench.json` are the API descriptions.
- Tests (80 test functions by count of `func Test`): contract, faults, slow-commit and effect faults, idempotency/precondition, intent epoch, conditional complaint, tenant scope, auth, absent operations, TEN-03/TEN-04 (`ten_test.go`), AT-14 (`at14_test.go`), linearizability.

## What is not done

- Nothing recorded as missing.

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
| internal/auth | used with | [synthetic/mock_case/internal/auth](../auth) |
| internal/faultplan | used with | [synthetic/mock_case/internal/faultplan](../faultplan) |
| internal/store | used with | [synthetic/mock_case/internal/store](../store) |
| internal/scope | used with | [synthetic/mock_case/internal/scope](../scope) |
| internal/webhook | used with | [synthetic/mock_case/internal/webhook](../webhook) |
| internal/clock | used with | [synthetic/mock_case/internal/clock](../clock) |

## How to run its tests

From the repository root: `make env-mock-case-test` (needs PostgreSQL; `scripts/test.sh` starts a throwaway server if no URL is set).

## Sources and gaps

- Read: the package's Go files and doc comment, test names, the module README. I did not run any test.
