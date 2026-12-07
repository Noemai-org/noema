# services/core/execution/recovery

Date: 2026-12-06 · Status: built (slices): recovery request handling, retry-order check, dispatch budget gate; not on the production path

## What this is for

When a write is uncertain or failed, the system must not simply try again. This package takes a recovery request and asks Trust to evaluate it afresh; only a new ALLOW with a new grant can authorise a retry. It also checks, over the verified Record rows, that every retry was preceded by a non-achieved verdict and a new ALLOW, and it counts dispatches per logical write against a budget.

<<<<<<< origin/main
## Tasks and requirements

- RCV-01 – Recovery evaluation through Trust (minimum for the slice: UNKNOWN → ESCALATE with ops alert) – tasks.csv says Done
- RCV-02 – Recovery budget (2 dispatches) and escalation when spent – tasks.csv says In progress (blocked: true)
- RCV-04 – Compensation executed through Trust as recovery, under a new ALLOW and grant, verified by Outcome – tasks.csv says Backlog (blocked: true)
- RCV-03 – Late evidence after escalation: attach to the case and notify – tasks.csv says Backlog (blocked: true)
- RCV-05 – Recovery on authoritative absence (INV-37). – tasks.csv says Unassessed
- PERD REQs in code: REQ-RCV-001 to REQ-RCV-004. SoT: INV-07, INV-15, INV-24, AGENT-08, AGENT-16.
=======
- `Handler.Handle(ctx, req)` takes a RecoveryRequest (`recovery-request.v1` fields: a verdict ID or a voided-grant ID, never both) and asks Trust, through the `Trust` port, to evaluate it afresh. The package imports neither Trust nor Outcome and has no method that dispatches.
  - Trust's `ALLOW` with a decision ID gives `RETRY_AUTHORISED` carrying that decision, only with an authoritative absence on record (below). The caller still needs a new grant (REQ-EXE-006).
  - A Trust error, a panic, `UNKNOWN`, an outcome that is not one of the seven, or an `ALLOW` with no decision is UNKNOWN: `ESCALATE` and an ops alert (PERD 30.2, REQ-RCV-001 failure behaviour). If the alert cannot be delivered the result is still `ESCALATE` and the failure is returned.
  - Any other Trust outcome (`ESCALATE`, `REJECT`, `CLARIFY`, `CONFIRM`, `WAIT`) gives `ESCALATE` with no alert from here, because Trust recorded why.
  - The context needs a deadline; a malformed request is refused before Trust is asked.
- `CheckRetryOrder(rows)` checks, over rows already read and verified, that every `DISPATCH_ATTEMPTED` with `attempt` > 1 is preceded, since the previous dispatch, by a `VERDICT` other than `ACHIEVED` and then by a `DECISION_MADE` with the outcome `ALLOW`. Each retry needs its own pair. A dispatch whose attempt cannot be read, and a verdict that cannot be read, are never taken as safe. The verdict is read from the payload Outcome writes (the verdict document nested under `verdict`, the enum at `verdict.verdict`); the flat `{"verdict": "<enum>"}` that the reconstruction projection reads is accepted too.

## Authoritative absence (RCV-05)

**Implements:** REQ-VER-008 (the retry half). SoT IDs: INV-37, INV-07, AGENT-07, AGENT-08. Rulings A887, A888.

- The `Findings` port gives the latest `find_effect` answer on record for the write of a request, with the instant of the read and of the latest dispatch.
- `RETRY_AUTHORISED` needs the same `ABSENT_AUTHORITATIVE` finding, later than the latest dispatch, before Trust is asked and again after its `ALLOW`.
- `FOUND`, `NOT_YET_KNOWN`, an unknown or missing answer, a failed read, a timeout, silence, a panic, a late answer or no port give `ESCALATE` with no decision ID and an ops alert `ABSENCE_NOT_PROVEN`.
- Trust is asked about every request whatever the finding says (REQ-RCV-001).

Not built: the `Findings` adapter over the Record (no payload for the finding is defined yet), the release of the effect slot (inside the spend transaction, ruling A888, EXE-14 slice 2), the decision citing the finding (Trust), and the workflow that calls `Handle` (OUT-03).

## The budget (RCV-02)
>>>>>>> 3b21a8aabdd5aadc602c25d04b8a176fdba4744d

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
