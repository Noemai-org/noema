# services/core/understanding/intentstore

Date: 2026-12-06 · Status: built and tested; used by `cmd/core`, the interpreter, resume and the Trust adapters

## What this is for

Once the gate admits an Intent Object, it is kept here, one row per version, with the hash the gate computed. The Record event `INTENT_ADMITTED` is appended first in the same transaction. Trust reads an intent by reference, and Execution reads the hash of the latest admitted intent of an investigation. Nothing can update or delete a stored intent.

## Tasks and requirements

- UND-04 – Schema gate in core (this store holds what it admits) – Done (tasks.csv)
- AMB-03 – Answer binding (`SaveAnswering`, `LatestOf`, `AnsweredBy`) – Backlog, blocked=true; `status/AMB-03-intentstore-answer.md`
- INP-01 – Conversation continuity (`SaveResuming`) – Backlog; `status/INP-01-resumed.md`
- PERD REQs: REQ-INT-001, REQ-SEC-004, REQ-AUD-001, REQ-INP-004, REQ-AMB-004. SoT: INV-11, INV-12, INV-17, INV-19, EC-E16. Rulings A151, A136, A345 (S1), A520.

## What is done

| Piece | What it does |
|---|---|
| Migration `0026_admitted_intent.sql` | table `admitted_intent` (key tenant, intent id, version), insert-only, forced row-level security, tenant guard, INSERT and SELECT to `orchestrator_rw`, SELECT to `trust_rw` and `execution_rw` |
| Migrations `0033` and `0037` | `logical_resolution_epoch` (`>= 1` after 0037) and nullable `subject_ref`; an epoch above 1 needs a subject |
| `Store.Save(ctx, actor, Admitted)` | one transaction: `INTENT_ADMITTED` (as `core-workflows`), then the row. First it checks the document is canonical RFC 8785, `intent_hash` is the SHA-256 of exactly those bytes, and the columns equal the document's own, else `ErrNotBound` with no event and no row |
| `SaveAnswering`, `SaveResuming` | the answered-slot and follow-up variants of the save |
| `Reader.Get`, `Latest`, `LatestOf` | read as the reader's own tenant login; another tenant's row is `ErrNotFound` |
| `Verify(Admitted)` | public check that a document is the admitted intent its hash says (used by `cmd/core/compose_planner.go`) |

The database refuses: a document that disagrees with its columns, a version that does not follow its predecessor in the same correlation, a second intent in a correlation, a row by another tenant's login or any other power, any update, delete or truncate. Payload keys of the event: `intent_node`, `intent_id`, `version`, `intent_hash`; never input text. Tests start a throwaway Postgres through `internal/testpg`.

## What is not done

- The old text said "No wiring in `cmd/core`"; that is stale (`cmd/core` imports this package).
- Trust's use of the epoch (case rows and the complaint clock of A345 S1 and S3) is not here.
- The form of `intent_hash` with fractional numbers is closed by basis-point integers (A173); the store stores the hash as given and does not recompute it.

## Blockers and constraints

- Migrations are forward-only and Tier 1. The tenant is bound twice (a `BEFORE INSERT` guard and the RLS `WITH CHECK`).

## What it needs

PostgreSQL with the migrations applied; the orchestrator login per tenant.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `understanding/interpreter` | calls `Save` | [../interpreter](../interpreter/README.md) |
| `understanding/resume` | calls `Latest` | [../resume](../resume/README.md) |
| `record/chain` | event append | [../../record/chain](../../record/chain/README.md) |
| Trust adapters, `evidence/readseal` | readers | [../../orchestrator/portadapters/trust](../../orchestrator/portadapters/trust/) |
| Migrations | 0026, 0033, 0037 | [../../migrations](../../migrations/README.md) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race ./understanding/intentstore/`.

## Sources and gaps

Read: old README, `store.go`, `answered.go`, `verify.go` signatures, migrations listing, tasks.csv. Not recorded: PR numbers of the later slices.
