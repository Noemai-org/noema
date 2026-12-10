# services/core/adapters

Date: 2026-12-06 · Status: case adapter and read ports built; two client folders below

## What this is for

Enterprise adapters: one Go interface per logical service, so core powers depend on interfaces only and an adapter can be replaced by a stub (REQ-ENV-001, REQ-NFR-006). The POC target is the synthetic enterprise (the Tushe environment plus the `mock-case` service). This folder holds the interfaces and shared vocabulary; `synthetic_tushe/` holds the clients; `outcome_e2e/` holds end-to-end tests only.

## Tasks and requirements

- ENV-03 – Go adapter interfaces for the nine logical services; synthetic_tushe implementations – In progress (blocked=true) per tasks.csv.
- ENV-04 – Normalised adapter payloads (PERD 34.4) – In review (blocked=true). ENV-05 – Remaining adapters – In progress (blocked=true). EXE-05 – ROUTE_TO_INTERNAL_OWNER, RECORD_INVESTIGATION_EVIDENCE and LOG_COMPLAINT_REFERENCE end to end – In progress (blocked=true). All per tasks.csv.
- EVD-05 – Read hostility – Backlog. OUT-01 – Done. TST-05 – In progress (blocked=true). All per tasks.csv.
- REQ-ENV-001, REQ-NFR-006, REQ-EXE-007, REQ-CAP-002, REQ-ENV-002.

## What is done

- `case.go` (`adapters.Case` interface and shared types `WriteResult`, `TransportClass`, `CaseRecord`, `CaseQuery`, `CasePage`, `ReadError`), `fin.go` (read ports `Transactions`, `Ledger`, `Switch`, `Destination` and `fin.*` payloads, PERD 34.4 [REC]), `tushe_log.go` (neutral types for the transition log and the event feed, delta v1.3, A248/A310).
- Tests: `fin_test.go`, `tushe_fold_test.go`. Children: [`synthetic_tushe`](synthetic_tushe/README.md), [`outcome_e2e`](outcome_e2e/README.md).

- A1117 (SYNTHETIC): `native/` is the client for a target that serves `action-connector.v1` itself, driven by a binding file; `gwsyn/` binds the benchmark pack's three commands and its `entry`, `hold` and `record` evidence over `mock_ledger` and `mock_customer`; `acctprofile/` is the read-only `profile` source of the `acct` pack over `mock_customer`. Qualification: `benchmark/connector_kit/test_native_live.py`. Nothing in `cmd/core` composes them.

## What is not done

- Interfaces for `mock-customer` and `mock-policy`, beneficiary and principal-context reads: their fields are "fixed when the Tushe OpenAPI is frozen" (PERD 34.4); not guessed.
- `mock-clock` read client only when a slice needs it; clock control stays benchmark-only.
- A live run of the contract tests in CI needs a workflow change (a protected path).
- The Execution bridge for `KeyCollision` security events (EXE tasks).

## Blockers and constraints

- No method can move money, close or resolve a case, change a priority, SLA or clock, or reach the truth or control listeners (BD-08, REQ-ENV-002). `fault-controller` and `fixture-loader` are benchmark-only and never live here. May import `platform/*` and `internal/contracts` only; imported only by `execution` and `evidence` (SoT section 51, `arch-lint.yml`). Standard library only. Tushe behaviour comes only from the governing documents (AGENTS.md section 2 item 4); nothing is inferred. No CODEOWNERS line for this folder.

## What it needs

- The Founder's confirmation to resume Tushe-dependent work (paused per the old note); the Tushe OpenAPI freeze for the unbuilt interfaces.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| synthetic_tushe | clients of the synthetic enterprise | [services/core/adapters/synthetic_tushe](synthetic_tushe) |
| outcome_e2e | end-to-end tests | [services/core/adapters/outcome_e2e](outcome_e2e) |
| execution | calls the case interface | [services/core/execution](../execution) |
| evidence | calls the read ports | [services/core/evidence](../evidence) |
| synthetic | the synthetic enterprise | [synthetic](../../../synthetic) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../.github/workflows/core.yml) |
| `arch-lint.yml` workflow | CI check of the import boundaries (SoT section 51) | [.github/workflows/arch-lint.yml](../../../.github/workflows/arch-lint.yml) |

## How to run its tests

From `services/core/`: `go test ./adapters/...`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: old README, `tushe_log.go` head, test names.
- Not recorded: the status of the Tushe pause (a Founder decision) after 6 Nov 2026.

## Earlier notes (kept from earlier sessions)

**What it does.** Enterprise adapters: one Go interface per logical service, so the core powers depend on interfaces only and an adapter can be replaced by a stub (REQ-ENV-001, REQ-NFR-006). The POC target is the synthetic enterprise (Tushe, plus `mock-case`).

**REQs.** REQ-ENV-001, REQ-NFR-006, REQ-EXE-007, REQ-CAP-002, REQ-ENV-002.

### What is built (ENV-03, first slice, 25 Oct 2026)

- `case.go`: the interface `adapters.Case` for `mock-case` (create with idempotency key, route with expected version, get, find) and the shared vocabulary: `WriteResult`, `TransportClass` (same strings as `execution/controller`; a test there keeps them identical), `CaseRecord`, `CaseQuery`, `CasePage`, `ReadError`.
- `synthetic_tushe/case_client.go`: `CaseClient`, the implementation (see that folder's README).
- `fin.go`: the read ports of the Tushe-dependent services (`Transactions`, `Ledger`, `Switch`, `Destination`) and the normalised `fin.*` payloads of PERD 34.4 [REC] (ENV-04 slice 1, 6 Nov 2026). Every read takes a `Scope` (tenant and authenticated principal, INV-12). `Validate` refuses a missing field or a value the port does not know as `MALFORMED`; `Unavailable` is a real answer, never an empty one; `CandidatePage.ProvesAbsence` is true only for an empty page marked complete. The field names are the stand-in's reading, not Tushe's; as written then: no implementation of these ports talked to Tushe (DEC-2026-11-06 A10). Now `synthetic_tushe/StandinClient` implements them against the stand-in, and `synthetic_tushe/TusheReader` reads two Tushe lists (delta v1.3, A310).

### What is not built, and why

- Interfaces for `mock-customer` and `mock-policy`, and the beneficiary and principal-context reads (PERD 34.4 fixes no normalised shape for them): their payload fields are "fixed when the Tushe OpenAPI is frozen" (PERD §34.4) and the Tushe-dependent work is paused until the Founder confirms. Nothing is guessed.
- `fault-controller` and `fixture-loader`: benchmark-only, never reachable from core or model (PERD §34.2, §34.4, REQ-ENV-002; amendment to §34.1 in a docs pull request). Their clients go under `benchmark/runner/` and `benchmark/fixtures/`, never here.
- `mock-clock`: a read-only client is added here only when a slice needs it (PERD §64.2 lists clock clients); clock control (`simulate/advance`) stays benchmark-only.
- Complaint and evidence-attach operations of `mock-case`: next slice.

### Constraints

- No method can move money, close or resolve a case, change a priority, an SLA or a clock, or reach the truth or control listeners (BD-08, REQ-ENV-002).
- May import `platform/*` and `internal/contracts` only; imported only by `execution` and `evidence` (SoT §51). No provider, no model call.
- Standard library only: this slice adds no dependency.

### Open

- A live run of the contract tests in CI: the tests replay recordings of the real mock-case. A live job needs a workflow change (a protected path).
- The Execution bridge that turns a `WriteResult` into a controller `TransportResult` and the security event for `KeyCollision` (EXE tasks).

**Tests.** `go test ./adapters/...` from `services/core/`.

### Conditional complaint log (A185, noema#522; mock-case noema#537)

Every complaint log is conditional on the case having no complaint yet (the precondition of `log_complaint_reference`, "no complaint for the subject and epoch"; a case is the subject and epoch; A185). The case client always sends `If-None-Match: *`: there is no option to leave it out (A229), so a caller cannot forget it. A `412 PRECONDITION_FAILED` answer is a refused create-if-absent: `ClassDuplicateCreate` with `ExistingComplaintRef` (the complaint the target holds, to read back; never this write's result, and a create has no version token). Any other 412 body is a plain rejection. Tests: `synthetic_tushe/complaint_conditional_test.go` (the documented answer shape, no database) and `outcome_e2e/complaint_conditional_test.go` (the real mock-case: one acknowledgement, a named refusal, a replay, and eight concurrent logs giving exactly one; CI). The bridge that maps the capability and carries the condition is C1's (noema#522).
