# synthetic/mock_case/internal/store

Date: 2026-12-06 · Status: built

## What this is for

mock-case's PostgreSQL layer. Every command runs in one transaction that also writes its command-log row, so a command and its effect commit together or not at all. The database refuses close, delete and rewrite again, independently of the service.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- Requirements it cites: REQ-ENV-008; REQ-TST-004 (real PostgreSQL, no in-memory stand-in).

## What is done

- `store.go`, `ops.go`, `truth.go`, `types.go`, tests `store_test.go` (16 tests); migrations in [migrations](migrations/README.md).

## What is not done

- Nothing recorded as missing for this package.

## Blockers and constraints

- SYNTHETIC (AGENT-25); imports nothing from `services/`.
- Go standard library plus what `synthetic/mock_case/go.mod` lists; a new dependency needs approval (AGENT-14).

## What it needs

- A PostgreSQL server (`MOCK_CASE_TEST_DATABASE_URL`) for its tests.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| sibling packages | see the [internal index](../README.md) | [synthetic/mock_case/internal](..) |
| module README | behaviour and settings of the whole service | [synthetic/mock_case](../..) |
| migrations | schema files | [synthetic/mock_case/internal/store/migrations](migrations) |

## How to run its tests

From the repository root: `make env-mock-case-test` (needs PostgreSQL; `scripts/test.sh` starts a throwaway server if no URL is set).

## Sources and gaps

- Read: the package's Go files and doc comment, test names, the module README. I did not run any test.
