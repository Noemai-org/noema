# synthetic/mock_case/internal/auth

Date: 2026-12-06 · Status: built

## What this is for

Tells mock-case's two credentials apart. The runtime credential opens the case API only; the bench credential opens the truth and control API only; no other identity opens anything. `NewScoped` adds one credential per tenant (ruling R4).

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- Requirements it cites: REQ-ENV-002, REQ-ENV-008; ruling R4; credentials are at least 32 bytes and must differ.

## What is done

- `auth.go`, tests `auth_test.go` and `scoped_test.go`.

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

From the repository root: `make env-mock-case-test`. Inside the module, `go test -race ./internal/auth/...` (the Makefile and the workflow run `go test -race` over `./...`).

## Sources and gaps

- Read: the package's Go files and doc comment, test names, the module README. I did not run any test.

## The read credential (A1094)

`MOCK_CASE_READ_TOKEN_FILE` (optional) is the core's own read credential: `GET` and `HEAD` on the case API, nothing else. It writes nothing, does not open the truth and control API, must differ from every other credential, and opens nothing when each tenant has its own credential, because it names no tenant.

## The execution credential (A1223)

`MOCK_CASE_EXECUTION_TOKEN_FILE` (optional) is the core's execution credential: `GET` and `HEAD` on the case API, plus `POST /v1/cases` (create a case) and `POST /v1/cases/{case_id}/route` (route it), the two writes the core's case connector makes. Every other write (complaints, evidence), every other method and the truth and control API (the fault endpoints and the oracle) are refused with 403. It must differ from the runtime, read and bench credentials, and opens nothing when each tenant has its own credential. Tests: `internal/api/executioncredential_test.go`, `internal/config/executioncredential_test.go`. Compose: volume `mock_case_execution_credential`, mounted read-only into mock-case and the core only (`/run/case-exec`); netcheck pins it (`deploy/compose/netcheck/profiles.py`, A1223).
