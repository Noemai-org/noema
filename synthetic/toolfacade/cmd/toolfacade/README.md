# synthetic/toolfacade/cmd/toolfacade

Date: 2026-12-06 · Status: built entry point (`main.go`, 77 lines)

## What this is for

The `main` package. `toolfacade` serves the data side and the control side; `toolfacade -healthcheck` exits 0 if the data listener accepts a connection (for a container health check).

## Tasks and requirements

- No task ID found in tasks.csv, status/ or the code
- REQ-BEN-007, REQ-ENV-002

## What is done

- Serve and health check modes (command comment in `main.go`).

## What is not done

- No test file in this package; no Compose service uses it yet.

## Blockers and constraints

- Required settings `FACADE_DATA_LISTEN`, `FACADE_CONTROL_LISTEN`, `FACADE_BENCH_TOKEN_FILE`, `FACADE_PACK_FILE`; credentials and pack are read from files.

## What it needs

- The settings above.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| internal/facade | implementation | [synthetic/toolfacade/internal/facade](../../internal/facade) |
| module README | details | [synthetic/toolfacade](../..) |

## How to run its tests

No test command found for this package alone; see the module README.

## Sources and gaps

- Read: `main.go` header.
