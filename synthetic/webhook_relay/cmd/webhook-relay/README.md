# synthetic/webhook_relay/cmd/webhook-relay

Date: 2026-12-25 · Status: built entry point (`main.go`)

## What this is for

The `main` package. `webhook-relay` serves; `webhook-relay -healthcheck` exits 0 if the local server answers `/healthz`; `webhook-relay pull-token` prints the pull token derived from the signing secret (the secret itself is never printed); `webhook-relay init-pull-token -secret=P -file=F -uid=N` writes that token to a file, mode 0400, for user N (BEN-12: `deploy/compose/bench-notices.yml` runs it for the core).

## Tasks and requirements

- ENV-13 – Webhook relay – In review, blocked true (tasks.csv)
- REQ-API-008, REQ-SEC-002

## What is done

- The commands in the comment of `main.go`.
- `main_test.go`: the token file holds the token of the secret it is given, also after a new secret, has mode 0400 and is not written when an argument or the secret is wrong.

## What is not done

- `serve` and `init-credentials` have no test of their own here.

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
