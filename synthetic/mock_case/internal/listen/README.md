# synthetic/mock_case/internal/listen

Date: 2026-12-06 · Status: built

## What this is for

Opens the bench listener on one network only. mock-case is on two Docker networks, so a listener on every interface would be reachable from both; this binds the one local address that shares a subnet with a host known to be on the bench network only. If that address is missing or not unique, nothing opens and the service refuses to start.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- Requirements it cites: REQ-ENV-002; PERD §65.1.

## What is done

- `listen.go`, `listen_test.go` (3 tests).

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

From the repository root: `make env-mock-case-test`. Inside the module, `go test -race ./internal/listen/...` (the Makefile and the workflow run `go test -race` over `./...`).

## Sources and gaps

- Read: the package's Go files and doc comment, test names, the module README. I did not run any test.
