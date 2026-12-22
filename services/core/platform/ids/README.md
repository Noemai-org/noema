# services/core/platform/ids

Date: 2026-12-06 · Status: built single-file library with tests

## What this is for

Makes the prefixed identifiers of PERD 32.3 (`<prefix>_<ULID>`, for example `rcp_...`). The time part comes from the injected `Clock` and the random part from an injected reader, so a simulated run produces the same IDs again. A prefix is two to six lower-case letters or `ErrBadPrefix`. It is used by `cmd/core`, `edge/session`, `trust/recorder`, `trust/grants`, `record/reconstruct`, `orchestrator/portadapters` and others.

## Tasks and requirements

- No task ID found in tasks.csv, status/ or the code for this folder.
- PERD 32.3 (ID format). SoT: INV-21 (replayable). The old structure had no README, so no earlier session recorded a REQ.

## What is done

`ids.go`: `New(clock, entropy)`, `(*Generator).ID(prefix)`, `ReceiptID()`; safe for concurrent use. `ids_test.go` has 5 test functions.

## What is not done

No validation helper for an ID's shape beyond the prefix; typed-ID checks live in `record/payloadguard` and `platform/redaction`.

## Blockers and constraints

Time only through `platform/clock`. Entropy defaults to `crypto/rand` when nil is passed. No industry term.

## What it needs

Nothing outstanding.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/clock` | supplies the time | [clock](../clock/) |
| `cmd/core` | builds one generator at start-up | [cmd/core](../../cmd/core/) |
| `platform/redaction` | recognises the same ID shape as exempt | [redaction](../redaction/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./platform/ids/`.

## Sources and gaps

Read: `ids.go`, import grep, git log (last change was a merge). Task ownership: not recorded.
