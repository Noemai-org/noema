# services/core/evidence/readseal

Date: 2026-12-06 · Status: built and tested with fakes; `Adapter` not composed in `cmd/core`

## What this is for

The adapter for the orchestrator's Evidence port. For an intent reference `int_<id>@<version>` it reads the stored intent, takes the resolved transaction, reads it through `portread` as the session's scope, has the items classified by the Reconciler, seals the snapshot and returns the snapshot ID and an "unavailable" flag. It decides nothing.

## Tasks and requirements

- ENV-04 – Normalised adapter payloads (wiring slice W2) – In review, blocked=true (tasks.csv)
- EVD-03 – the sealer it calls – Done
- PERD REQs: REQ-CTX-001, REQ-CTX-004, REQ-AUD-001, REQ-TRU-009, REQ-RES-005. SoT: INV-11, INV-12, INV-14, INV-17, INV-19.

## What is done

`Adapter.Read(ctx, Session, intentRef)` with these refusals: not wired (`ErrNotWired`; no defaults, AGENT-16), no deadline, no session or wrong tenant, bad intent reference, an intent of another tenant or principal (answers as not found), no resolved transaction slot, an empty set (never sealed, INV-17), an incomplete reconciliation. The Record comes first: a failed record stops the run. Seal is one transaction of the tenant's Trust login. `Unavailable` is true if any item is UNAVAILABLE, UNKNOWN or UNAUTHORIZED. Tests use fakes (no database). Since EVD-07 slice 1 its read ports take `platform/sourceread.Scope`, and it imports nothing from `adapters`; `portread.PortScoped` hands it the adapter-typed reader until slice 2.

## What is not done

- No `cmd/core` file imports this package (grep). Only its `Classified` type is used, by `orchestrator/portadapters/trust/reconciler` and `evidence/reconciler`; the `Adapter` itself has no composition in the files read. The old README said the real Reconciler was missing; `evidence/reconciler` now exists.
- A cross-tenant and cross-principal test over Postgres belongs to the first real wiring.

## Blockers and constraints

- Protected path (CODEOWNERS), Tier 1. The caller must never return `err.Error()` to a client. Slot name and resource kind come from the pack (INV-14).

## What it needs

EL composition; the pack's slot and resource kind; EDG-01 slice 3c (as the old README says).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `evidence/portread` | reads | [../portread](../portread/README.md) |
| `evidence/reconciler` | classifies | [../reconciler](../reconciler/README.md) |
| `evidence/snapshot` | seals | [../snapshot](../snapshot/README.md) |
| `understanding/intentstore` | stored intent | [../../understanding/intentstore](../../understanding/intentstore/README.md) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./evidence/readseal/`.

## Sources and gaps

Read: old README, `readseal.go` header, grep of importers, tasks.csv. Not recorded: whether the orchestrator's Evidence port is satisfied elsewhere in production.
