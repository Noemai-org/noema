# services/core/outcome/verifier

Date: 2026-12-06 · Status: built: independent verification (OUT-01)

## What this is for

This is the heart of Outcome. `Verify` takes a verification request, waits out the settle window, checks the receipt's signature, reads the target itself through a read-only port, evaluates the pack's success predicate and returns a verdict. It fails closed: anything unclear is UNKNOWN. A redelivered request returns the stored verdict and reads and writes nothing.

## Tasks and requirements

- OUT-01 – Outcome Verifier: settle window – tasks.csv says Done
- OUT-02 – Predicate language v1 complete: case exists by key, status set, owner queue equals, attachment hash ... – tasks.csv says Done
- RCV-05 – Recovery on authoritative absence (INV-37). – tasks.csv says Unassessed
- TST-05 – Crash-point matrix: kill the core before the spend commits, after it and before dispatch, after ... – tasks.csv says In progress (blocked: true)
- ENV-14 – G0-N, the Noema half of G0 (DEC-2026-10-16 E4): TEN-01 to TEN-08 pass – tasks.csv says In progress (blocked: true)
- PERD REQs in `doc.go`: REQ-VER-001, REQ-VER-003, REQ-RCV-002. SoT: INV-04, INV-07, INV-19, INV-28.

## What is done

- `Request.RemedyWatch` (OUT-06 slice 3 round 3, A1132): the composition may ask that the remedy's post-remedy watch be opened by the Store in the verdict's transaction. The verifier hands it to the Store in `Write.RemedyWatch` only with an ACHIEVED verdict and with no other, and opens nothing itself (`remedy_watch_test.go`).
- `Verifier.Verify(ctx, Request)` and `New(Config)` (`verifier.go`); the config needs a clock, waiter, ID generator, target reader, the target entity (the pack's evidence entity the reader serves; no default), store, signer and an authenticity checker.
- `read.go`: reads only through `TargetReader` (`FindRecords`), which has no write method and returns generic `TargetRecord`s (A7); the connector's adapter converts its own records and names its own attributes; `verdict.go` and `watch.go`: the verdict and the watch row.
- Bindings are text, typed by the pack's variable: a reference, a string, an enum value or, since EXE-05, an Integer (an EPOCH binding, A740) in its canonical decimal form up to the predicate language's bound. Any other text for an Integer is UNKNOWN, never zero (INV-19; `epoch_binding_test.go`).
- `ReceiptAuthenticity.Check` runs before any read: an invalid signature raises a security event and an UNKNOWN verdict; a check that cannot run is UNKNOWN.
- `boundary.go`: the `PointAfterVerdictStored` crash hook (production leaves it nil).
- Tests: `verifier_test.go`, `ten02_test.go`, `verifier_pending_test.go`, `verifier_guard_test.go`, `verifier_boundary_test.go`.

## What is not done

- **Composed after G1 (A970, 6 Dec 2026):** no production caller of `verifier.New` is expected before G1; Outcome's verifier is composed afterwards. `/readyz` names the gap today as "execution: verifier not built" (`cmd/core/execution_side.go`, `WritePorts`). A README that says "no non-test caller" describes that state; it is not a defect.

- No non-test caller constructs a `Verifier` (grep). tasks.csv says OUT-01 and OUT-02 are Done; RCV-05 (recovery on authoritative absence, INV-37) is Unassessed.
- Pending outcomes and watches beyond the stored watch row belong to `watch` (empty).

## Blockers and constraints

- The import rules in `outcome/doc.go`: Outcome may import `platform/*`, `internal/contracts` and `evidence` for its own reads; it must never import `trust` or `execution` internals, a model or provider client (INV-01, SoT §51). The verifier must not import anything under `trust/` or `evidence/` (the verifier-independence lint, INV-04). The CI check is `arch-lint.yml`.
- Outcome decides success from its own reads. A receipt, an HTTP status, a workflow completion or Trust's snapshot is never proof (INV-04, AGENT-21). A timeout, a 5xx or silence is UNKNOWN or pending, never achieved (INV-07). No float.
- `/services/core/outcome/` is a protected path in `.github/CODEOWNERS` and a Tier 1 path for review (AGENTS.md section 11): SR READY, green CI, a Founder approval.
- INV-14 / AGENT-04: no industry or country term and no hard-coded pack identifier in core code. Outcome definitions and predicates are pack data.
- `doc.go`: the verifier reads the target only through its own port; an adapter implements it. It must not import adapters, trust or evidence.

## What it needs

- The `Store`, `Signer` and `ReceiptAuthenticity` implementations from `store`, the composition root and `receiptsig`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| outcome/request | builds its input | [services/core/outcome/request/README.md](../request/README.md) |
| outcome/store | persists the verdict | [services/core/outcome/store/README.md](../store/README.md) |
| outcome/receiptsig | the authenticity checker | [services/core/outcome/receiptsig/README.md](../receiptsig/README.md) |
| outcome/predicate | predicate binding | [services/core/outcome/predicate/README.md](../predicate/README.md) |
| internal/predicate | expression language | [services/core/internal/predicate](../../internal/predicate) |
| orchestrator verifier port | caller | [services/core/orchestrator/portadapters/verifier](../../orchestrator/portadapters/verifier) |
| adapters/outcome_e2e | end to end | [services/core/adapters/outcome_e2e](../../adapters/outcome_e2e) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test ./outcome/verifier/` (the command in the earlier `outcome/README.md`, which runs against a real PostgreSQL through `internal/testpg`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). The verifier tests use fakes for the ports.

## Sources and gaps

- Read: `doc.go`, `verifier.go` heads, file and test lists, importer greps, earlier outcome README.
- Not recorded: the full verdict taxonomy (see `types.go`).
