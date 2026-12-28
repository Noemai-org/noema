# synthetic/standin/internal/creds

Date: 2026-12-06 · Status: built (105 lines with tests)

## What this is for

Creates the stand-in's credential files (bench token, runtime token, principal key) the first time a volume is used. Values are random, never printed, and an existing value is never replaced. Nothing is written into the repository.

## Tasks and requirements

- ENV-05 – Remaining adapters – In progress, blocked true (tasks.csv)
- REQ-ENV-002

## What is done

- `creds.go`, `creds_test.go` (4 test functions).

## What is not done

- Nothing recorded as missing.

## Blockers and constraints

- Secrets never printed (AGENTS.md section 10).

## What it needs

- A writable volume path.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| cmd/standin | calls it for `init-credentials` | [synthetic/standin/cmd/standin](../../cmd/standin) |
| Compose service | runs it as `standin-credentials` | [deploy/compose/services/standin.yml](../../../../deploy/compose/services/standin.yml) |

## How to run its tests

From `synthetic/standin`: `go test -race ./internal/creds/...` (the workflow runs `go test -race ./...`).

## Sources and gaps

- Read: `creds.go` doc comment.
