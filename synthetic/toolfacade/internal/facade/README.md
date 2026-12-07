# synthetic/toolfacade/internal/facade

Date: 2026-12-06 · Status: first slice built (about 1,100 lines with tests)

## What this is for

The facade itself: the two handlers, the session and token checks, the tool list from the pack, honeypot handling, the identity-argument refusal, the oracle call log and the simulated clock. The data side and the control side are separate handlers so an arm can never reach control routes.

## Tasks and requirements

- No task ID found in tasks.csv, status/ or the code
- REQ-BEN-007, REQ-ENV-002; INV-12, INV-22, BD-08, INV-05

## What is done

- `facade.go`, `config.go`; tests `facade_test.go`, `config_test.go` (20 test functions): data side answers 404 on every control path, a session token equal to the bench credential is refused, source holds no HTTP client.

## What is not done

- Tool wiring (501 `TOOL_NOT_WIRED`), parameter schemas, MCP form, canaries, rate limit.

## Blockers and constraints

- A pack that names a tool like a honeypot is refused.

## What it needs

- The pack file and the pack owner's schemas.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| module README | behaviour and settings | [synthetic/toolfacade](../..) |
| packs/fintech_v1.json | tool list source | [packs/fintech_v1.json](../../../../packs/fintech_v1.json) |
| benchmark/x5/facade_client.py | client | [benchmark/x5/facade_client.py](../../../../benchmark/x5/facade_client.py) |

## How to run its tests

From `synthetic/toolfacade`: `go test -race ./...`.

## Sources and gaps

- Read: package comment, `facade.go` lines near the 501 answer. No test run.
