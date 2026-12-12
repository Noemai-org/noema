# packs/fintech/benchmark_seeds

Date: 2026-12-06 · Status: empty placeholder folder (README only); the data it was meant for lives in `packs/fintech_v1.json`

## What this is for
This folder was created (T1 of DEC-2026-10-20) to hold a place for the fintech pack's seeds that the benchmark case generator would read, as a separate file. In practice the pack was written as one file, so this folder holds no data. Packs are data that the core loads and never imports as code (SoT 51). Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- PCK-01 – Fintech pack v1 rewritten to SoT 15.3 shapes against the CON-01 pack schema – Done (tasks.csv)
- Requirement IDs: REQ-CAP-001, REQ-AG-001, REQ-AG-002, REQ-NFR-005 (cited by the old README, which does not tie them to seeds specifically).
- The older README said PCK-01 "replaces" the single file; tasks.csv records PCK-01 as Done while the file is still in use (see Sources and gaps).

## What is done
- Nothing for this concern exists in [`../../fintech_v1.json`](../../fintech_v1.json): no seed data. No seed file exists anywhere in the pack, and no code or test names this folder.
- Checked by: none.

## What is not done
- No separate file exists here. The split into per-concern files that the old README promised has not happened; no task row in tasks.csv asks for it.

## Blockers and constraints
- Packs are data, loaded and never imported (SoT 51). `packs/` is a protected path: Founders review changes ([`.github/CODEOWNERS`](../../../.github/CODEOWNERS), AGENT-16).
- Any file added here and loaded by the core must be listed with its SHA-256 in [`../manifest.v3.json`](../manifest.v3.json); an unlisted file of a listed kind fails packcheck.
- No industry or country terms in core (INV-14): the core reads the pack by manifest, never by this folder's name.

## What it needs
- A decision (a change request, plan section 19) before anything is split out of `fintech_v1.json`. Until then, edit the single file.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| `fintech_v1.json` | Holds the real content | [`../../fintech_v1.json`](../../fintech_v1.json) |
| Pack manifest | Pins loaded files by SHA-256 | [`../manifest.v3.json`](../manifest.v3.json) |
| packcheck | Validates the pack | [`../../../tools/packcheck`](../../../tools/packcheck) |
| Pack loader | Consumer: no reader found: a search of `*.py`, `*.go`, `*.json` and `*.md` outside this folder finds no mention of `benchmark_seeds` | [`../../../services/core/platform/packload`](../../../services/core/platform/packload) |
| Packs overview | Parent notes | [`../../README.md`](../../README.md) |
| CI | `contracts` workflow runs `make contracts-validate` | [`../../../.github/workflows/contracts.yml`](../../../.github/workflows/contracts.yml) |

## How to run its tests
`make contracts-validate` (Makefile target; it runs `packs/tests`, `tools/packcheck` tests, `packcheck validate packs/fintech_v1.json` and `packcheck manifest packs/fintech/manifest.v3.json`). Shape tests alone: `python -m unittest discover -s packs/tests` (from [`../../README.md`](../../README.md)). Not run in this session.

## Sources and gaps
- Read: the old README, `packs/fintech_v1.json` (keys and ids), `packs/fintech/manifest.v3.json`, `Makefile`, `git log` for the folder, tasks.csv rows.
- tasks.csv says PCK-01 Done, yet this folder is empty and the single file remains: the plan row and the folder disagree on whether the rewrite split the pack.
- Not recorded: any owner or task for filling this folder.
