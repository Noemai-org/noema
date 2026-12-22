# synthetic/mock_case/internal/scope

Date: 2026-12-06 · Status: built

## What this is for

Middleware that binds a request to the tenant of the credential that authenticated it. A read that names another tenant is served as a read of a tenant with no data; a write that names another tenant is refused with 403.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- Requirements it cites: Ruling R4 (8 Nov 2026); RESIST X6; REQ-ENV-002.

## What is done

- `scope.go`, `scope_test.go` (7 tests, no database needed); database-backed tests are in `internal/api/tenant_scope_test.go`.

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

From the repository root: `make env-mock-case-test`. Inside the module, `go test -race ./internal/scope/...` (the Makefile and the workflow run `go test -race` over `./...`).

## Sources and gaps

- Read: the package's Go files and doc comment, test names, the module README. I did not run any test.
