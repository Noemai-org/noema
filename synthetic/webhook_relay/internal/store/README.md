# synthetic/webhook_relay/internal/store

Date: 2026-12-06 · Status: built (236 lines with tests)

## What this is for

Keeps verified deliveries in an append-only JSON-lines file, flushed to disk before the relay answers. A restart reads it again; a torn last line is cut; a corrupt line anywhere else stops the start.

## Tasks and requirements

- ENV-13 – Webhook relay – In review, blocked true (tasks.csv)
- Requirements it cites: INV-30

## What is done

- `store.go`, `store_test.go` (2 test functions).

## What is not done

- Nothing recorded as missing.

## Blockers and constraints

- SYNTHETIC; standard library only.

## What it needs

- Nothing beyond the module's settings.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| module README | behaviour and settings | [synthetic/webhook_relay](../..) |
| sibling packages | index | [synthetic/webhook_relay/internal](..) |
| webhook-relay workflow | CI | [.github/workflows/webhook-relay.yml](../../../../.github/workflows/webhook-relay.yml) |

## How to run its tests

From the repository root: `make env-relay-test`.

## Sources and gaps

- Read: the package's Go files and doc comment, test counts by `func Test`. No test run.
