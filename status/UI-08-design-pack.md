# UI-08, the console design pack (noema#2064): corrections audit (IO, co-author of this fix, A771)

Source order: design v3.2 was not attached where this session could read it (searched the repository, `docs` and the artifacts: not found), so the rules below are the ones the task text and `ui/design/CLAUDE.md` state. Where v3.2 would say more, that is NOT CHECKED and listed at the end.

## Session 2026-12-31 · UI-08 · audit at head `f2164a77f` (main merged in, no rebase)

| # | Correction asked | What the pack already satisfied (evidence) | What was missing, and the fix |
|---|---|---|---|
| 1 | Banned words | `E41` test over 247 pages and 6 copy files: none (the only hits are "worst case", the Exposure figure, and a code listing) | test added (red/green not needed: passes); "worst case" and code listings named as the exceptions |
| 2 | No SYNTHETIC / made-up on screens | `E40` test: none on a page or copy file; the two hits are code comments in `src/data` (fixtures keep their label) | test added |
| 3 | Nine stages | `STEP_NAMES` has 9 names (`src/parts/Steps.tsx`); the ten action pages are ten states, not stages | test added |
| 4 | Agents tabs, Publishers | `console-agents` has Workforce, Personal, Shared; `console-publishers`; no "Makers" | test added |
| 5 | Held-action screens | Hold list, detail, Override, Refuse, Re-check, Record, re-authentication all exist (13 pages) | **the reason box had no cap**: `maxlength="500"` on the Override, Refuse and Record reason boxes (500 is the Founder-approved O9 value, SYNTHETIC in tests) |
| 6 | Numbers | `E42` over every page, times of day and dates shown whole, element boundaries respected: none with five digits except the e-mail one-time code `mail-code` ("402 618") | the code is the one named exception; v3.2's number format NOT CHECKED. Amounts such as "240,000" are not runs under the shared rule (comma is no separator there) |
| 7 | Phone layouts | `npm run fit` in `ui-design` (phone, tablet, laptop, wide) | not re-run here (no browser run); CI runs it |
| 8 | Brand | every title ends "Decurrent"; every page draws the wordmark once per frame (sidebar and phone bar) | the old product name appears nowhere in `ui/design` (test, `E49`) |
| 9 | Reference packages | see the [OPEN] entry below | one entry, no dependency added |
| 10 | CI hygiene | `ui/.dockerignore` exists; `ui.yml` and `ui-console.yml` exclude `ui/design/` through `ui/(?!design/)`; `test_ci_capacity_gates.py` covers it; `changed_gate.py` needs no edit (the regex is its argument) | `npm test` added to the `ui-design` job (**touches `.github/`**) |
| 11 | Redesignability, E46 to E49 | tokens in `src/styles/tokens.css` and `tokens.ts` only; six copy files; `design/routes.json` registry | tests `E46` (no colour outside tokens), `E47` (one copy file per surface), `E48` (registry and pages agree), `E49` (Brand) |
| 12 | Brake bar "Settled (n held)" | the pack said "Settled, 1 held" in five places | **fixed** in `design/copy/console.json`, `src/shells/ConsoleShell.tsx` and the page, by `tools/copy.mjs` |

Tests: `ui/design/tools/design.test.mjs` (`npm test`, 13 tests, no dependency, `node --test`). Red seen: against the pack before the fix, `Settled (n held)` and the 500-character cap failed (red commit first).

## Hand mutants (each caught)
| Mutant | Caught by |
|---|---|
| a page says "queue" | E41 |
| a page shows SYNTHETIC | E40 |
| a page shows 12345 | E42 |
| a part holds `#ff0000` | E46 |
| the 500 cap removed from Override | held-action test |

## [OPEN] Reference packages of the console design (one entry, AGENT-14)
`ui/design` is a reference the product never imports and has its own `package.json`. It uses: `react`, `react-dom`, `react-router`, `vite`, `@vitejs/plugin-react`, `@types/react`, `@types/react-dom`, `typescript`, `@playwright/test` (the fit check), `pixelmatch` and `pngjs` (the person's own `compare`); and the fonts Special Gothic and Sometype Mono (with their licences in `public/fonts`). None is added by this change. The product console (`ui/`) must not take `react-router`, `vite`, `@vitejs/plugin-react`, `pixelmatch` or `pngjs` until this entry is decided (Architect order). Recommended: keep them in the reference only; approve the two font files for the product after the licence read.

## CI and docs-drift
`tests (2)` and `core` failed at the head; neither is in a path this PR touches (the PR touches `ui/design`, three workflows and one test). See the PR comment for the failing assertion read from the job log.

## Not checked
Design v3.2 itself (number formats, copy, section 3 wording), a browser run of `npm run fit`, and `docs-drift` against `docs` main after [docs#495](https://github.com/Noemai-org/docs/pull/495).

## Pre-work for the next agent
- Exact next step: SR reads `.github/workflows/ui-design.yml` (one added line, `npm test`).
- Do not touch: `design/pages/*.html` by hand without `tools/copy.mjs` for words.
