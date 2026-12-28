# services/core/trust/reconcile

Date: 2026-12-06 · Status: built: pure reconciliation and freeze rows; mapping in a subfolder

## What this is for

Reconciliation answers one question: given a sealed set of evidence, what is the state of this transaction? It is a pure function of the evidence, a versioned rule set from the pack and the clock. Incompatible facts are never averaged; a contradiction is a classification of its own and freezes the target for most capabilities. The Trust intake (T10), the Evidence layer and the grant issuer use it.

A required fact whose own status is CONTRADICTORY stops a settled answer, whatever the KNOWN facts beside it say (A1974, `contradicted.go`): the answer is the fallback, INSUFFICIENT_EVIDENCE, and it cites that fact. It does not freeze the target, because one fact names no pair. An answer that already says the state is open stays as it is.

## Tasks and requirements

- RES-01 – Reconciliation engine (pure function) with rules R1 and R2 from pack data – tasks.csv says Done
- RES-02 – Rules R3 to R7 from pack data – tasks.csv says Backlog
- RES-04 – Reversal precedence: an observed reversal wins – tasks.csv says Backlog (blocked: true)
- RES-05 – Reconciliation applies convergence windows: inside the window WAIT with a watch and a time limit – tasks.csv says Backlog (blocked: true)
- PERD REQs in code: REQ-RES-001, REQ-RES-002, REQ-RES-005, REQ-CTX-005, REQ-STM-002. SoT §14.
- Subfolder: `mapping`.

## What is done

- `Reconcile(ruleSet, evidence, now)` in `reconcile.go`; `ParseRuleSet` in `ruleset.go`.
- `FreezeGate`, `Permission` and `PermitTarget` (`freeze.go`): a grant needs a Permission, so a frozen target cannot get a grant for a capability the pack does not allow under a freeze. `WriteFreeze` derives the freeze of a target: a confirmed compensation freezes it and allows no capability, whatever the pack lists (A1965).
- Freeze rows and lifts (`freeze_row.go`): `NewFreezeSet`, `NewReversalFreeze`, `NewFreezeCleared`, `EffectiveFrozen`, `ReadFreeze`.
- Pending values that may still end (`pending.go`, RES-05): a `pending_markers` entry of the pack may carry `wait_seconds`. When no rule speaks, nothing disagrees, every required item answered and an item shows the marked value, the result waits until the item's effective time plus those seconds, through the same `Wait`. Example: a value dated 09:00 with 600 seconds waits until 09:10:00, and from 09:10:00 the answer is the fallback with no wait. With no `wait_seconds`, or 0, nothing waits. The value of an UNKNOWN item is in `Evidence.Shown`, which no rule reads.
- Tests: permutation, window, freeze row, enum and permit-caller tests.

## What is not done

- tasks.csv lists RES-02, RES-04 and RES-05 as Backlog while the code and `status/RES-02.md`, `RES-04*.md`, `RES-05.md` exist; tasks.csv lags, or the tasks are partly done. The source does not settle it.

## Blockers and constraints

- The import rules in `trust/doc.go`: Trust may import `platform/*`, `internal/contracts` and read-only `evidence`; it must never import `execution`, `outcome`, a model, a provider or an explanation package (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Trust is deterministic, uses no model and no float for anything it decides on, and reads time only through `platform/clock` (INV-21).
- INV-19: an absence is not a negative fact. Protected path and Tier 1 as for Trust.

## What it needs

- Pack rule sets and mappings; the Evidence layer's sealed snapshot.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| reconcile/mapping | turns stored payloads into rule vocabulary | [services/core/trust/reconcile/mapping/README.md](mapping/README.md) |
| trust/intake | T10 calls it through a port | [services/core/trust/intake/README.md](../intake/README.md) |
| trust/grants | needs a Permission | [services/core/trust/grants/README.md](../grants/README.md) |
| evidence | evidence-side use (reconciler) | [services/core/evidence](../../evidence) |
| packs | rule sets | [packs](../../../../packs) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test -race ./trust/reconcile/...` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database needed for the pure function.

## Sources and gaps

- Read: file list, `reconcile.go`, `freeze.go`, tests, importers.
- Contradiction: tasks.csv statuses for RES-02, RES-04, RES-05 vs the existing code and status files.
