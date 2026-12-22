# synthetic/webhook_relay/internal/verify

Date: 2026-12-06 · Status: built (301 lines with tests)

## What this is for

Checks a delivery against Standard Webhooks v1: headers `webhook-id`, `webhook-timestamp`, `webhook-signature`; HMAC-SHA-256 over `<id>.<timestamp>.<body>`; one or more `v1,<base64>` entries; timestamp within five minutes either way; constant-time compare.

## Tasks and requirements

- ENV-13 – Webhook relay – In review, blocked true (tasks.csv)
- Requirements it cites: REQ-API-008

## What is done

- `verify.go`, `verify_test.go` (6 test functions: the documented example vector, the +/-300 s boundary, key rotation, malformed headers).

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
