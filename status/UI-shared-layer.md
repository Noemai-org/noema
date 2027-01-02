# Session 2026-12-31 · UI-shared-layer (IO)

## Session summary
- What changed: `ui/shared/` (path stated in the PR body): the tokens file, the parts, the copy mechanism with five copy files, the screen registry with two sample screens, the page frame with the Brand part and the brake bar, and `test/shared-layer.test.mjs`. `ui/package.json` builds it (`tsc -p shared/tsconfig.json`). No dependency, no `.github/` file and no `tools/ci/` file is touched, so this is Tier 2.
- Why: design v3.3 section 11 and 11A: the console owner lands the shared layer first so HO (the principal's pages), DEV and WEB use one set.
- Tests (REQ-UI-003; E34, E40 to E42, E46 to E49): 15 tests in `test/shared-layer.test.mjs`; the whole `ui/` node suite is 691 pass. Honest note: the layer and its tests were written together, so there is no separate red commit; red was shown by six hand mutants run against the finished layer (below).
- Regression cases: none (new code). Debt: none. Conflicts raised: the one in the table below (tokens).

## Audit: what main had, what the pack has, what this adds
| Item | `main` | `ui/design` pack (noema#2064) | Here |
|---|---|---|---|
| Tokens file | `ui/src/tokens.css` (the overlay's `--noema-*` names, one palette; left alone) | `src/styles/tokens.css` + `tokens.ts`: ink, white, mist, rust, clay, Special Gothic | `ui/shared/src/tokens.css` + `tokens.ts`. **Conflict, decided by the order of the task (the unified spec wins):** values are the spec's section 3 (alabaster, pearl, chalk, stone, faded, ink, black; the semantic colours; Geist). Where the pack names the same thing the name is the pack's (ink, black, white, stone, faded, green, amber, red and their tints). The pack's rust, clay, panel, mist and wash have no equal in the spec (it has no brand accent) and are not carried. |
| Brake bar words | none shared | "Settled, 1 held" fixed in noema#2064 | "Settled ({n} held)" |
| Brand part | none | `Brand.tsx` | `Brand` in the frame; both logo variants in the markup, a token picks one; title "<name> · Decurrent" |
| Parts | per surface | 27 | the ones the task names, with every state through one `shell` (E34: a state always has words and a way on) |
| Copy | `ui/console/src/labels.ts` (held screen) | six files in `design/copy` | five typed copy files; contract-given words stay out |
| Registry | none | `design/routes.json` | `registry.ts`, two sample entries (a console and a principal's page) |
| HO's work | not on `main` | none | **Not touched.** `origin/feat/HO-person-registry` has `ui/person/copy.en.json` (329 keys) and `ui/person/registry.json`; see the key map below |

## Reconciling the person copy files (names, not deletions)
- HO's file: `frame.brand_name`, `frame.surface_name`, `frame.title_suffix`, `frame.nav.{activity,agents,permissions,requests,settings}`, `frame.mode.{own,other}`, `frame.sandbox`, `frame.skip`, `action.{home,reload}`, and `me.<screen>.<state>.{title,body,action}` for activity, agents, home, permissions, request(s) and settings. HO's states: normal, loading, empty, unavailable, stale, denied, refused, held, long_running, narrow.
- This layer's `ui/shared/src/copy/person.ts` holds only what the shared parts need: `brand.name` (HO `frame.brand_name`), `brand.surface` (`frame.surface_name`), `state.*` (generic words; HO's per-screen `me.<screen>.<state>.body` is the real one), `frame.nav`, `packet.*` (the confirmation packet's labels, stubs). State names map: `unavailable` is `partial`, `long_running` is `running`; `unknown` is separate here (HO covers it in `held`).
- The pack's `design/copy/person.json` stays the designer's reference. Neither file is deleted; HO's file wins for the pages HO builds, and HO may point `copy.t("person", key)` at it by replacing `copy/person.ts` (layer 4 is replaceable).
- Not written: any sentence of HO's.

## Hand mutants (each caught)
| Mutant | Caught by |
|---|---|
| the frame stops drawing the Brand part | E49 |
| a Yes/No button gets `autoFocus` | the principal's-parts test and E48 |
| the shell drops the way on from a state | E34 |
| a copy key says "queue" | the words check (E41) |
| a raw hex in `parts.css` | E46 |
| TargetPick loses "None of these" | the TargetPick test |

## Open entries
- **[OPEN] Geist assets.** The spec names Geist Sans and Geist Mono only. The stack in `tokens.css` falls back to the system's fonts until the font files are approved and added (AGENT-14: no new asset or dependency without an entry). Recommendation: approve Geist (open licence) as two files in `ui/shared/assets/fonts/`.
- **[OPEN] The pack's own tokens.** The pack still carries the rust accent and Special Gothic; per the spec's precedence the pack should change to the spec's values. For the pack's owner.
- **[OPEN] Money as a structured member (the Architect's rulings of 1 Jan 2027, item 1).** The digit guard is not weakened: a decimal amount that breaks it reads as unknown, not as a fact, and a screen shows no such figure as text. Until money travels as integer minor units plus a currency (AGENTS §7), no contract member carries one as a string. Proposal for the next contract versions: a structured `amount` member (`minor_units`: integer, `currency`: three capital letters) that a screen renders through the shared guard, and a `scenario_ref` that keeps its v1 pattern while no screen renders it (if one ever does, it goes through the shared guard first). The evidence that would invalidate it: a regulator's or a partner's need for an amount the structured member cannot carry.
- The reference packages of `ui/design` stay in their own entry (status/UI-08-design-pack.md); nothing is added here.

## Pre-work for the next agent
- Exact next step: HO adds its screens as registry entries plus screen files and points `person.ts` at its copy; DEV and WEB do the same for their surfaces.
- Files to read first: `ui/shared/README.md`, `ui/shared/src/registry.ts`.
- Do not touch: the Brand part's markup (11B), the fixed-by-safety structure of `ConfirmationPacket`.
