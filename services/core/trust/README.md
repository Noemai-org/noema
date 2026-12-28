# services/core/trust

Date: 2026-12-06 · Status: container of the Trust engine packages (no code of its own besides `doc.go`)

## What this is for

Trust is the part of the core that decides whether one specific action on one specific target may become real now. It is deterministic and uses no model. Its decision is the only way a Decision Grant (the signed permission that Execution needs before any write) comes to exist. The core's composition code in `cmd/core` and the orchestrator adapters call it. This README indexes the packages inside it.

## Tasks and requirements

- TRU-01 – The seven-outcome type – tasks.csv says Done
- TRU-02 – Gate order T1 to T15 with evaluation trace – tasks.csv says Done
- TRU-03 – Policy model, loader, evaluator and precedence ladder – tasks.csv says Done
- TRU-04 – Three-layer authority – tasks.csv says In progress (blocked: true)
- TRU-05 – Decision Records written durably before grants – tasks.csv says Done
- TRU-06 – Clocks and SLA evaluation: transaction time, complaint time, configured SLA (SYNTHETIC), elapsed ... – tasks.csv says In progress (blocked: true)
- TRU-07 – Confirmation contract: binding_hash over the exact action, target and evidence – tasks.csv says In progress (blocked: true)
- TRU-08 – Policy publication does not void grants eagerly (Block D, D8 – tasks.csv says In progress (blocked: true)
- TRU-09 – Decision determinism: the same snapshot, intent and policy give the same decision – tasks.csv says Done
- TRU-10 – Disposition and action decision linkage: every action decision carried disposition_decision_id while a handoff had write steps; none has now (A2309)
- TRU-11 – Tenant rate limits and per-principal limits inside Trust – tasks.csv says Backlog
- TRU-12 – Mode 2-compatible Trust interface kept clean: Trust takes a typed request, not a conversation – tasks.csv says In progress
- TRU-13 – Basis binding: the Decision's basis (policy rule versions, evidence snapshot, freshness) is built by ... – tasks.csv says Done
- TRU-14 – The TRUST_REFUSED Record event (A205, Q4): a Trust refusal is a Record event of its own kind, defined ... – tasks.csv says Backlog (blocked: true)
- RES-01 – Reconciliation engine (pure function) with rules R1 and R2 from pack data – tasks.csv says Done
- RES-02 – Rules R3 to R7 from pack data – tasks.csv says Backlog
- PERD REQs named in `doc.go` and the earlier README: REQ-TRU-001, REQ-TRU-002, REQ-TRU-008, REQ-TRU-009, REQ-NFR-002. SoT: §13, INV-01.
- Per-package task lists are in each child README.

## What is done

- Every package in the table below has Go code except `authority`, which is an empty boundary package (`doc.go` only).
- The intake service (`intake`) runs the fifteen evaluation steps T1 to T15 and is wired in `cmd/core/wire_trust.go` (`intake.Service{...}`).
- Decisions, the Decision Record and grants are written by `recorder` and `grants`; policy by `policy`, `policystore` and `intakeadapters`; reconciliation by `reconcile` and `reconcile/mapping`; clocks by `clocks`; confirmations by `confirm`.

## What is not done

- `authority`: `doc.go` only. The three-layer authority engine is not built as its own package; the intake's T6 and T8 steps carry that logic today (see `authority/README.md`).
- Open work by tasks.csv: TRU-04, TRU-06, TRU-07, TRU-08, TRU-10, TRU-12 are In progress; TRU-11 and TRU-14 are Backlog. Details are in the child READMEs.

## Blockers and constraints

- The import rules in `trust/doc.go`: Trust may import `platform/*`, `internal/contracts` and read-only `evidence`; it must never import `execution`, `outcome`, a model, a provider or an explanation package (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Trust is deterministic, uses no model and no float for anything it decides on, and reads time only through `platform/clock` (INV-21).
- `/services/core/trust/` is a protected path in `.github/CODEOWNERS`, and it is a Tier 1 path for review (AGENTS.md section 11), so a change needs SR READY, green CI and a Founder approval.
- INV-14 / AGENT-04: no industry or country term and no hard-coded pack identifier in core code. Policy, thresholds and routing are pack data (REQ-OPS-003, AGENT-16).
- A change that weakens an invariant or a threshold stops with a CONFLICT block (AGENTS.md section 2).

## What it needs

- Founder decisions on items still open in `docs/open-decisions.md` of the docs repository, and any ruling still marked interim in the child READMEs.
- Pack data (policy, clocks, rule sets, mappings) from `packs/`; adapters for the intake ports from `orchestrator/portadapters`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| authority | empty boundary package | [services/core/trust/authority/README.md](authority/README.md) |
| clocks | clock status evaluation and routing | [services/core/trust/clocks/README.md](clocks/README.md) |
| confirm | confirmation binding and resolution | [services/core/trust/confirm/README.md](confirm/README.md) |
| decide | the decision type, gate order and basis | [services/core/trust/decide/README.md](decide/README.md) |
| exposure | writes EXPOSURE_RESERVED, EXPOSURE_RELEASED and EXPOSURE_RECORDED as core-trust; reads Outcome's watch close and incidents from the Record; releases an unspent grant's room at expiry (TRU-17, A1113, A1129, A1130, A1134) | [services/core/trust/exposure/README.md](exposure/README.md) |
| grants | builds and signs Decision Grants | [services/core/trust/grants/README.md](grants/README.md) |
| grants/keyfiles | loads the grant HMAC key ring from files | [services/core/trust/grants/keyfiles/README.md](grants/keyfiles/README.md) |
| intake | the T1 to T15 evaluation service | [services/core/trust/intake/README.md](intake/README.md) |
| intakeadapters | production adapters of the T11 and T12 ports | [services/core/trust/intakeadapters/README.md](intakeadapters/README.md) |
| policy | policy model, loader and evaluator | [services/core/trust/policy/README.md](policy/README.md) |
| policystore | published policy versions | [services/core/trust/policystore/README.md](policystore/README.md) |
| reconcile | pure reconciliation of evidence | [services/core/trust/reconcile/README.md](reconcile/README.md) |
| recorder | writes the Decision Record and grants, and the reservation (EXPOSURE_RESERVED) in the same transaction (TRU-17, A1130) | [services/core/trust/recorder/README.md](recorder/README.md) |
| Execution | consumes grants, never imports Trust | [services/core/execution/README.md](../execution/README.md) |
| Outcome | independent verification | [services/core/outcome/README.md](../outcome/README.md) |
| orchestrator adapters | implement the intake ports | [services/core/orchestrator/portadapters](../orchestrator/portadapters) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./trust/...` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Tests that need PostgreSQL build a throwaway database through `internal/testpg`; they need a reachable PostgreSQL server. 

## Sources and gaps

- Read: the earlier `trust/README.md` (it said the package was empty, which is stale), `trust/doc.go`, `status/TRU-*.md` names, `tasks.csv`, CODEOWNERS.
- Not recorded: which child packages are final; tasks.csv statuses lag the code in places (see child READMEs).
