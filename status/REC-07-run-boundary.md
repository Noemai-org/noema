# REC-07: run-boundary anchoring (gap 1 of the three G3 gaps)

## State
Built, local only until pushed. Stacked on https://github.com/Noemai-org/noema/pull/1975 (the bundle: it changes `benchmark/runner/__main__.py`, a file this edits).

## Session 2026-12-29 · C2 · REC-07 (Founder's standing rule A2381)

### Audit before build (AGENTS section 3a)
Task row: "chain heads anchored on a schedule and at every run boundary ... the verifier proves the chain matches every anchor"; REQ-AUD-007: "anchored on a schedule and at every benchmark-run boundary".
| Done-when item | What `main` satisfies | Missing (built here) |
|---|---|---|
| A RUN_BOUNDARY anchor can be made | `record/anchor` `Publish(.., KindRunBoundary, runID)` for one tenant (`publisher.go:116`, `TestRunBoundaryAnchorCarriesTheRunID`) | `Publisher.Boundary(ctx, runID)`: every tenant; a miss alerts and does not stop the others |
| The command can make it | `publish`, `publish-once` (SCHEDULED only) | `record-anchor publish-boundary <run-id>` (writer identity only; exit 0/1/2 as `publish-once`) |
| A run calls it at its start and end | none: the command README said "the benchmark runner does not call them yet" | `benchmark/runner/record_anchor.py`, flags `--record-anchor-command` and `--record-anchor-timeout-s`, `record-anchors.json` |
| The verifier proves the chain matches every anchor | `record/verify/anchors.go` checks every stored anchor (read, not changed here) | nothing new |

### Overlap check (section 3b)
I read the file lists of all open pull requests on 29 Dec for these paths: https://github.com/Noemai-org/noema/pull/1975 and https://github.com/Noemai-org/noema/pull/1797 change `benchmark/runner/__main__.py` (stacked on the first; the later of the two to merge changes, A34); https://github.com/Noemai-org/noema/pull/1836 holds an older copy of `cmd/record-anchor/job.go`, `job_test.go` and `main.go` (same rule). No open PR edits `record/anchor/publisher.go` or `anchor.go`.

### Decisions I took (the Architect may confirm or replace)
1. The runner calls the core's command and holds no store credential: the put-only identity stays in the core's command.
2. A command that was given and did not store the START anchor stops the run before any case (exit 3, nothing faked). An END anchor that was not stored turns exit 0 into exit 1 and `all_anchored` false. This is my safer reading of REQ-AUD-007 ("a mismatch ... stops release evidence"; a miss is alerted and retried by the publisher's own attempts); it is not in the PERD text word for word.
3. With no command a run records `NOT_CONFIGURED`, never ANCHORED. The timeout has no default (AGENT-16).
4. The anchor IDs are `<run-id>-start` and `<run-id>-end`; a run ID the command would refuse is NOT_ANCHORED, never rewritten.

### Red, then green (A770: red not observed in CI, seen locally)
Red commits: `ac1e79b82` (`Publisher.Boundary`: 5 of 6 new tests fail against the scaffold), `e57647944` (`publish-boundary`: 3 of 5 fail), `564d8df78` (runner scaffold: errors on import). Green commits follow each. Local runs, with the sandbox pgsodium shim for the Go database tests: `go test -race ./cmd/record-anchor ./record/anchor` ok; `python3 -m unittest benchmark.runner.test_record_anchor` 13 tests ok.

### Hand mutants, each run and caught
| Mutant | Caught by |
|---|---|
| `Boundary` publishes SCHEDULED | `TestBoundaryAnchorsEveryTenantsHeadAsARunBoundaryWithTheRunID`, `TestBoundaryWithAMissedTenant...` |
| the command calls `Tick` instead of `Boundary` | `TestPublishBoundaryAnchorsEveryTenant...`, `TestAMissedBoundaryAnchor...` |
| the run ID is not validated in the command | `TestPublishBoundaryNeedsExactlyOneValidRunID...` |
| `Boundary` returns no error for a missed tenant | `TestBoundaryWithAMissedTenant...` |
| (runner) exit 1 read as ANCHORED | four tests of `test_record_anchor.py` |
| (runner) `may_start` always true | the exit-code test and the start-stop test |
| (runner) `all_anchored` ignores the end | the missed-end test and the end-exit-one test |
| (runner) NOT_CONFIGURED read as ANCHORED | the two not-configured tests |

### Verified on 29 Dec, after merging the bundle head `62e00204c` into this branch (no rebase)
- `python3 -I tools/lint/run.py`: lint OK. `neutrality_guard.py` with the base baseline: exit 0. (Both had failed on the earlier bundle head `8e633c961` in files this diff does not touch: `benchmark/runner/test_custodian_*.py` and `inv17_property_test.go`; the newer bundle fixes them.)
- `python3 -m unittest benchmark.runner.test_record_anchor`: 13 tests ok. The full `benchmark/runner` discover run, before that merge: 804 tests ok, 1 skipped.
- `go vet` and `go test ./cmd/record-anchor ./record/anchor ./record/verify` ok, with the sandbox pgsodium shim for the database tests (CI has the real extension; its result for this head is not read here).

### Not done
CI at the head (read by the owner after the push, not claimed here); no deployed stack passes the two flags, so every real run records `NOT_CONFIGURED` until the publisher (gap 2, a decision) and the real store (gap 3, SEC-16, a Founder) exist. The G3 item stays OPEN.

## Pre-work for the next agent
- Exact next step: gap 2, a running publisher in `deploy/`, which also passes `--record-anchor-command` to the bench run.
- Do not touch: `services/core/record/verify/anchors.go`.
