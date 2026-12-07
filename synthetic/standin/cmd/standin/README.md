# synthetic/standin/cmd/standin

Date: 2026-12-06 · Status: built entry point (`main.go`, 112 lines)

## What this is for

The `main` package of the stand-in. `standin` serves; `standin -healthcheck` exits 0 if the data listener accepts a connection; `standin init-credentials -file P ...` creates each missing credential file with a random value and never replaces one. Containers use the last two.

## Tasks and requirements

- ENV-05 – Remaining adapters – In progress, blocked true (tasks.csv)
- REQ-ENV-001, REQ-ENV-002

## What is done

- Serve, health check and credential initialisation modes (command comment in `main.go`).

## What is not done

- No test file in this package.

## Blockers and constraints

- Listener and credential rules of the module README (two tokens plus a key, all different, read from files).

## What it needs

- Settings from the environment (`STANDIN_*`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| internal/standin | service logic | [synthetic/standin/internal/standin](../../internal/standin) |
| internal/creds | credential files | [synthetic/standin/internal/creds](../../internal/creds) |
| internal/listen | control listener | [synthetic/standin/internal/listen](../../internal/listen) |
| module README | settings table | [synthetic/standin](../..) |

## How to run its tests

No test command found for this package alone; see the module README.

## Sources and gaps

- Read: `main.go` header.
