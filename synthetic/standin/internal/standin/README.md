# synthetic/standin/internal/standin

Date: 2026-12-06 · Status: built (about 1,550 lines with tests)

## What this is for

The stand-in itself: it holds what the benchmark loaded and serves it to the core's adapters, scoped to the calling principal. It has no write route on the data side and labels every answer `stand-in` and synthetic. It also holds the simulated clock and the signed identity assertion check.

## Tasks and requirements

- ENV-05 – Remaining adapters – In progress, blocked true (tasks.csv)
- REQ-ENV-001, REQ-ENV-002, REQ-ENV-004, REQ-CTX-006; INV-12, BD-08

## What is done

- `standin.go`, `config.go`, `clock.go`; tests `standin_test.go`, `record_test.go`, `config_test.go`, `clock_test.go` (34 test functions).
- `testdata/derive-golden.json`: golden output of `derive(fixture)`; its folder is data-only (its README is the original one).

## What is not done

- No event feed; no write route.

## Blockers and constraints

- Before anything is loaded every read is 503 `STANDIN_NOT_LOADED`, never empty.
- A transaction belonging to someone else answers like one that does not exist.

## What it needs

- The fixture contract in `benchmark/fixtures/standin.py`; the golden file changes only by re-running `derive`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/fixtures/standin.py | data contract | [benchmark/fixtures/standin.py](../../../../benchmark/fixtures/standin.py) |
| module README | routes, identity contract, settings | [synthetic/standin](../..) |
| services/core adapters | client (caller) | [services/core/adapters/synthetic_tushe](../../../../services/core/adapters/synthetic_tushe) |

## How to run its tests

From `synthetic/standin`: `go test -race ./internal/standin/...`.

## Sources and gaps

- Read: package doc comment, file list, test counts by `func Test` count. No test run.
