# The build order

Nine pieces. The surfaces are built together, by different people: pieces 2 to 6, 7, 8 and 9 don't wait for each other. All of them wait for piece 1, the shared parts. Each ends with working screens and a look at the pictures. "Done" is the list in `CLAUDE.md`. Read `docs/09-beside-the-system.md` first. A piece needs a task ID before it starts.

The pieces are an order for the screens, not a task board. The board, the task cards and the plan are the repository's own. Pieces 7, 8 and 9 have the least behind them today: `docs/07-contracts.md` says what. In the others, a screen that waits for a new drawing is left out until it has one: `docs/10-what-the-rules-change.md` lists them.

**This folder is a reference that runs, not the product.** It uses Vite and React Router so the parts can be seen and checked on their own. The console that ships is built the way `ui/` already builds, unless a ruling says otherwise.

| Piece | What | Screens | States |
| --- | --- | --- | --- |
| 1 | Shared parts, checked in a real browser | `/parts` | |
| 2 | One action | 1 | 6 |
| 3 | The day's work: home, actions, approvals, unresolved | 7 | 20 |
| 4 | Stop, start again, sign in again, search, you | 7 | 25 |
| 5 | Agents and controls | 8 | 15 |
| 6 | Systems, evidence, measures, settings | 12 | 22 |
| 7 | The person's page | 9 | 31 |
| 8 | The sandbox | 6 | 17 |
| 9 | The developer portal | 12 | 13 |

---

## Piece 1. Shared parts

Already written, never opened in a real browser. Install the packages, open `/parts`, and run `npm run compare -- console-action`.

**Done when**
- All six states of One action pass both checks.
- `/parts` looks like the design: compare with `design/pictures/console-action--*.png`, `console-register.png` for fields and choices, `console-agents.png` for labels.
- Every part works from the keyboard, and the ring is visible on each.
- If the picture check needs a different limit in this browser, say what the six states give and propose one number in `tools/compare.mjs`. Don't raise it without a yes.

Its message is in `README.md`.

## Piece 2. One action

Built as the proof. This piece makes it whole.

**Message:** `Do piece 2 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- "Read the ERP now" adds a read to the list and changes nothing else. A read that doesn't find the order never turns the state red or green.
- The ten-minute drawing takes its times from `VALVES_ORDER`, and a changed time moves it.
- The page can't show green unless Verify and Receipt are both there. Write that as a rule in the data layer, not on the screen.
- "Copy link" copies this page's address.

## Piece 3. The day's work

`console-home`, `console-actions`, `console-approvals`, `console-approval`, `console-unresolved`, `console-settle`, `console-handoff`.

**Message:** `Do piece 3 from docs/04-build-order.md. Start with console-home and stop after it so I can look, then do the rest.`

**Done when**
- Home's black-wall drawing is built from the week's counts, and they add up: 145 asked for, 129 sent, 126 happened, 2 did not, 1 not known, 2 waiting, 11 refused, 3 watched.
- The count of unknown results stays in view whatever filter is on.
- A request for a yes shows the agent's own note only after a press, and the press is recorded.
- No and Yes look equal: same size, same weight, neither is primary.
- There is no way to approve several at once.

## Piece 4. Stop, and starting again

`console-stop`, `console-lift`, `console-reauth`, `console-search`, `console-you`, `console-noaccess`, `login-stop`.

**Message:** `Do piece 4 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- Stop everything opens from every console page, with two presses at most and nothing to type.
- After a stop, the screen shows what each part answered. It never says "Paused" before all of them have.
- Starting again needs a fresh sign-in, and a person without the right can't reach the button.
- `login-stop`, the emergency stop, opens while signed out, and doesn't depend on the company's sign-in.
- The six top-bar states all show, and Ctrl K opens search. No key says yes, stops or starts.

## Piece 5. Agents and controls

`console-agents`, `console-agent`, `console-register`, `console-makers`, `console-policy`, `console-draft`, `console-limits`, `console-readiness`.

**Message:** `Do piece 5 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- The four tabs of One agent have their own addresses.
- Limits are worked out from the numbers in the fields. 72 hours can touch four calendar days, so 12 a day gives 48 orders, and 5,000 units each gives 240,000. An empty field gives "No limit", in amber.
- No screen offers to make an agent GOVERNED by itself, however good its record.

## Piece 6. Systems, evidence, measures and settings

`console-systems`, `console-system`, `console-health`, `console-receipts`, `console-receipt`, `console-export`, `console-measures`, `console-settings`, `console-setup`, `console-retention`, `console-log`, `console-access`.

**Message:** `Do piece 6 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- "Closed" can't be set by hand anywhere.
- A receipt whose first check fails doesn't go on to show the others as passed.
- The masked numbers (•• 2210) are masked in the data too, not only on the screen.

## Piece 7. The person's page

`person-home`, `person-confirm`, `person-after`, `person-activity`, `person-receipt`, `person-agents`, `person-connect`, `person-alone`, `person-report`.

This is for someone who never sees the console. It has its own frame, described in `docs/02-parts.md` as `PersonShell`. Build that first. Its words for states are its own: Done, Not done, In progress.

**Message:** `Do piece 7 from docs/04-build-order.md. Start with person-confirm and stop after it so I can look, then do the rest.`

**Done when**
- The valves order matches the console and the receipt, number for number.
- A request that changed, ran out, was answered or belongs to somebody else shows only its one sentence. No list of details, and no Yes.
- After a yes, the page says "sent" and "found" as two separate things.

## Piece 8. The sandbox

`sandbox-home` to `sandbox-keys`.

**Message:** `Do piece 8 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- The pages say the data is made up where the drawing does, in its own words. No badge.
- "The answer is lost" is a real path: the run ends unknown, then settles on a later read.
- The private half of a key is never shown or sent. The page only shows the command that made it.

## Piece 9. The developer portal

`docs-home` to `docs-search`.

**Message:** `Do piece 9 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- Code is real text that can be selected and copied.
- MCP stays marked as planned and not tested, with no client named.
- The changelog, the command line and its names stay marked as examples.
