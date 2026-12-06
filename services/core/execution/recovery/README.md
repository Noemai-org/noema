# services/core/execution/recovery

Date: 2026-12-06 · Status: built (slices): recovery request handling, retry-order check, dispatch budget gate; not on the production path

## What this is for

When a write is uncertain or failed, the system must not simply try again. This package takes a recovery request and asks Trust to evaluate it afresh; only a new ALLOW with a new grant can authorise a retry. It also checks, over the verified Record rows, that every retry was preceded by a non-achieved verdict and a new ALLOW, and it counts dispatches per logical write against a budget.

## Tasks and requirements

- RCV-01 – Recovery evaluation through Trust (minimum for the slice: UNKNOWN → ESCALATE with ops alert) – tasks.csv says Done
- RCV-02 – Recovery budget (2 dispatches) and escalation when spent – tasks.csv says In progress (blocked: true)
- RCV-04 – Compensation executed through Trust as recovery, under a new ALLOW and grant, verified by Outcome – tasks.csv says Backlog (blocked: true)
- RCV-03 – Late evidence after escalation: attach to the case and notify – tasks.csv says Backlog (blocked: true)
- RCV-05 – Recovery on authoritative absence (INV-37). – tasks.csv says Unassessed
- PERD REQs in code: REQ-RCV-001 to REQ-RCV-004. SoT: INV-07, INV-15, INV-24, AGENT-08, AGENT-16.

## What is done

- `Handler.Handle` (`recovery.go`): Trust ALLOW with a decision ID gives `RETRY_AUTHORISED`; anything unclear gives ESCALATE plus an ops alert; the context needs a deadline.
- `CheckRetryOrder` (`order.go`): each dispatch beyond the first needs a verdict other than ACHIEVED and then an ALLOW; `COMPENSATED` authorises nothing (ruling A68 as cited in the earlier README).
- `NewGate`, `Gate.Decide`, `CheckBudget` (`budget.go`): the budget comes from pack data, there is no default, and below 1 is refused.
- Tests include a rapid property over Record sequences.

## What is not done

- **Composed after G1 (A970, 6 Dec 2026):** no production caller of `execution/recovery` is expected before G1; it is composed afterwards. `/readyz` names a `recovery` gap for the orchestrator's recovery slice (`cmd/core/compose_surfaces.go`) while no recovery setting is given; that line is about `orchestrator/recovery`, not this package, and no `/readyz` line names `execution/recovery` itself (grep of non-test code in `cmd/core`).

- No importer in `services/core` (grep): the recovery decision path in production is `orchestrator/recovery` and the ledger's database guard. The Temporal recovery workflow that calls `Handle` and compensation (RCV-04, Backlog) are not here.
- The earlier README says enforcement inside Spend was open for a ruling; the ledger now enforces the budget in the database (migration 0023, see `execution/ledger`). The Go gate here is therefore not the enforcement point.
- tasks.csv: RCV-01 Done; RCV-02 In progress (blocked true); RCV-03, RCV-04 Backlog; RCV-05 Unassessed.

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Execution carries out exactly what a grant allows, once. It has no discretion: no retry without a new grant (AGENT-08), a timeout, a 5xx or silence is `OUTCOME_UNKNOWN` (INV-07), an HTTP 200 is not an outcome (INV-04, AGENT-21), and it cannot declare success (Outcome does).
- The package imports neither Trust nor Outcome and has no method that dispatches. The recovery decision table is Trust policy data, not code here.

## What it needs

- A caller (the recovery workflow); the budget value from pack data.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust | evaluated through a port | [services/core/trust/README.md](../../trust/README.md) |
| execution/ledger | enforces the budget in the database | [services/core/execution/ledger/README.md](../ledger/README.md) |
| orchestrator/recovery | the production recovery path | [services/core/orchestrator/recovery](../../orchestrator/recovery) |
| execution/limits | loads the budget | [services/core/execution/limits/README.md](../limits/README.md) |
| outcome | supplies the verdicts it reads | [services/core/outcome/README.md](../../outcome/README.md) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/recovery/` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database.

## Sources and gaps

- Read: earlier README, `doc.go`, file list, importer grep, tasks.csv.
- Not recorded: how `orchestrator/recovery` relates to `Handle` in detail.
