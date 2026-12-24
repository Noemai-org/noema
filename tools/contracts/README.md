# tools/contracts

Date: 2026-12-06 · Status: built and in CI; validator, drift guard and contract tests for `contracts/`

## What this is for

This folder checks that the contracts in [`contracts/`](../../contracts) are well formed and stay in step with each other. `validate.py` loads every JSON Schema and every valid and invalid fixture and checks them. `drift.py` checks that the enum lists in the schemas match the vendored state registry. About 44 test files pin specific contract rules (for example the public-API digit rule, golden vectors, reconstruction and Record event versions). CI runs all of it through `make contracts-validate`.

## Tasks and requirements

- CON-01 – Draft JSON Schemas for every object, each with positive and negative fixtures – tasks.csv says Done (the validator's header cites CON-01)
- CON-04 – Cross-language golden vectors – tasks.csv says In progress (tests here check the vectors: `test_check_vectors_negatives.py`, `test_schema_valid_hash_vectors.py`)
- CON-05 – Money rules (the validator checks money fields are integers, M4) – tasks.csv says In review
- CON-06 – Distinct enum types per field – tasks.csv says Done
- CON-07 – Public API response and SSE payload contracts (`test_public_api.py`, `test_conversation_response.py`) – tasks.csv says In progress, blocked
- CON-10 – Contracts part 1 (enums.v2, record-event.v4, decision-record.v3, errors.v4, capability-descriptor.v3 and others) – tasks.csv says Unassessed. The git log of this folder shows CON-10 commits, so the code is ahead of the plan row.
- Rulings cited in the code: A138, A154, A184, A194, A231, A258, A275, A308, A317 to A328 (the digit rule), A814 (SlotName length), A816.
- PERD REQs: REQ-SEC-003, REQ-API-001. SoT: section 43.

## What is done

- `validate.py`: checks every schema is valid JSON Schema 2020-12, its `$id` matches its file name, every `$ref` resolves, every object states `additionalProperties`; money fields are integers with the M3 bounds; every document in `contracts/fixtures/valid/<schema>/` is accepted and every one in `invalid/` is rejected for the reason in `expectations.json`; every schema has a row in `contracts/INVENTORY.md`; the enum drift guard runs. It also has `--pack FILE` and `--instance NAME FILE`.
- Documents are read strictly: NaN, Infinity and duplicate keys are errors; a number written with a decimal point is never an integer (M4).
- `drift.py`: `enums.v1.json` against `contracts/state-registry.md`, and `money.v1.json` against `currencies.json`; it also reads `perd-32-2-event-types.md`.
- `legacy_versions.py` (NEU-06, 17 Dec 2026): checks `contracts/legacy-versions.json`, the marker that makes every superseded schema version legacy ("no new schema, record or code may depend on it", A1383) without changing a schema file; `test_legacy_versions.py` tests it on seeded defects and on the committed tree. The note is `contracts/LEGACY.md`.
- `digit_run.py`: the one definition of the digit-run pattern used by every public free-text member (the schemas hold its output; a test recomputes it).
- `pyproject.toml` and `requirements.lock`: the single dependency, `jsonschema==4.26.0`, hash-pinned.
- Tests: 44 `test_*.py` files (for example `test_drift.py`, `test_public_api.py`, `test_record_event_v3.py`, `test_reconstruction_golden.py`, `test_benchmark_v3.py`).

## What is not done

- tasks.csv says CON-04 is In progress; the Go and Python vector checks live elsewhere (`services/core`, `services/model`), and this folder only holds the Python reference check tests. Whether the task is complete is not recorded in a file I read.
- No TODO found in `validate.py` or `drift.py`.

## Blockers and constraints

- `/tools/contracts/` and `/contracts/` are protected paths in `.github/CODEOWNERS`: both founders review. Contract changes need a version bump, a migration note and regenerated models (AGENT-15).
- `test_intent_object_v3.py` pins the hash of `common.v1.json`; a deliberate edit to that file must move the pin in the same change (see comments there, A814).
- Schema fixtures are synthetic (AGENT-25).
- The benchmark contracts are excluded from generated core code (INV-22), but their tests live here.

## What it needs

- The `.venv-contracts` environment (`make contracts-validate` builds it from `requirements.lock`).
- The schemas, fixtures and inventory in `contracts/`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `contracts/` | The thing validated | [contracts](../../contracts) |
| `tools/codegen` | Generates types from the same schemas; `shape_refusals.py` is checked by `test_shape_refusals.py` here | [README](../codegen/README.md) |
| `tools/packcheck` | Runs in the same environment | [README](../packcheck/README.md) |
| Reference scripts in `tools/` | Make golden vectors and the Record chain | [README](../README.md) |
| `packs/` | Pack validation uses `pack` schemas | [packs](../../packs) |
| `Makefile` | `make contracts-validate` | [Makefile](../../Makefile) |
| `contracts.yml` | CI workflow | [contracts.yml](../../.github/workflows/contracts.yml) |
| CODEOWNERS | Protection | [CODEOWNERS](../../.github/CODEOWNERS) |

## How to run its tests

`make contracts-validate` (what `contracts.yml` runs). Its steps for this folder are:

```
.venv-contracts/bin/python tools/contracts/validate.py
.venv-contracts/bin/python -m unittest discover -s tools/contracts -p 'test_*.py'
```

I did not run them.

## Sources and gaps

Read: headers of `validate.py`, `drift.py`, `digit_run.py`, `pyproject.toml`, the `Makefile`, `contracts.yml`, `.github/CODEOWNERS`, the git log, tasks.csv rows. The 44 test files were listed, not read. This folder had no README before.
