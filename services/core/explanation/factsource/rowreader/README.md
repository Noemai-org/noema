# services/core/explanation/factsource/rowreader

Date: 2026-12-24 · Status: built and tested; not composed into `cmd/core`

## What this is for

This is the part of the explainer's facts source that reads the database. `Reader` reads one decision's stored rows (the Decision Record, the sealed snapshot's classification, the admitted intent's subject, and the grants, receipts and verdicts of its investigation) as the tenant's own Trust login in one read-only transaction, with the tenant named in every statement. `Source` turns them into `explanation-facts.v2` through the pure `factsource` package.

## Tasks and requirements

- EXP-01 – Template-only explanations (orders A550, A556, A665, A675, A710) – In progress, blocked=true (tasks.csv)
- PERD REQs: REQ-EXP-001, REQ-EXP-002, REQ-SEC-004, REQ-RES-003. SoT: INV-04, INV-07, INV-11, INV-12, INV-13, INV-14, INV-19, INV-21.

## What is done

- A case reference needs an ACKNOWLEDGED receipt with its acknowledgement and an ACHIEVED verdict. The outcome comes from the verdict's own definition; the classification from the sealed snapshot.
- A handoff that Trust decided on the state itself (T10) names no snapshot (A663). Its state is that of the snapshot its own evaluation sealed (`early_class.go`); a handoff made earlier has no state and is not explained.
- Which row explains (A727): a verdict row of the decision's own grant wins (the latest verdict of a receipt; two differing verdicts at one instant refuse the whole read). With no verdict, only an ALLOW record with no grant of its own and a configured no-write outcome (`Config.NoWriteOutcome`) is explained from the record. A decision with its own grant and no verdict is `ErrNoVerdict`; a record outcome outside the seven is `ErrMismatch`.
- It does not re-check signatures (INV-29). Payment facts and locale come from seams the composition fills; the locale must be one of `Config.Locales`, the set the pack allows (`explanation-facts.v3`). Tests: `read_db_test.go` (database), `source_test.go`, `main_test.go`.
- A refusal made before any evidence was read (UND-07, 24 Dec 2026): the decision names no snapshot, so it has no classification. It is explained only by a text the pack wrote for that one reason: `<node>/REJECT_<REASON>` for a node with no outcome (`Config.Declines`), or `<no-write outcome>/REJECT_<REASON>`. Example: a request the pack does not cover. The text gets no fact and no movement is read. Any other decision with no snapshot is still refused.
- "Nothing was read for this refusal" (OUT-04, A2157; `unread.go`, 25 Dec 2026): `RefusedUnread` is true only for a stored REJECT that names no snapshot, in an investigation with no `evidence_item` and no `context_snapshot` row. A read of an earlier turn counts, because an evidence row names an investigation and not a decision. A read that fails is an error, and the Explainer then keeps the claim.

## What is not done

- No non-test importer of this package (grep). The case team, case clock, actions, advice and next-step facts are unknowns or empty until their rows exist (`status/EXP-01.md`).

## Blockers and constraints

- May import only the standard library, the database driver, `explanation`, `explanation/factsource`, `internal/contracts` and `platform/clock`. Reads only as the tenant's Trust login; every statement names the tenant, and row-level security binds it again. INV-04: an HTTP 200 is never an outcome; a write is never explained from a record alone.

## What it needs

The tenant's Trust login pool; the pack's no-write outcome ID; EL composition.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `explanation/factsource` | pure fact builder | [../README.md](../README.md) |
| `explanation` | `FactsSource` interface | [../../README.md](../../README.md) |
| `evidence/snapshot` | sealed classification read | [../../../evidence/snapshot](../../../evidence/snapshot/README.md) |
| Migrations | the stored tables | [../../../migrations](../../../migrations/README.md) |
| CI | core workflow | [core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./explanation/factsource/rowreader/`. `read_db_test.go` needs PostgreSQL.

## Sources and gaps

Read: `doc.go`, file list, grep of importers, old explanation README. This folder had no README before. Not recorded: the table list read by `read.go` in detail.

## The refusal of a late confirmation (TRU-07, A1967)

A REJECT for `NOT_AUTHORIZED` that rests on a confirmation request refuses an ACCEPT whose facts changed. It is explained by the pack's template `<no-write outcome>/REJECT_CONFIRMATION_BINDING_MISMATCH_<CLASSIFICATION>`, where the classification is the one the refusal was decided on: the new state. The pack writes one sentence for each state. A state with no sentence is not explained: the run ends REJECTED with no text, and the reason codes are in the Record and in the orchestrator's `Result.ReasonCodes`. Any later refusal that also names a request and gives `NOT_AUTHORIZED` for another cause must first store what tells them apart.
