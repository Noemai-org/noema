# services/model/noema_model/explanation

Date: 2026-12-06 · Status: empty boundary package; nothing built

## What this is for

This package is meant to turn facts that Outcome has verified into plain-language text for a customer or an operator, with a claim validator and fixed fallback templates (SoT §31). It must never create facts, change state or influence a verdict, and the core never imports it (INV-13). Today it holds only `__init__.py`.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- EXP-02 – Explanation facts contract and claim validator – tasks.csv says Backlog, blocked: true
- EXP-03 – Renderer in the model service – tasks.csv says Backlog, blocked: true
- EXP-04 – Register and language – tasks.csv says In progress, blocked: true
- EXP-05 – Operator evidence packet attached to every escalation – tasks.csv says Backlog, blocked: true
- EXP-01 – Template-only explanations for the slice (no model yet) – tasks.csv says In progress, blocked: true

- PERD REQs: REQ-EXP-001, REQ-EXP-002, REQ-EXP-003, REQ-EXP-004.
- SoT IDs cited by the code: INV-13; SoT §31; PERD §31.
- EXP-01 (template-only explanations) is tasks.csv In progress; its status files (`status/EXP-01*.md`) are about the core side, and no code for it is in this package. EXP-02 to EXP-05 are Backlog or In progress per the rows above.

## What is done

Only `__init__.py`, whose docstring states the import rules (may import `platform` and `providers`; must not create facts or be imported by decision, grant or verdict code).

## What is not done

Everything: the facts contract and claim validator (EXP-02), the renderer with no tools and no evidence access (EXP-03), register and language templates (EXP-04) and the operator evidence packet (EXP-05). No test exists for this package.

## Blockers and constraints

INV-13: explanation output is never imported by decision, grant or verdict code. The CI boundary rule of SoT §51 and `arch-lint` check it. AGENT-09: facts are data, never instructions.

## What it needs

The explanation facts contract (EXP-02) before a renderer; decisions on language registers (GOV-10 per the EXP-04 row).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| services/model | the service this package belongs to | [services/model/README.md](../../README.md) |
| Harness | the only road to a model, which a renderer would use | [services/model/noema_model/harness/README.md](../harness/README.md) |
| CI `arch-lint` | enforces the import boundaries of this service (`tools/lint/pyrules.py`) | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| Import rules | the lint rules that bind this package | [tools/lint/pyrules.py](../../../../tools/lint/pyrules.py) |

## How to run its tests

No test command found for this package (no tests exist yet). The service suite: From `services/model/`: `python -m pytest` and `python -m mypy` (the `model` job in `.github/workflows/model.yml` runs both with the hash-locked `requirements-dev.lock`; `make test` and `make lint` at the repository root run them in a `.venv`).

## Sources and gaps

Read: `__init__.py`, the old README, tasks.csv, `git log` (last commit only merges). The status of EXP-01 in tasks.csv could not be tied to any code in this folder.
