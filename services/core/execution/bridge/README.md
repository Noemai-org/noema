# services/core/execution/bridge

Date: 2026-12-24 · Status: built: joins the controller to a connector

## What this is for

The controller talks to the outside world only through ports. This package implements two of them over any connector of `action-connector.v1`: the Dispatcher (the one write) and the Revalidator (the fresh read before the write). The served pack's descriptor names the command, the parameters and the reads; this package names no capability. It carries the connector's answer across with the raw status code beside the class, and decides nothing.

## Tasks and requirements

- EXE-03 – Idempotency key exactly as PERD §27.2: "idk_v1_" + hex(SHA-256(LP(tenant_id) ‖ LP(principal_id) ‖ ... – tasks.csv says Done
- EXE-04 – Conditional writes with expected version – tasks.csv says Done
- EXE-05 – ROUTE_TO_INTERNAL_OWNER, RECORD_INVESTIGATION_EVIDENCE and LOG_COMPLAINT_REFERENCE end to end, each ... – tasks.csv says In progress (blocked: true)
- EXE-09 – EXE-05 complaint follow-up: restore the log_complaint_reference mapping with the condition carried ... – tasks.csv says In progress (blocked: true)
- CAP-01 – Per-capability limits, timeouts and circuit breakers from descriptor data – tasks.csv says In progress (blocked: true)
- PERD REQs in the earlier README: REQ-EXE-003, REQ-EXE-004, REQ-EXE-006, REQ-EXE-007, REQ-CAP-002. SoT: INV-03.

## What is done

- `ConnectorDispatcher` and `ConnectorRevalidator` (`connector_dispatch.go`, `connector_revalidate.go`, `scoped_connector.go`; EXE-16). A governed write goes through a connector that takes the reservation; any other write through a `Scope`, which makes the connector of one planned write.
- A capability the pack does not bind, or a parameter its `param_map` does not know, makes no call and is a defect (REQ-CAP-002). The revalidation of such a capability is an error, so E7 voids its grant.
- A declared read is judged from the connector's answer; a read that nobody makes is listed by the connector (`Unread`), never passed in silence. Two versions of one target are refused, because which of them the write is conditional on would be a guess.
- `Site` (`site.go`, A707 interim) hands both ports out over one client; `execution/casesource` builds the production one.
- The per-capability case switch (`dispatch.go`, `revalidate.go`) is retired (24 Dec 2026). A frozen copy is the reference of the parity proof in `adapters/caseconnector`. `neutrality_ratchet_test.go` asserts that no capability id is left in execution code.
- Tests run the case path as `execution/casesource` builds it, over a recording stand-in for the client; the client's behaviour under faults is in its own contract tests and `execution/e2e`.

## What is not done

- The earlier README says the revalidation is the first line only and the target's conditional create is the guard.
- The complaint capability has no `adapter_binding` in the pack and gets none (HO's ruling, 24 Dec 2026), so it is refused; the connector's command for it is reached by tests only.

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Execution carries out exactly what a grant allows, once. It has no discretion: no retry without a new grant (AGENT-08), a timeout, a 5xx or silence is `OUTCOME_UNKNOWN` (INV-07), an HTTP 200 is not an outcome (INV-04, AGENT-21), and it cannot declare success (Outcome does).
- No write without a valid, unspent, revalidated grant (INV-03, INV-17). No float anywhere in the money path (arch-lint `money-float-area`).
- `/services/core/execution/` is a protected path in `.github/CODEOWNERS` and a Tier 1 path for review (AGENTS.md section 11): SR READY, green CI, a Founder approval.
- INV-14 / AGENT-04: no industry or country term and no hard-coded pack identifier in core code. Limits, budgets and thresholds come from pack data (AGENT-16, REQ-AGT-005).

## What it needs

- A connector of the target system (`adapters/caseconnector` for the case system).
- Pack capability descriptors.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution/controller | owns the ports | [services/core/execution/controller/README.md](../controller/README.md) |
| adapters/caseconnector | the case system's connector | [services/core/adapters/caseconnector](../../adapters/caseconnector/README.md) |
| execution/casesource | builds the case site | [services/core/execution/casesource/README.md](../casesource/README.md) |
| execution/e2e | exercises it end to end | [services/core/execution/e2e/README.md](../e2e/README.md) |
| execution/registry | capability descriptors | [services/core/execution/registry/README.md](../registry/README.md) |
| cmd/core | builds the site | [services/core/cmd/core](../../cmd/core) |
| mock-case | the reference target | [synthetic/mock_case](../../../../synthetic/mock_case) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/bridge/...` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). 

## Sources and gaps

- Read: earlier README, `doc.go`, file list, importers, tasks.csv.
- Not recorded: the exact capability IDs (they are pack data and kept out of core text).
