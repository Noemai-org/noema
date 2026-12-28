# synthetic/webhook_relay/internal/config

Date: 2026-12-06 · Status: built (175 lines with tests)

## What this is for

Reads the relay's settings. The relay holds one credential, the webhook signing secret, read from a file. It refuses to start if the environment carries any variable that looks like a credential, so a relay reachable from outside cannot leak what it was never given.

## Tasks and requirements

- ENV-13 – Webhook relay – In review, blocked true (tasks.csv)
- Requirements it cites: DEC-2026-10-16 E6; AGENTS.md section 10

## What is done

- `config.go`, `config_test.go` (4 test functions).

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
