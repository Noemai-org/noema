# Status · GOV-38 · IO's as-built rows: `docs/api_reference.md` (A2227 (4))

Task: GOV-38 (README and index refresh; the as-built rows are IO's own PRs by A2227 (4)). REQ-OPS-004, REQ-API-001. Owner: IO. The file describes what is on `main` (`979438bbe`); it defines no contract (AGENTS §9).

# Session 2026-12-29 · GOV-38 · api_reference.md (IO, sub-agent)

## Audit (AGENTS §3a)

| Item | What `main` has | What this PR adds |
|---|---|---|
| `docs/api_reference.md` ("generated from `/contracts`", AGENTS §9) | none; no generator in `tools/` | the file: 96 contracts, 166 schema files, versions and the title of the newest |
| a generator | none; a new tool needs approval (AGENT-14) | none; the file says how it was made |

## Session summary
- What changed: `docs/api_reference.md` and this file.
- Why: A2227 (4); AGENTS §9 lists the file among the as-built documents that "the first PR that changes the code a file describes creates".
- It lists contract names, versions and titles only. The requirement and SoT IDs of each contract stay in `contracts/INVENTORY.md`, which already carries them; this file does not copy them.
- Tests added: none (documentation). Debt: none. Conflicts raised: none.

## Attack
- Invented content: every cell is a file name or a schema's own `title` member, read by a script; no description is written by hand.
- Counts: `contracts/schemas/` holds 166 `*.v<N>.json` files (the folder's README is the only other file); the table has 96 rows and the version lists add up to 166.
- Drift: an older version stays listed (a published version is never edited, AGENT-15); a contract added by an open PR is not listed until it merges.
- Overlap (§3b): the file lists of the 57 open PRs were read on 29 Dec 2026: none lists `docs/api_reference.md`. Cut from `origin/main`.

## Pre-work for the next agent
- Exact next step: the PR that adds a contract version adds its row.
- Do not touch: another open PR's contract rows.
