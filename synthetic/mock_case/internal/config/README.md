# synthetic/mock_case/internal/config

Date: 2026-12-06 · Status: built

## What this is for

Reads mock-case's settings from the environment (`MOCK_CASE_*`). Secrets are read from files named by `*_FILE` variables, never from a value. Default queues and priorities are SYNTHETIC placeholders mirroring the pack's routing allowlist.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- Requirements it cites: AGENTS.md section 10 (secrets); REQ-ENV-006.

## What is done

- `config.go`, `config_test.go`, `tenant_tokens_test.go` (parses `MOCK_CASE_TENANT_TOKEN_FILES`).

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

From the repository root: `make env-mock-case-test`. Inside the module, `go test -race ./internal/config/...` (the Makefile and the workflow run `go test -race` over `./...`).

## Sources and gaps

- Read: the package's Go files and doc comment, test names, the module README. I did not run any test.
