# synthetic/mock_case/internal/testpg

Date: 2026-12-06 · Status: built; test helper with no tests of its own

## What this is for

Gives tests a real PostgreSQL database of their own: reads `MOCK_CASE_TEST_DATABASE_URL`, creates the two mock-case roles once and hands each test a fresh database dropped afterwards. A missing variable fails the test; it never skips it.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- Requirements it cites: REQ-TST-004.

## What is done

- `testpg.go` (96 lines).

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

## How to run its tests

From the repository root: `make env-mock-case-test`. Inside the module, `go test -race ./internal/testpg/...` (the Makefile and the workflow run `go test -race` over `./...`).

## Sources and gaps

- Read: the package's Go files and doc comment, test names, the module README. I did not run any test.
