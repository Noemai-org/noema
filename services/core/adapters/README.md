# services/core/adapters

Date: 2026-12-26 · Status: connectors and read ports built

## What this is for

Enterprise adapters: one Go interface per logical service, so core powers depend on interfaces only and an adapter can be replaced by a stub (REQ-ENV-001, REQ-NFR-006). The targets are the reference bank and the synthetic `mock-ledger`; the plan names them. The case system, its client and everything only it used left on 26 Dec 2026 (rulings A2309, A2310). Handoffs live in Noema's console and Record. This folder holds the read ports and shared vocabulary; `native/` and the reference bank's folder hold the connectors; `synthetic_tushe/` holds read clients; `outcome_e2e/`, `exposure_e2e/` and `conformance_e2e/` hold tests only.

## Tasks and requirements

- ENV-03 – Go adapter interfaces for the nine logical services; synthetic_tushe implementations – In progress (blocked=true) per tasks.csv.
- ENV-04 – Normalised adapter payloads (PERD 34.4) – In review (blocked=true). ENV-05 – Remaining adapters – In progress (blocked=true). EXE-05 – ROUTE_TO_INTERNAL_OWNER, RECORD_INVESTIGATION_EVIDENCE and LOG_COMPLAINT_REFERENCE end to end – In progress (blocked=true). All per tasks.csv.
- EVD-05 – Read hostility – Backlog. OUT-01 – Done. TST-05 – In progress (blocked=true). All per tasks.csv.
- REQ-ENV-001, REQ-NFR-006, REQ-EXE-007, REQ-CAP-002, REQ-ENV-002.

## What is done

- The read model of the Tushe-dependent services (`fin.go`: `Transactions`, `Ledger`, `Switch`, `Destination` and the `fin.*` payloads, PERD 34.4 [REC]; `readerror.go`; `sourceread_bridge.go`; `tushe_log.go`) moved to the connector package [`finread`](finread/) in PCK-07 B2 (A1052): a connector's own types, no longer in the core's port layer. The core's generic ports are in [`ports`](../ports/README.md).
- Tests: `no_case_system_test.go` (no path to a case system comes back); the others moved with their files. Children: [`synthetic_tushe`](synthetic_tushe/README.md), [`outcome_e2e`](outcome_e2e.md), `exposure_e2e` (tests only, no README: its notes are comments in `boundary_test.go`).

## What is not done

- Interfaces for `mock-customer` and `mock-policy`, beneficiary and principal-context reads: their fields are "fixed when the Tushe OpenAPI is frozen" (PERD 34.4); not guessed.
- `mock-clock` read client only when a slice needs it; clock control stays benchmark-only.

## Blockers and constraints

- No method can move money, close or resolve a case, change a priority, SLA or clock, or reach the truth or control listeners (BD-08, REQ-ENV-002). `fault-controller` and `fixture-loader` are benchmark-only and never live here. May import `platform/*` and `internal/contracts` only; imported only by `execution` and `evidence` (SoT section 51, `arch-lint.yml`). Standard library only. Tushe behaviour comes only from the governing documents (AGENTS.md section 2 item 4); nothing is inferred. No CODEOWNERS line for this folder.

## What it needs

- The Founder's confirmation to resume Tushe-dependent work (paused per the old note); the Tushe OpenAPI freeze for the unbuilt interfaces.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| synthetic_tushe | clients of the synthetic enterprise | [services/core/adapters/synthetic_tushe](synthetic_tushe) |
| outcome_e2e | end-to-end tests | [services/core/adapters/outcome_e2e](outcome_e2e) |
| exposure_e2e | end-to-end test of Outcome's watch events leading Trust's driver, through the Record only (A1138) | [services/core/adapters/exposure_e2e](exposure_e2e) |
| execution | calls the connectors through its ports | [services/core/execution](../execution) |
| evidence | calls the read ports | [services/core/evidence](../evidence) |
| synthetic | the synthetic enterprise | [synthetic](../../../synthetic) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../.github/workflows/core.yml) |
| `arch-lint.yml` workflow | CI check of the import boundaries (SoT section 51) | [.github/workflows/arch-lint.yml](../../../.github/workflows/arch-lint.yml) |

## How to run its tests

From `services/core/`: `go test ./adapters/...`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: old README, `tushe_log.go` head, test names.
- Not recorded: the status of the Tushe pause (a Founder decision) after 6 Nov 2026.

