# synthetic/standin/internal/listen

Date: 2026-12-06 · Status: built (105 lines with tests)

## What this is for

Opens the control listener on one network only. The stand-in sits on two Docker networks, so a listener on every interface would be reachable from both; this binds the one local address that shares a subnet with a host known to be on the bench network only, or the service refuses to start. Same mechanism as `synthetic/mock_case/internal/listen`.

## Tasks and requirements

- ENV-05 – Remaining adapters – In progress, blocked true (tasks.csv)
- REQ-ENV-002; PERD §65.1

## What is done

- `listen.go`, `listen_test.go` (3 test functions).

## What is not done

- Nothing recorded as missing.

## Blockers and constraints

- The bench-only address must be unique or nothing opens.

## What it needs

- `STANDIN_CONTROL_BIND_VIA` pointing at a bench-only host (Compose: `standin-anchor`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| mock_case listen | same mechanism | [synthetic/mock_case/internal/listen](../../../mock_case/internal/listen) |
| cmd/standin | caller | [synthetic/standin/cmd/standin](../../cmd/standin) |

## How to run its tests

From `synthetic/standin`: `go test -race ./internal/listen/...`.

## Sources and gaps

- Read: `listen.go` doc comment.
