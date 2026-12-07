# packs/tests

Date: 2026-12-06 · Status: nine Python test files for the pack data (no production code)

## What this is for
These tests check that the pack files have the right shape and agree with each other and with their documentation: the fintech pack, the manifest schema, the capability input schemas, the role map, the explanation advice member and the en-NG templates. They run with the Python standard library test runner. Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- PCK-01, PCK-02, PCK-03, PCK-04 – Done (tasks.csv)
- AMB-04 – SLOT question template (cited in git log), tasks.csv titles it differently; RES-03 – Resend advice – Backlog (tasks.csv; `test_explanation_advice.py`)
- No single task ID owns the folder. Test files name REQ, INV or ruling IDs in their docstrings.

## What is done
- `test_pack_shapes.py`, `test_manifest_schema.py`, `test_input_schemas.py`, `test_role_capabilities.py`, `test_roles_a1.py`, `test_taxonomy_coverage.py`, `test_templates_en_ng.py`, `test_explanation_advice.py`, `test_mock_case_shape.py`.
- Some tests read README files: `test_pack_shapes.py` reads [`../README.md`](../README.md) for fixed phrases, and `test_taxonomy_coverage.py` reads `contracts/schemas/README.md`. Do not reword those files without running the tests.

## What is not done
- Not established; no TODO list was read.

## Blockers and constraints
- No new test library (AGENT-14). A test is never weakened to go green (AGENTS section 8). Protected path: `/packs/` in [`.github/CODEOWNERS`](../../.github/CODEOWNERS).

## What it needs
- Nothing outstanding recorded.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Fintech pack | Main subject | [`../fintech_v1.json`](../fintech_v1.json) |
| Conformance packs | Shape tests | [`../conformance/`](../conformance/README.md) |
| Input schemas | Checked by test_input_schemas | [`../schemas/`](../schemas/README.md) |
| Pack folder notes | Read by two tests | [`../README.md`](../README.md) |
| packcheck | Companion tests | [`../../tools/packcheck`](../../tools/packcheck) |
| CI | `contracts` workflow | [`../../.github/workflows/contracts.yml`](../../.github/workflows/contracts.yml) |

## How to run its tests
`python -m unittest discover -s packs/tests` (from [`../README.md`](../README.md)); `make contracts-validate` runs it with a pinned virtual environment. Not run in this session.

## Sources and gaps
- Read: the folder listing, selected test headers, `Makefile`, `packs/README.md`.
- Not read: every test body.
