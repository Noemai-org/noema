# services/core/trust/decide

Date: 2026-12-06 · Status: built: the decision type, gate order T1 to T15, clarification and basis

## What this is for

This package builds Trust's one decision per evaluation. Its types make forbidden decisions impossible to write: an intent that is not fully resolved can only lead to CLARIFY or ESCALATE, and an ALLOW needs all three authority layers to pass. It also runs the fixed order of fifteen steps with a trace, turns any panic into UNKNOWN, builds the clarification question and records the evidence behind the decision (the basis).

## Tasks and requirements

- TRU-01 – The seven-outcome type – tasks.csv says Done
- TRU-02 – Gate order T1 to T15 with evaluation trace – tasks.csv says Done
- TRU-09 – Decision determinism: the same snapshot, intent and policy give the same decision – tasks.csv says Done
- TRU-13 – Basis binding: the Decision's basis (policy rule versions, evidence snapshot, freshness) is built by ... – tasks.csv says Done
- PERD REQs in code: REQ-TRU-001, REQ-TRU-002, REQ-TRU-004, REQ-TRU-007, REQ-TRU-009, REQ-AMB-001, REQ-AMB-004, REQ-AMB-005, REQ-NFR-002.
- SoT: INV-06, INV-09, INV-12, INV-16, INV-21, INV-25.

## What is done

- `decision.go`, `outcome.go`: the seven outcomes and constructors for resolved and unresolved intents.
- `gate.go`, `evaluate.go`: steps T1 to T15, `Evaluate` and `EvaluateBound`, panic to UNKNOWN, trace entries.
- `basis.go`, `basis_builder.go`: the basis (pack version, policy versions, evidence snapshot, freshness) and a builder that is sealed before the Record.
- `clarify.go`, `bind.go`: the clarification question by attribute and the binding of an answer to a candidate set.
- `optiontext.go` (AMB-03): `MatchDescribed` finds the one offered candidate whose labels hold every word of a typed answer; filler words come from the pack; any unknown word, or two candidates, is no match.
- `policyset.go`, `reason.go`, `input.go`, `intent.go`: composite policy version, reason codes and intent admission.
- Tests include property tests, `ten02_test.go` and `proposer_swap_test.go`.

## What is not done

- No open item is recorded in this folder's source. tasks.csv shows TRU-01, TRU-02, TRU-09 and TRU-13 as Done.

## Blockers and constraints

- The import rules in `trust/doc.go`: Trust may import `platform/*`, `internal/contracts` and read-only `evidence`; it must never import `execution`, `outcome`, a model, a provider or an explanation package (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Trust is deterministic, uses no model and no float for anything it decides on, and reads time only through `platform/clock` (INV-21).
- `/services/core/trust/` is a protected path in `.github/CODEOWNERS`, and it is a Tier 1 path for review (AGENTS.md section 11), so a change needs SR READY, green CI and a Founder approval.
- INV-14 / AGENT-04: no industry or country term and no hard-coded pack identifier in core code. Policy, thresholds and routing are pack data (REQ-OPS-003, AGENT-16).
- A change that weakens an invariant or a threshold stops with a CONFLICT block (AGENTS.md section 2).

## What it needs

- Reason-code and decision contracts from `contracts/`; pack data for clarification templates.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/intake | supplies the step functions | [services/core/trust/intake/README.md](../intake/README.md) |
| trust/recorder | persists the decision | [services/core/trust/recorder/README.md](../recorder/README.md) |
| trust/grants | issues grants from an ALLOW | [services/core/trust/grants/README.md](../grants/README.md) |
| contracts | decision and clarification schemas | [contracts](../../../../contracts) |
| Trust root | parent | [services/core/trust/README.md](../README.md) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test -race ./trust/decide/` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database needed.

## Sources and gaps

- Read: Go file list, `gate.go`, `decision.go`, `evaluate.go` heads, test names. The package has no `doc.go`.
- Not recorded: the exact set of reason codes (see `reason.go`).
