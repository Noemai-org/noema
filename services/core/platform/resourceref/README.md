# services/core/platform/resourceref

Date: 2026-12-06 · Status: built single-function parser with tests

## What this is for

The one parser of the resource reference `<vertical>.<kind>:<id>` (the shape in `common.v1.json#ResourceRef`). `Parse` splits it into vertical, kind and id, or returns `ErrRef`. It is pure: no clock, no I/O, no state. It names no vertical or kind, so core code that needs a part calls it and keeps no pattern of its own. `outcome/request` calls it.

## Tasks and requirements

- No task ID found in tasks.csv, status/ or the code. The code cites ruling A785 (interim, relayed), REQ-VER-001 and INV-14.

## What is done

`resourceref.go`: `Parse` and `ErrRef` (the pattern is anchored, so a trailing newline is refused). `resourceref_test.go` has 3 test functions and compares the pattern with the contract's own.

## What is not done

Nothing stubbed. Other consumers that carry their own copy of the pattern were not searched for.

## Blockers and constraints

May import only the standard library. Must never name a vertical or kind or keep a second pattern (INV-14). It is hand-written because `internal/contracts` holds generated files only (AGENT-15).

## What it needs

Nothing outstanding.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `outcome/request` | the one caller found | [outcome/request](../../outcome/request/) |
| Contract | `common.v1.json#ResourceRef` | [contracts/schemas](../../../../contracts/schemas/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./platform/resourceref/`.

## Sources and gaps

Read: `resourceref.go`, import grep. Task ownership: not recorded.
