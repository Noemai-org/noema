# services/core/evidence

Date: 2026-12-06 · Status: the Evidence Layer; built in many slices, most of it called from `cmd/core`

## What this is for

The Evidence Layer is the core's only way to read facts about the world. It reads authoritative sources through adapters, tags every fact with where it came from, whether it can be trusted right now (a status such as KNOWN, STALE or UNAVAILABLE) and when it was read, records each as an immutable item, and seals sets of items into snapshots that Trust later decides over. It never writes to an enterprise system and never decides. Trust, the orchestrator and the explanation code consume what it produces.

## Tasks and requirements

- EVD-01 – Evidence items, immutable payloads, the FactStatus function – Done (tasks.csv)
- EVD-02 – Effective freshness, one refresh per source – Ready
- EVD-03 – Sealed context snapshots and evidence_set_hash – Done
- EVD-04 – Principal-scoped candidates API – Backlog, blocked=true (code exists in `candidates_api/`, `partymatch/`)
- EVD-05 – Read hostility – Backlog (tests exist in `readhostility/`)
- EVD-06 – Event time, ingestion time, injection screen – Done
- ENV-04 – Normalised adapter payloads (the reconciler, portread, readseal slices) – In review, blocked=true
- PERD REQs: REQ-CTX-001 to REQ-CTX-008, REQ-RES-001. SoT: INV-11, INV-12, INV-17, INV-19, INV-23.

## What is done

Packages, each with its own README: [layer](layer/) (status function, item builder), [freshness](freshness/), [snapshot](snapshot/), [injection](injection/), [payloadread](payloadread/), [portread](portread/), [reconciler](reconciler/), [readseal](readseal/), [epochport](epochport/), [notices](notices/), [noticerelay](noticerelay/), [candidates_api](candidates_api/), [partymatch](partymatch/), [readhostility](readhostility/) (tests only; its `testdata/` is recorded fault exchanges, data only). `cmd/core` composes `injection`, `payloadread`, `reconciler` and `epochport`.

## What is not done

- `readseal` has no importer in `cmd/core` (its collaborators are wired through `orchestrator/portadapters/trust/reconciler`).
- `freshness.Session` is called by no other package; the `Sink` that appends `EVIDENCE_REFRESHED` is not built.
- The `doc.go` of `layer` and `freshness` still say "empty boundary package" although code exists. This README does not edit them.

## Blockers and constraints

- `/services/core/evidence/` is a protected path (CODEOWNERS, both founders), Tier 1.
- May not write to an enterprise system, decide, let an enterprise string become an instruction, or import trust, execution or outcome (`doc.go`). No industry terms (INV-14).

## What it needs

Pack data (evidence sources, mappings, patterns), per-tenant logins for the evidence role, and the open items listed in each child README.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `adapters` | read ports it calls | [../adapters](../adapters/) |
| `record` | evidence events are appended through the chain | [../record](../record/README.md) |
| `orchestrator/portadapters/trust` | main consumer | [../orchestrator/portadapters/trust](../orchestrator/portadapters/trust/) |
| `trust` | decides over sealed snapshots | [../trust](../trust/) |
| Packs | source descriptors, injection patterns, matcher data | [../../../packs](../../../packs/) |
| CI | core workflow | [core.yml](../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./evidence/...`. Fuzz: `go test -fuzz FuzzAssignStatus ./evidence/layer/`. Database tests need PostgreSQL.

## Sources and gaps

Read: old README, `doc.go` files, tasks.csv, cmd/core grep. Not recorded: current CI state.
