# ui/design

**The repository's own rules come first.** `AGENTS.md` at the root, the documents it names and the contracts win over every line in this folder. If they and this design disagree, stop, write it down as they ask, and don't pick a side yourself. Nothing here is a founder decision, a requirement or a task card.

This folder is the design of the team's accounts, the operator console, the principal's page, the sandbox and the developer portal. They are designed already. Your job is to build them as designed, with what the backend really says. Buyers are heads of security, risk and engineering at large companies.

**This is a first version.** Most of the words and many of the screens will still be reworked. So check for a newer one before you build, every time, and never treat a sentence on a screen as final.

These rules hold for work that uses this design. They change nothing for the rest of the repository.

## Before any work

0. Check that this is the newest version: the last commit to `ui/design` on `main`, and any open pull request that touches it. If a newer one exists, use that. If you can't tell, stop and ask.
1. Have a task ID and a task card. The sandbox, the developer portal and the principal's page are in scope, and their task IDs come with the decision record. If your card doesn't name the screen, stop and ask.
2. Read `docs/10-what-the-rules-ask.md`: the rules every screen here follows, and what is still open. Then `docs/09-beside-the-system.md`: what must be settled before a line is written.
3. Read `docs/04-build-order.md` and find the piece you were asked for. Do that piece and no other.
4. For each screen, open `design/pages/<state>.html` in a browser at a phone's, a tablet's and a laptop's width, then read the file. `design/routes.json` lists every state, its address and its parts.
5. Read `docs/03-reading-a-page.md` and `docs/11-every-size.md` once in each session, and `docs/02-parts.md` before you write a new part.

## Rules for the design

1. **Match the design, at every width.** Sizes, colours, type and spacing come from the page in `design/pages` and the classes it uses, never from judging a picture by eye. Don't improve, simplify or modernise anything.
2. **Never invent words.** Every word on a screen is in `design/copy`, one file for each surface, and `design/words/<state>.json` says which ones a state shows. Don't add a heading, tooltip, helper text or placeholder. The one exception is a label only a screen reader hears, which goes in `aria-label` or the class `vh`.
3. **Never invent facts.** No customers, numbers, certifications, results, names or promises. Where the design shows a rust outline that says what goes there, keep the outline.
4. **Two names, kept apart.** The screens say Decurrent, as drawn. The code, folders, contracts, metrics, commits, branches and pull requests of this repository keep the name they have. Don't rename anything here, and don't use the new name outside this folder until a committed decision says so.
5. **It is not a payment or fintech product.** Banking is one industry it serves. Don't bring the word "payment" into a screen that doesn't have it.
6. **Show only what is known.** A result nobody has verified is "Sent, result unknown", never "done" and never "failed". Nothing on a screen changes to a good state because a request returned OK.
7. **Real pages, not pictures.** Words are HTML text, tables are tables, buttons are buttons. Drawings are SVG with real text in them.
8. **No SYNTHETIC badge, label or word on any screen,** and no other label that says the data is made up. Fixtures, tests and documents keep theirs.
9. **One of four outcomes on every action:** EXECUTE, REFUSE, HOLD or HANDOFF in the contract, and Execute, Refuse, Hold or Handoff on the screen, with the reason for a hold. The action itself shows the contract's nine stages. An action that was sent and not verified is HOLD, with the advice not to repeat it.
10. **Nobody is assigned anything.** A handoff goes to a named person who is allowed to finish it, and the page only says whether they have opened it. Don't build "Take it", a list of candidates, a list of cases or a work queue, and don't use those words for our own work.
11. **One answer** for no access, wrong organisation and not found. Never let a screen show which one it was.
12. **Two ways in.** The company's team signs in with an account here, on the `account` screens. The principal's page uses the company's own sign-in. `docs/10-what-the-rules-ask.md` has the rest.
13. **Built to be changed.** The words and the look will be reworked, so keep them apart from what a screen does: `docs/12-changing-the-design.md`.
14. **Decurrent on every screen.** The `Brand` part is in every frame, and the name is in every page title. No screen leaves it out, adds a second one or draws the logo again.
15. **Every screen fits every size.** One page, which arranges itself: `docs/11-every-size.md`. Never build a separate phone version, and never leave something out because a screen is small.

## Where code goes

- **What ships** goes where the task card says, built the way `ui/` already builds. It doesn't import from this folder: copy a value or a part over, and adapt it.
- **This folder** stays a reference that runs by itself. Its packages (`react-router`, `vite`, `@vitejs/plugin-react`, `pixelmatch`, `pngjs`) are not approved for the product. Don't add one of them to `ui/package.json`, and don't add a package here either.
- Don't edit a file in `design/`, except `built.json`.

## How to build a screen

- **Words in one place.** All the text of a surface sits in one file for that surface: accounts, console, principal's page, sandbox, portal. No sentence is written inside a component, so new words replace one file.
- **The look in one place.** Colours, type, spacing and shape come from the values in `src/styles`. A new look changes those values and the parts, not the screens.
- **What a screen does, in another.** Reading data, sending an answer and moving to the next page don't live in the file that draws the page. A page can be redrawn without touching them. The rules that keep people safe stay with this half: no green before a check, no Yes that looks bigger than No, no way round a fresh sign-in.
- Use the part that has the class a page uses: `docs/03-reading-a-page.md` has the list. If a part can't do what the page shows, extend the part and add the new case to `/parts` (`src/dev/PartsBook.tsx`). Never copy a part into a screen.
- Colours, type and shape come from `src/styles`. No raw hex values, font sizes or letter-spacing in a screen. A distance comes from a part or a class in `src/styles`. No width in px, and no `@media` rule for one: `docs/11-every-size.md`.
- On made-up data, everything comes from `src/data`. A screen's own sentences come from its surface's file in `design/copy`, by key. A name, number or time that stands alone is imported from `halden.ts`, never typed twice. The shipment release (`RELEASE`) appears in the console, the principal's page, the sandbox and the portal, and must be identical in each.
- On real data, the backend chooses the words for a state and masks what must be masked. The page maps no code and computes no rate. If the design has a sentence the contract can't give, list it. Don't write it into the page.
- Links use `url("screen-id")` from `src/routes.ts`. Never type an address.
- Every state in `design/routes.json` must be reachable at its `url`. An address that names something unknown shows the nearest designed answer: `console-noaccess` in the console, `person-confirm--notyours` on the principal's page. `?show=` picks a state while there is no backend, and never ships.
- `data-note` in a page describes what a press does. It is never copy for the page. Until the behaviour is built, call `explain()` with it.
- Plain HTML first: `<dialog>`, `<details>`, `<table>`, real form fields. Every control works from the keyboard and shows the focus ring from `parts.css`.
- No animation beyond what the design states. None is drawn, so add none.

## What counts as done, for the design

The repository's definition of done comes first. On top of it, for every state of the screen:

1. `npm run types` passes.
2. `npm run words -- <screen>` says ok. No word is missing, changed or added.
3. `npm run fit -- --built` says that everything fits, at all six widths.
4. `npm run compare -- <screen>` says ok at all three widths, and you have opened the pictures in `compare/` and looked at them.
5. It works with only a keyboard, and at 200% zoom nothing is cut off.
6. The screen's name is added to `design/built.json`, and `npm run check` still passes for everything in there.

These commands check a screen built in this folder. A screen built in `ui/console` needs the same checks in its own tests.

If no browser can run where you are, stop after 2, say so, and leave the screen out of `built.json`. If a check can't pass, say which, by how much and why. Never loosen a check or change a word to make one pass.

## When the design is silent

1. Look for the same situation on another screen: `grep` in `design/pages`. The console has an empty, loading, refused and failed example of most things.
2. If you find one, follow it and say so in your summary.
3. If you don't, check `docs/06-not-designed.md`. It lists what is known to be missing, with proposals for the phone screens that aren't drawn.
4. If it isn't there either, build the plainest version from existing parts with no new words, and list it under "Not in the design" in your summary. If it needs words or a fact, stop and ask.

When two files here disagree, the order is: the words file for words, the page for everything else, then the picture. Say what you found.

## Commands, from this folder

| Command | What it does |
| --- | --- |
| `npm run dev` | Runs it. `/parts` shows every shared part |
| `npm run types` | Checks the types |
| `npm run words -- console-action` | Checks every word. Needs no browser |
| `npm run compare -- console-action--unknown` | Opens the page in a real browser beside the design |
| `npm run check` | All three, for every screen in `design/built.json` |

Both checks take `built`, a screen, a single state, or `piece-3`.
