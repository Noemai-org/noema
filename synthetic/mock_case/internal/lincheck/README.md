# synthetic/mock_case/internal/lincheck

Date: 2026-12-06 · Status: built

## What this is for

Decides whether a concurrent history of operations is linearizable (a Wing and Gong style search with memoisation, standard library only). An operation whose response was never seen is pending: it may have taken effect or not, and the checker tries both. A budget overrun counts as a failure.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- Requirements it cites: PERD §27.3; DEC-2026-10-20 D7.

## What is done

- `lincheck.go`, `lincheck_test.go` (5 tests); used by `internal/api/linearizability_test.go`.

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

From the repository root: `make env-mock-case-test`. Inside the module, `go test -race ./internal/lincheck/...` (the Makefile and the workflow run `go test -race` over `./...`).

## Sources and gaps

- Read: the package's Go files and doc comment, test names, the module README. I did not run any test.
