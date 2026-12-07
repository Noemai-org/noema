# services/core/trust/intakeadapters

Date: 2026-12-06 · Status: built: production adapters of the T11 (policy) and T12 (clocks) ports

## What this is for

The intake defines two ports, `Policies` and `Clocks`, and this package implements them over the real engines: `trust/policy`, `trust/policystore`, `trust/clocks` and the pack's data. It decides nothing the engines do not decide and holds no threshold, TTL, at-risk fraction, routing rule or industry term.

## Tasks and requirements

- TRU-02 – Gate order T1 to T15 with evaluation trace – tasks.csv says Done
- TRU-06 – Clocks and SLA evaluation: transaction time, complaint time, configured SLA (SYNTHETIC), elapsed ... – tasks.csv says In progress (blocked: true)
- TRU-08 – Policy publication does not void grants eagerly (Block D, D8 – tasks.csv says In progress (blocked: true)
- TRU-14 – The TRUST_REFUSED Record event (A205, Q4): a Trust refusal is a Record event of its own kind, defined ... – tasks.csv says Backlog (blocked: true)
- No separate task ID: the session note is `status/TRU-adapters-policies-clocks.md`.
- PERD REQs in code: REQ-TRU-004, REQ-TRU-005, REQ-TRU-006, REQ-TRU-007; A306 (one evaluation per capability of the authorized set). SoT: INV-09, INV-19.

## What is done

- Policies: `LoadPolicyBook`, `NewPolicies(...).Evaluate`; the admission time, the facts and the publications are read through ports and checked; a published version whose stored document hash is empty or differs from the pack's is `ErrDrift` (fail closed).
- Clocks: `LoadClockBook`, `NewClocks`, `Applicable` and `Route`; an unknown node is an error and not 'no clock'.
- Errors have fixed public text; the cause stays reachable with `errors.Is` and `errors.As` (`errors.go`).
- Used by `cmd/core` and `orchestrator/portadapters/trust/intakesources`.

## What is not done

- Operational consequence in the earlier README: every publication made before migration 0035 has no document hash and fails with `ErrDrift` until a new version is published with `policypublish`.
- The `Admissions`, `FactSource` and `Anchors` ports are supplied by the composition root; this package builds none of them. What remains not built is in `status/TRU-adapters-policies-clocks.md` (not re-read in full here).

## Blockers and constraints

- The import rules in `trust/doc.go`: Trust may import `platform/*`, `internal/contracts` and read-only `evidence`; it must never import `execution`, `outcome`, a model, a provider or an explanation package (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Never read a clock (the query carries the reading), never order policy versions itself (the database does), never treat an absence as a negative fact (INV-19).
- INV-14 and AGENT-16: no pack identifier or number in code. `/services/core/trust/` is protected (Tier 1).

## What it needs

- The pack's at-risk fraction and routes (the earlier README said the pack had none; not re-verified).
- Re-publication of any pre-0035 policy.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/policy | the engine | [services/core/trust/policy/README.md](../policy/README.md) |
| trust/policystore | publication reads | [services/core/trust/policystore/README.md](../policystore/README.md) |
| trust/clocks | clock evaluation | [services/core/trust/clocks/README.md](../clocks/README.md) |
| trust/intake | defines the ports | [services/core/trust/intake/README.md](../intake/README.md) |
| cmd/policypublish | re-publishes policies | [services/core/cmd/policypublish](../../cmd/policypublish) |
| packs | policy and clock data | [packs](../../../../packs) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test ./trust/intakeadapters/ ./trust/policystore/` (the command in the earlier README). Tests that need PostgreSQL build a throwaway database through `internal/testpg`; they need a reachable PostgreSQL server. 

## Sources and gaps

- Read: earlier README, `doc.go`, file list, importers.
- Not recorded: the current open items of `status/TRU-adapters-policies-clocks.md`.
