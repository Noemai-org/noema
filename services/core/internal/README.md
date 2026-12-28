# services/core/internal

Date: 2026-12-06 · Status: container folder of 8 Go packages that only the core module may import

## What this is for

Go's `internal/` rule means these packages cannot be imported from outside `services/core`. They hold the generated contract types, the predicate language, and test-only support code (a throwaway Postgres, signing fixtures, shared-corpus runners). Four of the seven are used only by tests.

## Tasks and requirements

- CON-03 – Codegen to Go and Pydantic – Done (tasks.csv); CON-01 – draft JSON Schemas – Done; CON-04 – cross-language golden vectors – In progress; CON-10 – contracts part 1 – Unassessed.
- REC-08 – authenticated Record writers – Done (signers in `recordsig`); OUT-01 – Outcome Verifier with predicate language – Done.
- PERD REQs per child. SoT: INV-14, INV-21.

## What is done

| Package | Purpose | Used by | Link |
|---|---|---|---|
| contracts | Generated Go types of `/contracts` (86 `_gen.go` files) and `ParseIntentRef` | all core packages | [contracts](contracts/) |
| predicate | The outcome predicate language (parser, checker, evaluator) | `orchestrator/portadapters`, outcome side | [predicate](predicate/) |
| corpus | Test-only runner of shared predicate and reconciliation corpora | tests only | [corpus](corpus/) |
| vectors | Test-only runner of the cross-language golden vectors | tests only | [vectors](vectors/) |
| testpg | Test-only throwaway PostgreSQL and test logins | 117 test files | [testpg](testpg/) |
| recordsig | Test-only synthetic Record signers | 43 files | [recordsig](recordsig/) |
| packpin | Test-only: the mapping identity a pack's manifest expects | tests only | [packpin](packpin/) |
| sigfixture | Test-only signed receipt fixtures | 6 files | [sigfixture](sigfixture/) |

## What is not done

See each child. Notably `contracts` does not yet cover benchmark, oracle or fault-plan contracts.

## Blockers and constraints

- Generated files are never hand-edited; `make codegen` regenerates and `make codegen-check` fails on a diff (AGENTS section 11).
- Test-only packages must never be imported by production code (stated in each package comment; `recordsig/boundary_test.go` enforces it for `recordsig` and `sigfixture`'s test aids; I did not find a check for the other test-only packages).
- `contracts` is a Tier 1 path in spirit (contracts changes follow AGENT-15: version bump, migration note, regenerated types).

## What it needs

Regeneration after any contract change; PostgreSQL binaries or `NOEMA_TEST_DATABASE_URL` for tests that use `testpg`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `contracts/` | source of the generated types | [contracts](../../../contracts/) |
| `tools/codegen` | the generator | [codegen](../../../tools/codegen/) |
| `platform/` | shared helpers also under the core | [platform](../platform/) |
| `packs/` | corpus tests read the pack files | [packs](../../../packs/) |
| CI | `core` workflow; codegen drift check in the contracts workflow | [core.yml](../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./internal/...`.

## Sources and gaps

Read: each child's headers and file lists, import counts by grep. Counts of importing files were taken once by grep and not re-checked.
