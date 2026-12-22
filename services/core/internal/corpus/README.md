# services/core/internal/corpus

Date: 2026-12-06 · Status: test-only package (one `corpus.go` with the package comment, six test files)

## What this is for

Runs language-neutral corpora from `contracts/` against the core's own implementations. It exists so tests may read files, which the pure packages under test may not do. It is never imported by production code.

## Tasks and requirements

- OUT-01 – predicate language – Done (tasks.csv); no other task ID cited in the code.
- PERD: REQ-VER-002 (predicate corpus), REQ-RES-001 and REQ-RES-002 (reconciliation corpus).

## What is done

`predicate_corpus_test.go` (the Go evaluator accepts and rejects exactly what the Python reference does, same error codes), `eval_test.go` (SoT 15.3 and 43.7 golden examples), `generated_test.go` (generated well-typed predicates compile; mutated ones give the one expected error), `reconcile_test.go` (PERD 22.3, one case per rule, reading the pack's reconciliation rules), `freeze_test.go` (a grant cannot be built on a frozen target without `FreezeGate.Permit`), `load_test.go` (no test function found by grep; it appears to hold helpers).

## What is not done

Nothing stubbed that I found. 16 test functions in total (grep count, not a run).

## Blockers and constraints

May import the standard library and the packages under test. Must never be imported by production code. It reads pack files by relative path (`../../../../packs/...`), so the tests depend on the repository layout.

## What it needs

The shared corpora under `contracts/predicates/` and the pack's rule set.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `internal/predicate` | package under test | [predicate](../predicate/) |
| `trust/reconcile`, `execution` freeze gate | packages under test | [trust](../../trust/), [execution](../../execution/) |
| Shared corpus | contract files | [contracts](../../../../contracts/) |
| Python reference | `tools/packcheck` | [packcheck](../../../../tools/packcheck/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./internal/corpus/`.

## Sources and gaps

Read: `corpus.go`, test headers. `load_test.go` has no `Test` function and no leading comment; its role is inferred, not recorded.
