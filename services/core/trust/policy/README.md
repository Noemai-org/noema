# services/core/trust/policy

Date: 2026-12-23 · Status: built: policy model, loader, evaluator

## What this is for

Policy decides what a given role may do on a given target and when. Here policy is data: each rule has a class, an effect and a condition in the SoT §43.7 expression language, type-checked when the document loads. The evaluator returns the winning rule's effect and every rule that matched, with default deny when nothing permits. It is the engine behind step T11 of the intake.

## Tasks and requirements

- TRU-03 – Policy model, loader, evaluator and precedence ladder – tasks.csv says Done
- TRU-08 – Policy publication does not void grants eagerly (Block D, D8 – tasks.csv says In progress (blocked: true)
- PERD REQs: REQ-TRU-004 (REQ-TRU-005 and REQ-OPS-003 belong to TRU-08). SoT: INV-03, INV-09, INV-16.

## What is done

- Loader (`load.go`), evaluator (`evaluate.go`), model (`policy.go`) and the document hash (`dochash.go`, used for the drift check in `intakeadapters`).
- A rule may carry `control_refs` (PCK-06). They are checked for form only (`platform/packdoc`), are not kept and change no decision. A reference is a tag, not a claim.
- A winning CONFIRM with no matching PERMIT is REJECT `NO_PERMITTING_RULE` (INV-03).
- A condition that cannot be evaluated is an error, never skipped (INV-16).
- Tests: `policy_test.go`, `dochash_test.go`.

## What is not done

- Publication transaction and the control plane belong to TRU-08 (tasks.csv: In progress, blocked true); the store is `trust/policystore`.
- The policy document store is not built (DEBT-23, per `policystore/doc.go`).

## Blockers and constraints

- The import rules in `trust/doc.go`: Trust may import `platform/*`, `internal/contracts` and read-only `evidence`; it must never import `execution`, `outcome`, a model, a provider or an explanation package (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Trust is deterministic, uses no model and no float for anything it decides on, and reads time only through `platform/clock` (INV-21).
- No thresholds, TTLs or margins as literals; it never reads the clock; it calls no model (`doc.go`).
- Protected path and Tier 1 as for Trust.

## What it needs

- Pack policy documents; the publication path (TRU-08).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/intakeadapters | wraps the engine for T11 | [services/core/trust/intakeadapters/README.md](../intakeadapters/README.md) |
| trust/policystore | stores published versions | [services/core/trust/policystore/README.md](../policystore/README.md) |
| trust/intake | T11 uses it | [services/core/trust/intake/README.md](../intake/README.md) |
| cmd/policypublish | publishes a document | [services/core/cmd/policypublish](../../cmd/policypublish) |
| internal/predicate | expression language | [services/core/internal/predicate](../../internal/predicate) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test -race ./trust/policy/` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database needed.

## Sources and gaps

- Read: `doc.go`, function lists, tests, importers.
- Not recorded: TRU-08 sub-slices and their merge state.
