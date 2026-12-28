# services/core/internal/vectors

Date: 2026-12-06 · Status: test-only package (two test files, no non-test Go file)

## What this is for

Runs the cross-language golden vectors (`contracts/fixtures/golden_vectors.json`) through the Go implementations, so Go and Python must agree byte for byte on canonical JSON, hashes, idempotency keys and grant signatures. It is test-only because the pure packages under test may not read files.

## Tasks and requirements

- CON-04 – Cross-language golden vectors: JCS canonicalisation, intent_hash, plan hash, evidence_set_hash... – In progress (tasks.csv)
- CON-01 – draft JSON Schemas with fixtures – Done
- PERD: REQ-API-001, REQ-EXE-002, REQ-TRU-008, REQ-PLN-002. SoT: INV-17, INV-18, INV-21.

## What is done

`vectors_test.go`: `TestJCSVectors`, `TestIdempotencyKeyVectors`, `TestGrantSigningVector`, `TestFloatsAndHugeIntegersAreRefused`. `families_test.go`: intent hash, plan hash, binding hash, schema-valid intent and plan vector families, and `TestEveryVectorFamilyHasAGoTest`, which fails if a family in the vector file has no Go test.

## What is not done

CON-04 is In progress in tasks.csv; which families are still missing is not recorded here. The tests read the pack file by relative path.

## Blockers and constraints

Must never be imported by production code. Vectors are shared with Python; changing a vector needs a decision record (AGENT-15).

## What it needs

The vector file and the pack file at the relative paths used (`../../../../contracts/fixtures/`, `../../../../packs/`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/crypto` | implementation under test | [crypto](../../platform/crypto/) |
| `execution/planner`, `execution/registry`, `trust/confirm` | other packages the families call | [execution](../../execution/), [trust](../../trust/) |
| Vector file | shared with Python | [fixtures](../../../../contracts/fixtures/) |
| Python checker | `tools/check_vectors.py` | [tools](../../../../tools/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./internal/vectors/`.

## Sources and gaps

Read: test headers and function names. Not run: tests. The old tree had no README here.
