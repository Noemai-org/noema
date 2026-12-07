# tools

Date: 2026-12-06 · Status: container of tool folders, plus reference scripts for golden vectors and the Record chain

## What this is for

`tools/` holds repository tooling: CI checks, the architecture lint, the contract validator and code generator, the pack checker and the vendoring script. It also has a few loose reference scripts that compute the cross-language golden vectors and the Record hash chain independently of the Go and Python code. None of this is shipped in a service image. CI and `make` call it.

## Tasks and requirements

- CON-04 – Cross-language golden vectors (JCS, hashes, Record chain, signing) – tasks.csv says In progress. The loose scripts below are its Python and JavaScript references.
- CON-01 – Draft JSON Schemas with fixtures – tasks.csv says Done (the vectors feed `contracts/fixtures`).
- PLT-02 – CI pipeline (`lock_python.py` is cited for dependency pinning) – tasks.csv says Done
- Rulings cited in the scripts: A3 and noema#341 (role capabilities), A5, A13 (decision record signature), DEC-2026-10-27-actor-and-payload-hash, PERD v1.17 section 32.1, PERD section 21.3 and 27.2.
- PERD REQs: REQ-CAP-001, REQ-SEC-006 (`derive_role_capabilities.py`).

## What is done

Subfolders:

| Folder | What it is |
|---|---|
| [`ci/`](ci/README.md) | CI safeguard checks, tests and canaries |
| [`lint/`](lint/README.md) | Architecture lint with canaries |
| [`contracts/`](contracts/README.md) | Contract validator, drift guard and contract tests |
| [`codegen/`](codegen/README.md) | Generates Go, Pydantic and TypeScript types |
| [`packcheck/`](packcheck/README.md) | Pack checker |
| [`vendor/`](vendor/README.md) | Re-points vendored docs copies |

Loose scripts (standard library only, "a check, not production code"):

| Script | What it does |
|---|---|
| `check_vectors.py` | Re-computes every vector in `contracts/fixtures/golden_vectors.json`; exit 1 on a mismatch. Run by `make contracts-validate` through `tools/contracts/test_check_vectors_negatives.py` |
| `jcs_ref.py` | RFC 8785 (JCS) reference, integers only |
| `record_chain_ref.py`, `record_chain_ref_v3.py` | Reference Record hash chain; `--check` or `--write` regenerates the v2 or v3 chain vectors and fixtures |
| `decision_record_vector.py` | Independent signing vector for the Decision Record (`--write`, `--check`); uses a synthetic test key |
| `payload_hash_independent.js` | Independent Node implementation of `payload_hash`; run by hand, not in CI |
| `derive_role_capabilities.py` | Derives `packs/fintech/role_capabilities.json` from the pack (`--check`, `--write`); tested in `packs/tests/test_role_capabilities.py` |
| `lock_python.py` | Regenerates hash-pinned lock files of a Python service (`python3 -I tools/lock_python.py services/model`); needs network (PyPI) |

## What is not done

- `payload_hash_independent.js` is run by hand only (its own header says "not run in CI").
- No test or workflow refers to `lock_python.py`, `record_chain_ref.py` or `decision_record_vector.py` by name that I found; Go tests cite the vectors they write.

## Blockers and constraints

- `/tools/ci/`, `/tools/lint/` and `/tools/contracts/` are protected paths in `.github/CODEOWNERS` (both founders). Other folders under `tools/` are not listed, and a change under `tools/` is still treated as code, not docs (`tools/ci/docs_only.py`).
- Generated golden vectors are rewritten only by their scripts, never by hand.
- A new tool or dependency needs an [OPEN] entry (AGENT-14). Test keys are synthetic (AGENT-25).

## What it needs

Python 3.13 for the scripts; Node for `payload_hash_independent.js`; the Go toolchain for `lint` and `codegen`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `contracts/` | Fixtures and golden vectors these scripts write or check | [contracts](../contracts) |
| `packs/` | Pack data and `role_capabilities.json` | [packs](../packs) |
| `services/core/record/chain` | Go side of the Record chain vectors | [chain](../services/core/record/chain) |
| `Makefile` | Entry points (`arch-lint`, `contracts-validate`, `codegen`) | [Makefile](../Makefile) |
| Workflows | `safeguards`, `arch-lint`, `contracts`, `docs-drift` | [workflows](../.github/workflows) |
| CODEOWNERS | Protected paths | [CODEOWNERS](../.github/CODEOWNERS) |

## How to run its tests

The loose scripts are exercised by `make contracts-validate`. Direct commands from their headers:

```
python3 -I tools/check_vectors.py
python3 -I tools/record_chain_ref_v3.py --check
python3 tools/derive_role_capabilities.py --check
```

I did not run them. Each subfolder README names its own tests.

## Sources and gaps

Read: the header of each loose script, `Makefile`, `.github/CODEOWNERS`, tasks.csv. Gap: which task owns `lock_python.py` and `record_chain_ref.py` is not recorded. `status/CON-04.md` was only named, not read.
