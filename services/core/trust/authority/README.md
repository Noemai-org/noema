# services/core/trust/authority

Date: 2026-12-06 · Status: empty boundary package (`doc.go` only)

## What this is for

This package is reserved for Trust's target-bound, three-layer authority check (technical, policy and business), evaluated against the target resource and never against the request alone. It holds no code yet. The layers are evaluated today inside `trust/intake` (steps T6 and T8) and the orchestrator's ownership adapters.

## Tasks and requirements

- TRU-04 – Three-layer authority – tasks.csv says In progress (blocked: true)
- PERD REQs in `doc.go`: REQ-TRU-003, REQ-TRU-002, REQ-SEC-001. SoT: INV-12 (identity only from the session).

## What is done

- `doc.go` states the contract: may import `platform/*`, `internal/contracts` and read-only `evidence`; must never take identity from anything but the authenticated session, report PASS for a layer it did not evaluate, allow when a layer is not PASS, or call a model.
- The `decide` package already models the three layers as `Authority` and refuses an ALLOW unless all three pass.

## What is not done

- No Go code beyond `doc.go`. No package imports `trust/authority` (grep over `services/`).
- tasks.csv says TRU-04 is In progress with `blocked: true`; its code lives in the intake gates and the ownership adapters (`status/TRU-04-intake-t7-t9.md`, `status/TRU-adapters-intents-writes-ownership.md`), not here.

## Blockers and constraints

- Import and prohibition rules as in `trust/doc.go`; INV-12; INV-01; fail closed.
- `/services/core/trust/` is protected in CODEOWNERS (Tier 1).

## What it needs

- A decision on whether the authority logic moves into this package or stays in the intake (not recorded).
- The blocker of TRU-04 (not named in tasks.csv).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/intake | runs T6 and T8 today | [services/core/trust/intake/README.md](../intake/README.md) |
| trust/decide | owns the `Authority` layer type | [services/core/trust/decide/README.md](../decide/README.md) |
| orchestrator trust adapters | read business ownership | [services/core/orchestrator/portadapters/trust](../../orchestrator/portadapters/trust) |
| Trust root | parent | [services/core/trust/README.md](../README.md) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

No test command found (no tests in this package).

## Sources and gaps

- Read: `doc.go`, grep for importers, tasks.csv TRU-04, `status/TRU-04-intake-t7-t9.md` (name only).
- Gap: where three-layer authority will live is not recorded.
