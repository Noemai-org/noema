# tools/vendor

Date: 2026-12-06 · Status: built and in CI; keeps vendored copies of docs files in step with their originals

## What this is for

The `noema` repository keeps copies of a few files whose originals live in the `Noemai-org/docs` repository, so CI can use them without cross-repository access. Each copy starts with a header naming the docs commit it was taken from. This folder holds the script that re-points all copies from one clean docs checkout, and a daily check that notices when they drift. Anyone who changes vendored text in docs must also re-point here (REQ-OPS-005).

## Tasks and requirements

- GOV-22 – Branch protection and the docs drift guard live under this task in the code header – tasks.csv says In progress, blocked. The code header names GOV-22 for the re-point script.
- GOV-34 – D3 plan v1.35 change request (a commit on this folder reads the PERD pointer when docs marks it "Last version in force") – tasks.csv says Unassessed
- PERD REQ-OPS-005. OD-P-68 (opening the re-point pull request automatically, a proposal).

## What is done

- `repoint_docs.py` rewrites each of the five copies from a clean docs checkout, header and body: `AGENTS.md`, `CLAUDE.md`, `contracts/state-registry.md`, `contracts/perd-32-2-event-types.md`, `services/core/orchestrator/perd-28-2-state-machine.md`.
  - `--docs <checkout>`: re-point.
  - `--check`: report differences, change nothing.
  - `--check --ignore-commit`: a copy that differs only in the docs commit named in its header is not a difference (the drift guard uses this).
  - The current PERD file is resolved from the docs checkout's `docs/poc/perd/README.md`, so a version bump needs no script change.
- `require_docs_token.py` fails with one clear line when `DOCS_READ_TOKEN` is missing.
- Tests: `test_repoint_docs.py`, `test_repoint_bodies.py`, `test_drift_guard.py`, `test_require_docs_token.py`.
- The daily `docs-drift` workflow runs the check against docs `main` with a read-only token.

## What is not done

- OD-P-68: opening the re-point pull request automatically is a proposal, not built.
- `require_docs_token.py` prints "See docs/vendors/README.md". That file does not exist in this repository (no `docs/vendors/` folder). Not recorded where it lives.

## Blockers and constraints

- Never hand-edit a vendored copy; run the script. The docs original wins (AGENTS.md, copies section).
- The script reads docs only; the docs checkout must be clean.
- A docs change touching vendored text needs the matching re-point in the same change set (REQ-OPS-005).
- `.github/workflows/docs-drift.yml` is under `.github/`, a protected path (both founders).
- `tools/vendor` is not in CODEOWNERS by itself.

## What it needs

- A `DOCS_READ_TOKEN` secret (read-only) in CI.
- A clean docs checkout at the commit to point at.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `docs` repository | Source of the originals | [Noemai-org/docs](https://github.com/Noemai-org/docs) |
| `AGENTS.md`, `CLAUDE.md` | Vendored copies | [AGENTS.md](../../AGENTS.md) |
| `contracts/state-registry.md` | Vendored copy; used by the enum drift guard | [state-registry.md](../../contracts/state-registry.md) |
| `contracts/perd-32-2-event-types.md` | Vendored copy | [perd-32-2-event-types.md](../../contracts/perd-32-2-event-types.md) |
| `services/core/orchestrator` | Holds the state machine copy | [perd-28-2-state-machine.md](../../services/core/orchestrator/perd-28-2-state-machine.md) |
| `docs-drift.yml` | Daily check | [docs-drift.yml](../../.github/workflows/docs-drift.yml) |
| `safeguards.yml` | Runs the tests here | [safeguards.yml](../../.github/workflows/safeguards.yml) |

## How to run its tests

`python3 -I -m unittest discover -s tools/vendor -p 'test_*.py'` (from `safeguards.yml`). I did not run it.

## Sources and gaps

Read: the old README, `repoint_docs.py` header, `.github/workflows/docs-drift.yml`, `safeguards.yml`, tasks.csv. Gap: tasks.csv says GOV-22 is about branch protection, so the link to this folder is from the code header only; whether a separate task owns the drift guard is not recorded.
