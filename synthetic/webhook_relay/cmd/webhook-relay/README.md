# synthetic/webhook_relay/cmd/webhook-relay

Date: 2026-12-06 · Status: built entry point (`main.go`, 150 lines)

## What this is for

The `main` package. `webhook-relay` serves; `webhook-relay -healthcheck` exits 0 if the local server answers `/healthz`; `webhook-relay pull-token` prints the pull token derived from the signing secret (the secret itself is never printed).

## Tasks and requirements

- ENV-13 – Webhook relay – In review, blocked true (tasks.csv)
- REQ-API-008, REQ-SEC-002

## What is done

- Three modes (command comment in `main.go`).

## What is not done

- No test file in this package.

## Blockers and constraints

- Refuses to start if the environment holds another credential (`internal/config`).

## What it needs

- `WEBHOOK_RELAY_SIGNING_SECRET_FILE` and `WEBHOOK_RELAY_STORE_FILE`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| internal/server | HTTP handlers | [synthetic/webhook_relay/internal/server](../../internal/server) |
| internal/config | settings | [synthetic/webhook_relay/internal/config](../../internal/config) |
| module README | settings table | [synthetic/webhook_relay](../..) |

## How to run its tests

No test command found for this package alone; use `make env-relay-test`.

## Sources and gaps

- Read: `main.go` header.
