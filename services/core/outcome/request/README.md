# services/core/outcome/request

Date: 2026-12-06 · Status: built: pure builder of the verification request

## What this is for

Before Outcome verifies, something has to turn a stored receipt, the stored plan and the pack's outcome definition into one verification request. This package does that as a pure function: it reads nothing, writes nothing and owns no clock. It refuses an unsigned receipt, one whose signature was not found VALID, an acknowledged claim without an external acknowledgement, and any mismatch of tenant, intent or plan hash.

## Tasks and requirements

- OUT-01 – Outcome Verifier: settle window – tasks.csv says Done
- STM-01 – Investigation projection: transitions.yaml (PERD §28.2), guarded commands, optimistic locking, a ... – tasks.csv says Done
- LANE-5 (slice 3): no row in tasks.csv; `status/LANE-5.md` and related files exist.
- PERD REQs in `doc.go`: REQ-VER-001, REQ-VER-003, REQ-OUT-001. SoT: INV-03, INV-04, INV-07, INV-12, AGENT-13, AGENT-21. Rulings cited: A547, A620, A635, A785, A798.

## What is done

- `Build(Inputs)` (`request.go`), `SubjectOf`, `NeedsEpoch`.
- `GrantRequests.For(ctx, tenantID, grantID)` (`reader.go`): loads the facts through a reader port and builds the request.
- The verification binds the epoch stored with the decision's intent (A798), and takes the whole subject reference (A785) per the `git log` messages.
- Tests: `request_test.go`, `reader_test.go`, `subject_test.go`, `epoch_test.go`, `epoch_stored_test.go`.

## What is not done

- Not recorded: further slices of LANE-5.

## Blockers and constraints

- The import rules in `outcome/doc.go`: Outcome may import `platform/*`, `internal/contracts` and `evidence` for its own reads; it must never import `trust` or `execution` internals, a model or provider client (INV-01, SoT §51). The verifier must not import anything under `trust/` or `evidence/` (the verifier-independence lint, INV-04). The CI check is `arch-lint.yml`.
- Outcome decides success from its own reads. A receipt, an HTTP status, a workflow completion or Trust's snapshot is never proof (INV-04, AGENT-21). A timeout, a 5xx or silence is UNKNOWN or pending, never achieved (INV-07). No float.
- May import only the standard library's pure parts and `outcome/verifier`; no database, file, socket or clock.

## What it needs

- The composition root maps the receipt row, plan row and pack into `Inputs` (`store.Reader` does it).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| outcome/verifier | consumes the request type | [services/core/outcome/verifier/README.md](../verifier/README.md) |
| outcome/store | its Reader supplies facts | [services/core/outcome/store/README.md](../store/README.md) |
| cmd/core | builds requests (`wire_outcome_requests.go`) | [services/core/cmd/core](../../cmd/core) |
| packs | outcome definitions | [packs](../../../../packs) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test ./outcome/request/` (the command in the earlier `outcome/README.md`, which runs against a real PostgreSQL through `internal/testpg`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database needed.

## Stored receipt alarm (OBS-06, A1790(a); interim, relayed)

`GrantRequests.For` reports a receipt whose signature check says INVALID to its `Alarm` (the `StoredReceiptAlarm` port; required, a source with none is `ErrIncomplete`). The refusal (`ErrReceiptNotVerified`, or `ErrReceiptUnsigned`) stands whatever the alarm answers, a failed alarm is returned beside it with `errors.Join`, and a check that could not tell, was not run or said VALID raises nothing. The alarm is raised before the pack's outcome is read, so a failure of the rest of the build never hides a forged receipt. The implementation is `outcome/store.Store.RaiseStoredReceiptInvalid`; the cause text is `CauseStoredReceiptFailedReverification`.

## Sources and gaps

- Read: `doc.go`, function list, test list, importers, `git log`.
- Not recorded: LANE-5's task row.
