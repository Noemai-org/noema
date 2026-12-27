# services/core/internal/predicate

Date: 2026-12-06 · Status: built; no test files here (tested through `internal/corpus` and callers; `OneOf` has its own test here)

## What this is for

The outcome predicate language: a small, deterministic expression language over evidence fields (boolean logic, comparisons, `exists`, `count`, field access, time arithmetic). It has no loops, no calls except `exists`, `count` and `now`, no model, no I/O and no clock (the caller passes "now"). Outcome definitions, reconciliation rules and Action Graph pre- and postconditions use it. The grammar and shared corpus are in `contracts/predicates/`; the Python reference in `tools/packcheck` runs the same corpus.

## Tasks and requirements

- OUT-01 – Outcome Verifier: settle window, predicate language v1 – Done (tasks.csv)
- No task ID is cited in this folder's own code.
- PERD: REQ-VER-002, REQ-AG-001 (as cited), REQ-RES-001. SoT 43.7, SoT 15.3.

## What is done

`parse.go`, `check.go` (type check against a scope), `eval.go`, `value.go`, `errors.go` (a closed set of `Code` values shared with Python). Importers found: `orchestrator/portadapters/runnable`, `trust` writerule and `intakesources`.

## What is not done

The language has no unit tests in this folder; its behaviour is proven by `internal/corpus` (`TestPredicateCorpus`, `TestPredicateEvalGolden`, generated predicates). `outcome/predicate` is a separate package that binds predicates to outcomes.

## Blockers and constraints

May import the standard library minus I/O, clock and randomness. Must never import `trust`, `execution`, `outcome` or `record`, call a model, read the clock, or print.

## What it needs

Nothing outstanding.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `internal/corpus` | runs the shared corpus against it | [corpus](../corpus/) |
| `outcome/predicate`, `outcome/verifier` | bind and evaluate | [outcome](../../outcome/) |
| `tools/packcheck` | Python reference | [packcheck](../../../../tools/packcheck/) |
| Corpus | `contracts/predicates/` | [predicates](../../../../contracts/predicates/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./internal/corpus/ ./internal/predicate/`.

## Sources and gaps

Read: `errors.go` and `check.go` headers, import grep, corpus test names. Whether `outcome/verifier` imports it directly: not checked.
