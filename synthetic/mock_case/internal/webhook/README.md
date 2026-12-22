# synthetic/mock_case/internal/webhook

Date: 2026-12-06 · Status: built

## What this is for

Delivers a webhook from mock-case to the relay, signed with mock-case's own SYNTHETIC key (Standard Webhooks v1). The message id is the idempotency key; replay sends the same id and body, signed again.

## Tasks and requirements

- ENV-05 – Remaining adapters (A682 webhook sender in `status/ENV-05.md` and `status/BEN-03.md`) – In progress, blocked true
- ENV-13 – Webhook relay – In review, blocked true (the receiving side)
- Requirements it cites: Ruling A682; Tushe response 7 Oct 2026 section 4.7; REQ-API-008.

## What is done

- `webhook.go`, `webhook_test.go` (11 tests).

## What is not done

- No Tushe event shape is imitated: the payload is whatever object the caller gives (see package comment).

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

From the repository root: `make env-mock-case-test`. Inside the module, `go test -race ./internal/webhook/...` (the Makefile and the workflow run `go test -race` over `./...`).

## Sources and gaps

- Read: the package's Go files and doc comment, test names, the module README. I did not run any test.
