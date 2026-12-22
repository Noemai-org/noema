# synthetic/webhook_relay/internal/server

Date: 2026-12-06 · Status: built (about 510 lines with tests)

## What this is for

The relay's HTTP surface: `POST /webhooks`, `GET /v1/deliveries`, `GET /v1/stats`, `GET /healthz`. A delivery is acknowledged only once it is on disk; every refusal is a single `400 delivery_refused` counted by reason.

## Tasks and requirements

- ENV-13 – Webhook relay – In review, blocked true (tasks.csv)
- Requirements it cites: REQ-API-008

## What is done

- `server.go`, `server_test.go` (8 test functions: forged, tampered, unsigned, stale, future, replay, id conflict, restart, pull authentication).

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
