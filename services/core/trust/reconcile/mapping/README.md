# services/core/trust/reconcile/mapping

Date: 2026-12-06 · Status: built: versioned evidence mapping (pack data)

## What this is for

The reconciliation rule set speaks in its own words, for example an entity with enum fields. The Evidence layer stores the source system's own words. This package is the one place the two meet, through a versioned mapping that is pack data. It has two closed forms (a lookup, and one quantifier with a condition) and no expression language.

## Tasks and requirements

- ENV-04 – Normalised adapter payloads (PERD §34.4) with raw code and semantic status side by side – tasks.csv says In review (blocked: true)
- RES-04 – Reversal precedence: an observed reversal wins – tasks.csv says Backlog (blocked: true)
- PERD REQs in code: REQ-RES-001, REQ-CTX-001, REQ-RES-004. SoT: INV-19, INV-21; AGENT-16.

## What is done

- `Parse(data, ruleSet, sources, expected, limits, opts...)` in `mapping.go`; `ScopeFromDescriptors` (`scope.go`); lists and target versions (`lists.go`, `target_versions.go`).
- A boolean value form (`any_of`, `where`, `bool_value`) per the A826 step 1 commit message in `git log`.
- A comparison on that form (`same_as`: `where` and `fields`, each member with its kind `integer` or `string`), in `same_as.go` (A2313, OD-P-327). The field is set only when one element matches the field's own `where`, one other element matches the second `where`, and every named member is known and equal in both. Example: a compensation of the same amount and unit as its original. A smaller, larger, split or unknown one leaves the field unset.
- Tests: `mapping_test.go`, `boolean_test.go`, `same_as_test.go`, `lists_test.go`, `scope_test.go`, `target_versions_test.go`.

## What is not done

- Not recorded: whether further mapping forms are planned. The ENV-04 row is In review (blocked true) in tasks.csv.

## Blockers and constraints

- The import rules in `trust/doc.go`: Trust may import `platform/*`, `internal/contracts` and read-only `evidence`; it must never import `execution`, `outcome`, a model, a provider or an explanation package (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Trust is deterministic, uses no model and no float for anything it decides on, and reads time only through `platform/clock` (INV-21).
- Never hard-code the mapping's pack ID in core code: the guard `test_the_core_does_not_hard_code_the_ids` (AGENTS.md section 15).

## What it needs

- Pack mapping documents and a matching rule set.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/reconcile | parent; consumes the rows | [services/core/trust/reconcile/README.md](../README.md) |
| evidence | reads through the mapping | [services/core/evidence](../../../evidence) |
| orchestrator trust adapters | wire it | [services/core/orchestrator/portadapters/trust](../../../orchestrator/portadapters/trust) |
| packs | mapping data | [packs](../../../../../packs) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test -race ./trust/reconcile/mapping/` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). 

## Sources and gaps

- Read: `doc.go`, function list, tests, importers.
- Not recorded: the exact mapping file name (kept out of this README on purpose).
