# services/core/orchestrator/verdictlifecycle

Date: 2026-12-06 · Status: slice 1 built (table and tests); no caller yet

## What this is for

One table that says where an Outcome Verdict moves the investigation. It adds no new state: every state is one of `transitions.yaml`, every verdict one of the contract enum. It is a derived page, not a second state machine. It encodes the rule that only a verified outcome is success and UNKNOWN is never success.

## Tasks and requirements

- REC-14 – N10 causal record completeness – Unassessed per tasks.csv. REQ-AUD-001 (PERD v1.32). OD-P-157 is cited by the old README. SoT: INV-04, INV-07.

## What is done

- `table.go` and `table_test.go` (slice 1). `status/REC-14.md` records slice 1 as pushed.

## What is not done

- Slice 2 (the reconstruction shows pre and post state, delegation, policy rule and evidence snapshot together) is "not started" per `status/REC-14.md`.
- No non-test import outside this folder found; the write runner does not call it.

## Blockers and constraints

- No industry or country term in code in `services/core` (INV-14, AGENT-04). The four powers stay separate (BD-05, AGENT-22); `trust`, `execution` and `outcome` internals are not imported across (SoT section 51, `arch-lint.yml`). Tenant and principal come only from the authenticated session (INV-12). `.github/CODEOWNERS` has no line for this folder; a PR that also touches `contracts/`, `packs/` or `AGENTS.md` is Tier 1 (AGENTS.md section 11).
- OD-P items are NON-CANONICAL (AGENTS.md section 4); the table must not be cited as authority for a new state.

## What it needs

- Slice 2 and a caller; a decision adopting OD-P-157 (not recorded here).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| orchestrator | the package whose ports these adapters fill | [services/core/orchestrator](..) |
| transitions.yaml | the only states | [services/core/orchestrator/transitions.yaml](../transitions.yaml) |
| outcome | verdicts come from Outcome | [services/core/outcome](../../outcome) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test -count=1 ./orchestrator/verdictlifecycle/`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: old README, `table_test.go` size, `status/REC-14.md`.

## Earlier notes (kept from earlier sessions)

**What it does.** One table from an Outcome Verdict to the investigation lifecycle (REC-14, N10, OD-P-157). It adds no state: every state is a state of `transitions.yaml`, every verdict one of `enums.v1` `Verdict`. A derived page, not a state machine; the SoT's states stay the only ones.

**REQs.** REQ-AUD-001 (PERD v1.32). SoT: INV-04 (only a verified outcome is success), INV-07 (UNKNOWN is never success).

| Verdict | Arrives in | Moves to | Success |
|---|---|---|---|
| ACHIEVED | AWAITING_VERIFICATION (all verdicts) | EXPLAINING | yes |
| ACHIEVED | AWAITING_EXTERNAL_OUTCOME | COMPLETED | yes |
| PENDING_EXTERNAL | AWAITING_VERIFICATION | AWAITING_EXTERNAL_OUTCOME | no |
| NOT_ACHIEVED, PARTIALLY_ACHIEVED, COMPENSATED | AWAITING_VERIFICATION | RECOVERING | no |
| UNKNOWN | AWAITING_VERIFICATION | RECOVERING | no |
| UNKNOWN (deadline, no verdict) | AWAITING_EXTERNAL_OUTCOME | RECOVERING | no |

CONTRADICTORY is a fact status (`enums.v1` `FactStatus`), not a verdict: Trust never decides on it as success (T7 to T9). The reconstruction-level test of that side is slice 2.

**Tests.** `cd services/core && go test -count=1 ./orchestrator/verdictlifecycle`.
