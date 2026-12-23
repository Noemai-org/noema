# services/core/platform/config

Date: 2026-12-06 · Status: empty boundary package (`doc.go` only)

## What this is for

Reserved home for loading versioned configuration as data: thresholds, schedules and TTLs with change records, so none is hard-coded in code. Nothing is built. Today each component reads its own named environment variables with no defaults (see `cmd/core` and the `NOEMA_*` settings), and pack data is read through `platform/packload`. No package imports this one.

## Tasks and requirements

- OPS-01 – Configuration as versioned data – Backlog, blocked=true (tasks.csv)
- PLT-01 – skeleton that created the folder – Done
- PERD: REQ-OPS-003, REQ-AGT-005. SoT: AGENT-16.

## What is done

Only `doc.go`, which states the rules. No tests (`go test` reports no test files).

## What is not done

Everything: the loader, the change record format and the tests. The old README said "none yet" for tests; that is still true.

## Blockers and constraints

May import the standard library only. Must never hard-code a safety threshold, TTL, retry budget or freshness limit (REQ-AGT-005, AGENT-16). OPS-01 is blocked in tasks.csv (reason not recorded in the row).

## What it needs

A decision on how configuration versions are stored and approved (founders); the OPS-01 task card.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/packload` | the existing way pack data reaches the core | [packload](../packload/) |
| `cmd/core` | reads settings from the environment today | [cmd/core](../../cmd/core/) |
| `platform/db` | `doc.go` there names this package as allowed import | [db](../db/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

No test command found (no test files).

## Sources and gaps

Read: `doc.go`, old README, import grep (no importer), tasks.csv. Why OPS-01 is blocked: not recorded.
