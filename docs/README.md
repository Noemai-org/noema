# docs

Date: 2026-12-06 · Status: as-built notes and working drafts for this repository (Markdown only; no code)

## What this is for
This folder holds notes about what was built in the `noema` repository, plus a few reviewed audit notes and working drafts. It is not where requirements are defined: the SoT, the PERD and the plan in the separate `docs` repository, and `contracts/`, define those. If a note here disagrees with them, they win (AGENTS section 2). Session notes are not kept here: they live in `status/<task-id>.md` (DEC-2026-10-26-session-notes-in-status). Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- AGENTS section 9 asks for `architecture.md`, `db_schema.md` and `api_reference.md` here. No task ID is tied to the folder as a whole; each sub-folder names its own.
- TST-04 – Audit of the test suite – Done (tasks.csv): `audits/`
- AGT-01 – Task-card and PR templates – In progress, blocked true (tasks.csv): `templates/`
- VOI-01, VOI-05, VOI-08, VOI-16 – In progress (tasks.csv): `voice/`
- No task ID found in tasks.csv, status/ or the code for `security/` and `decision-record-signing.md` beyond the rulings they cite.

## What is done
- [`architecture.md`](architecture.md): the as-built module map (dated 2026-11-03, scope: the first end-to-end case); [`decision-record-signing.md`](decision-record-signing.md): the bytes a Decision Record v2 signs, with a test vector (updated 6 Nov 2026).
- Sub-folders: [`audits/`](audits/README.md), [`security/`](security/README.md), [`templates/`](templates/README.md), [`voice/`](voice/README.md).

## What is not done
- `db_schema.md` and `api_reference.md` do not exist. They are meant to be generated; the tables are listed in [`../services/core/migrations/README.md`](../services/core/migrations/README.md).
- `architecture.md` says its scope is the first end-to-end case and dates from 2026-11-03; later modules are not mapped there.

## Blockers and constraints
- These files describe what was built; they define nothing (AGENTS section 9). Update them in the same PR as the code they describe.
- `AGENTS.md`, `CLAUDE.md` and `docs/decisions/` are Tier 1 paths. [`.github/CODEOWNERS`](../.github/CODEOWNERS) has no `/docs/` line (a search found none).

## What it needs
- A generator for `db_schema.md` and `api_reference.md`, if wanted; no task is recorded for it.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Contracts | Source for any API reference | [`../contracts/`](../contracts/README.md) |
| Packs | Pack data described in notes | [`../packs/`](../packs/README.md) |
| Status notes | Session notes live here | [`../status/`](../status) |
| Migrations | Table list | [`../services/core/migrations/README.md`](../services/core/migrations/README.md) |
| CI | A docs-only change skips heavy jobs | [`../tools/ci/docs_only.py`](../tools/ci/docs_only.py) |

## How to run its tests
No test command found for this folder. One contract test reads the signing note's vector ([`../tools/contracts/test_decision_record_v2.py`](../tools/contracts/test_decision_record_v2.py), run by `make contracts-validate`).

## Sources and gaps
- Read: the old README, the folder listing, the first lines of each note, tasks.csv, `git log`.
- Not read in full: the voice drafts, the security audits and `architecture.md` past the first section.
