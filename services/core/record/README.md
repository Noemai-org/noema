# services/core/record

Date: 2026-12-06 · Status: container folder for the Record (the append-only, hash-chained log of everything the core did) and the tools that read, check and export it

## What this is for

The Record is the core's independent witness: every consequential step is appended here as a signed event, each event hashing the one before it, so a later change is detectable. This folder holds the writer and verifier of that chain, the readers that serve it (reconstruction, export, bundle) and the checks run over it (completeness, anchoring, nightly verification). Trust, Execution, Outcome, the orchestrator and the edge write to or read from it through these packages. The Record can act on nothing and is never operational truth (`doc.go`).

## Tasks and requirements

- REC-01 – Record append: canonical JSON, hash chain per tenant – Done (tasks.csv)
- REC-03 – Reconstruction endpoint v1 – Done
- REC-04 – Completeness check per consequential decision – Done
- REC-05 – Chain verification: nightly job and on-demand endpoint – In progress, blocked=true
- REC-06 – Chain verifier in CI and nightly – Ready
- REC-07 – Record-head anchoring – Backlog, blocked=true (code exists in `anchor/`; see section 10)
- REC-08 – Authenticated Record writers (Ed25519) – Done
- REC-09 – Noema record export for the benchmark – Done
- REC-12 – Offline verifiable Record – Unassessed
- MEM-01 – Operational memory – In progress, blocked=true; MEM-03 – Labelled pairs – In progress
- PERD REQs: REQ-AUD-001 to REQ-AUD-007, REQ-MEM-001 to REQ-MEM-003. SoT: INV-10, INV-11, INV-12, INV-21.

## What is done

Ten packages are built and have tests: [chain](chain/), [verify](verify/), [completeness](completeness/), [payloadguard](payloadguard/), [admission](admission/), [keyannounce](keyannounce/), [reconstruct](reconstruct/), [export](export/), [anchor](anchor/), [bundle](bundle/). The reconstruction route is mounted by `cmd/core` when `NOEMA_RECORD_READ_DSN_DIR` is set (`cmd/core/recordpools.go`, `compose.go`).

## What is not done

- [memory](memory/) is an empty boundary (`doc.go` only).
- [pairs](pairs/) holds a specification only, no code.
- Several packages are libraries with no caller in `cmd/` yet: `keyannounce`, `export`, `anchor`, `bundle`, `completeness` have no importer outside the record folder (checked with grep of imports).

## Blockers and constraints

- `/services/core/record/` is a protected path in `.github/CODEOWNERS` (both founders); it is Tier 1 under AGENTS section 11.
- The root `doc.go` allows only `platform/*` and `internal/contracts` imports and forbids acting, model or provider clients, and floats.
- INV-11 (a chain that does not verify is refused), INV-10, INV-21 (deterministic output).

## What it needs

Founder decisions and wiring noted in each child README: the anchor store credentials, the verifier endpoint, tenant logins for the readers.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Migrations | define the Record tables, roles and read functions | [../migrations](../migrations/README.md) |
| Contracts | `record-event.v3`, `reconstruction.v3` | [../../../contracts](../../../contracts/) |
| `cmd/record-verify` | runs the verifier | [../cmd/record-verify](../cmd/record-verify/) |
| `cmd/core` | mounts the reconstruction route | [../cmd/core](../cmd/core/) |
| CI | core workflow and nightly verification | [core.yml](../../../.github/workflows/core.yml), [record-verify-nightly.yml](../../../.github/workflows/record-verify-nightly.yml) |

## How to run its tests

`cd services/core && go test ./record/...` (Makefile target `test` runs `go test ./...`). Most tests need PostgreSQL server binaries or `NOEMA_TEST_DATABASE_URL`.

## Sources and gaps

Read: this folder's old README, `doc.go` files, tasks.csv, `cmd/core/compose.go`, `cmd/core/recordpools.go`, CODEOWNERS. The old text said `memory/` and `verify/` were empty and reconstruction not wired; both are stale. Not recorded: whether any CI run passes today.
