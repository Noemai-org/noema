# services/core/execution/registry

Date: 2026-12-06 · Status: built: capability registry (slice EXE-01)

## What this is for

The registry is the list of everything Noema may call. It loads the capability descriptors from a pack, refuses the whole set if any descriptor is incomplete, and hands out a `Callable` handle only for a registered, non-prohibited capability. Prohibited capabilities are registered so they reject, but they have no handle and no adapter. The planner, the bridge and Trust's step T4 use it.

## Tasks and requirements

- EXE-01 – Registry loader – tasks.csv says Done
- CAP-01 – Per-capability limits, timeouts and circuit breakers from descriptor data – tasks.csv says In progress (blocked: true)
- CAP-02 – Compensation declared per capability (NONE_REQUIRED, INVERSE_CAPABILITY, ESCALATE_ONLY) for all four ... – tasks.csv says Backlog
- PCK-02 – packcheck validate: schema, references, predicate type-checking, freshness fields, risk class vs ... – tasks.csv says Done
- TST-01 – Property tests INV-03, INV-07, INV-08, INV-05, INV-18 wired into CI – tasks.csv says Done
- PERD REQs in code: REQ-CAP-001, REQ-CAP-002, REQ-CAP-003. SoT: INV-05, INV-18, BD-08, AGENT-06.

## What is done

- `Load` and `New` refuse an empty or duplicate set, an incomplete descriptor (`SCHEMA_INVALID`) and a monetary-write descriptor not marked prohibited (`INTERNAL_SAFETY_BLOCK`); `Callable`, `IsProhibited`, `Registered`, `IDs`, `Prohibited`, `RatePerPrincipalPerHour` (`registry.go`).
- Tests: `registry_test.go`, `property_test.go` (rapid), and `scan_test.go`, a static scan that no non-test, non-generated Go file in `services/core` names a prohibited operation.

## What is not done

- Limits, timeouts and breakers per capability are in `execution/breaker` and `limits`, not here; compensation rules (CAP-02) are Backlog in tasks.csv.
- It does not decide which capabilities are prohibited; that is pack data (checked by `packcheck`, PCK-02).

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Execution carries out exactly what a grant allows, once. It has no discretion: no retry without a new grant (AGENT-08), a timeout, a 5xx or silence is `OUTCOME_UNKNOWN` (INV-07), an HTTP 200 is not an outcome (INV-04, AGENT-21), and it cannot declare success (Outcome does).
- No write without a valid, unspent, revalidated grant (INV-03, INV-17). No float anywhere in the money path (arch-lint `money-float-area`).
- `/services/core/execution/` is a protected path in `.github/CODEOWNERS` and a Tier 1 path for review (AGENTS.md section 11): SR READY, green CI, a Founder approval.
- INV-14 / AGENT-04: no industry or country term and no hard-coded pack identifier in core code. Limits, budgets and thresholds come from pack data (AGENT-16, REQ-AGT-005).
- Prohibited capabilities have no adapter and no callable path (BD-08, INV-05, REQ-CAP-002). Resend is prohibited.

## What it needs

- A pack with the eight prohibited capabilities marked.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution/planner | builds plans from callables | [services/core/execution/planner/README.md](../planner/README.md) |
| execution/bridge | dispatches mapped capabilities | [services/core/execution/bridge/README.md](../bridge/README.md) |
| trust orchestrator adapters | T4 and planner use it | [services/core/orchestrator/portadapters/trust](../../orchestrator/portadapters/trust) |
| contracts | capability descriptor schema | [contracts](../../../../contracts) |
| packs | descriptors | [packs](../../../../packs) |
| tools/lint | static checks | [tools/lint](../../../../tools/lint) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/registry/` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Use `-rapid.checks=N` for a deeper run and `-rapid.nofailfile` when running mutations (from the earlier README).

## Sources and gaps

- Read: earlier README, `doc.go`, function list, importers, tasks.csv.
- Not recorded: CAP-02 partial code, if any.
