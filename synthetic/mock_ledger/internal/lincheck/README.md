# synthetic/mock_ledger/internal/lincheck

Date: 2026-12-06 · Status: built

## What this is for

Decides whether a concurrent history of operations is linearizable (a Wing and Gong style search with memoisation, standard library only). An operation whose response was never seen is pending: it may have taken effect or not, and the checker tries both. A budget overrun counts as a failure.

## Tasks and requirements

- EXE-16 – moved here from the retired case system (ENV-08), 27 December 2026
- Requirements it cites: PERD §27.3; DEC-2026-10-20 D7.

## What is done

- `lincheck.go`, `lincheck_test.go` (5 tests); used by `internal/server/linearizability_test.go`.

## What is not done

- Nothing recorded as missing for this package.

## Blockers and constraints

- SYNTHETIC (AGENT-25); imports nothing from `services/`.
- Go standard library plus what `synthetic/mock_ledger/go.mod` lists; a new dependency needs approval (AGENT-14).

## What it needs

- Nothing beyond the module's own settings.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| module README | behaviour and settings of the whole service | [synthetic/mock_ledger](../..) |

## How to run its tests

From `synthetic/mock_ledger`: `go test -race ./internal/lincheck/`. The `mock-race` workflow runs `go test -race ./...` over the module.

## Sources and gaps

- Read: the package's Go files and doc comment, test names, the module README. I did not run any test.
