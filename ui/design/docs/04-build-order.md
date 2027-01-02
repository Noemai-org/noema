# The build order

Eleven pieces. The surfaces are built together, by different people: pieces 2 to 6, 7, 8, 9, 10 and 11 don't wait for each other. All of them wait for piece 1, the shared parts. Each ends with working screens and a look at the pictures. "Done" is the list in `CLAUDE.md`. Read `docs/09-beside-the-system.md` first. A piece needs a task ID before it starts.

The pieces are an order for the screens, not a task board. The board, the task cards and the plan are the repository's own. Pieces 7 to 10 have the least behind them today: `docs/07-contracts.md` says what.

**This folder is a reference that runs, not the product.** It uses Vite and React Router so the parts can be seen and checked on their own. The console that ships is built the way `ui/` already builds, unless a ruling says otherwise.

| Piece | What | Screens | States |
| --- | --- | --- | --- |
| 1 | Shared parts, checked in a real browser | `/parts` | |
| 2 | One action | 1 | 10 |
| 3 | The day's work: home, actions, approvals, held, handoffs | 8 | 32 |
| 4 | Stop, start again, sign in again, search, you | 7 | 25 |
| 5 | Agents, publishers and controls | 14 | 30 |
| 6 | Systems, evidence, measures, settings | 16 | 30 |
| 7 | The principal's page | 12 | 47 |
| 8 | The sandbox | 7 | 22 |
| 9 | The developer portal | 24 | 25 |
| 10 | The accounts: sign in, sign up, second step, new password | 8 | 26 |
| 11 | Messages, error pages, and receipts opened by anyone | 13 | 14 |

**Every piece works at every size from the start.** `11-every-size.md` has the rules, and "done" includes `npm run fit -- --built`.

---

## Piece 1. Shared parts

Already written. Install the packages, open `/parts`, and run `npm run compare -- console-action`.

**Done when**
- All ten states of One action pass both checks.
- `/parts` looks like the design: compare with `design/pages/console-action--unknown.html`, `console-register.html` for fields and choices, `console-agents.html` for labels.
- Every part works from the keyboard, and the ring is visible on each.
- If the picture check needs a different limit in this browser, say what the ten states give and propose one number in `tools/compare.mjs`. Don't raise it without a yes.

Its message is in `README.md`.

## Piece 2. One action

Built as the proof. This piece makes it whole.

**Message:** `Do piece 2 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- All nine stages come from the data, in order. A stage that wasn't reached or doesn't apply is never drawn as done.
- "Re-check now" adds a read to the list and changes nothing else. A read that doesn't find the order never turns the state red or green.
- The three columns come from three places: the agent's request, the decision, and our own read. A value that wasn't read says so. It is never copied from the column beside it.
- "The ERP answered OK" never counts as a result. `console-action--didnot` is the page for that.
- The page can't show green unless Outcome and Proof are both there. Write that as a rule in the data layer, not on the screen.
- Handed off, expired and answered never offer a way to send.
- "Withdraw it" takes the request back, and the person who was asked sees that it was withdrawn.

## Piece 3. The day's work

`console-home`, `console-actions`, `console-approvals`, `console-approval`, `console-held`, `console-held-action`, `console-handoffs`, `console-handoff`.

**Message:** `Do piece 3 from docs/04-build-order.md. Start with console-home and stop after it so I can look, then do the rest.`

**Done when**
- Home's figures come from the record of the last 24 hours, and they add up: 1,284 asked for. 4 unclear and 6 where systems disagree are held. 61 refused, 7 handed off, 118 only watched. 4 wait for a yes and 9 expired. That leaves 1,075 sent: 1,066 happened, 6 did not, 3 not known.
- The menu's count is approvals, held and handoffs together, and each list holds as many as its count says.
- The count of unknown results stays in view whatever filter is on.
- A request for a yes shows the agent's own note only after a press, and the press is recorded.
- No and Yes look equal: same size, same weight, neither is primary.
- There is no way to approve several at once.
- A held action shows the four controls the backend offers, always in view. One that isn't offered says why. Nothing sent: Override and Refuse. Sent, result unknown: Re-check now and Record outcome.
- Each control opens a dialog with the exact action, a box for the person's reason where one is needed, and a fresh sign-in. An override asks for a new decision and never says that the action went through.
- A handoff names one person who is allowed to finish it, says whether they have opened it, and lists no candidates.
- No and Yes stay at the bottom of a phone.
- Home shows what needs a person first, at every width. What Decurrent stopped says which rule applied, and never that harm was prevented. A number with no source says so, and never shows zero.

## Piece 4. Stop, and starting again

`console-stop`, `console-lift`, `console-reauth`, `console-search`, `console-you`, `console-noaccess`, `login-stop`.

**Message:** `Do piece 4 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- Stop everything opens from every console page, with two presses at most and nothing to type.
- After a stop, the screen shows what each part answered. It never says "Off" before all of them have. While earlier actions settle it says "Finishing", with how many.
- Starting again needs a fresh sign-in, and a person without the right can't reach the button.
- `login-stop`, the emergency stop, opens while signed out, and doesn't depend on the company's sign-in.
- The press that matters stays at the bottom of a phone.
- "Sign in again" uses the person's account here. It counts for one thing.
- `console-noaccess` gives one answer for no access, wrong company and not found.
- The six top-bar states all show. No key says yes, stops or starts.

## Piece 5. Agents, publishers and controls

`console-agents`, `console-agent`, `console-agent-personal`, `console-agent-shared`, `console-register`, `console-publishers`, `console-publisher`, `console-allowed`, `console-policy`, `console-draft`, `console-limits`, `console-readiness`, `console-catalogue`, `console-operation`.

**Message:** `Do piece 5 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- Agents has a list for each kind, Workforce, Personal and Shared, and one for publishers. Every agent's page says which kind it is and shows that kind's own rules: owner and backup, the ceiling, or the six questions.
- A Shared agent can't be switched on without an attestation service, a passed independence test and an answer to all six questions. The page names what is missing.
- Blocking a publisher says first what it stops, and works at once.
- The tabs of One agent have their own addresses.
- One operation shows its whole contract: which values count, who may agree, what it may change, how it is sent once, and what proves the result.
- A mode is shown beside an action, never beside an agent's name.
- What limits add up to is worked out from the numbers in the fields, by the backend, and says how it is known: calculated, tested or assumed. 320 orders of 5,000 units each gives 1.6 million. A missing number says so, and never shows as zero.
- No screen offers to make an operation Governed by itself, however good its record.

## Piece 6. Systems, evidence, measures and settings

`console-systems`, `console-system`, `console-health`, `console-attack`, `console-check`, `console-receipts`, `console-receipt`, `console-export`, `console-pack`, `console-measures`, `console-scorecard`, `console-settings`, `console-setup`, `console-retention`, `console-log`, `console-access`.

**Message:** `Do piece 6 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- People and roles shows six roles, and the powers held by name. Nobody can give themselves more, or approve what they asked for. The contract has three roles today: `09-beside-the-system.md`.
- "Closed" can't be set by hand anywhere.
- The four checks on a record, Verify, Recompute, History and Read now, never cause anything.
- "Attack this setup" is refused in production, and "Unobservable" weighs the same as a failure.
- The scorecard only holds scored runs, and makes no claim beyond them.
- A receipt whose first check fails doesn't go on to show the others as passed.
- The masked numbers (•• 3308) are masked in the data too, not only on the screen.

## Piece 7. The principal's page

`person-home`, `person-requests`, `person-confirm`, `person-after`, `person-activity`, `person-receipt`, `person-agents`, `person-connect`, `person-permissions`, `person-alone`, `person-settings`, `person-report`.

This is for someone who never sees the console. It has its own frame, described in `docs/02-parts.md` as `PersonShell`. Build that first. Its words for states are its own: Done, Not done, In progress.

**Message:** `Do piece 7 from docs/04-build-order.md. Start with person-confirm and stop after it so I can look, then do the rest.`

**Done when**
- The shipment release matches the console and the receipt, number for number.
- When more than one record could be meant, picking and saying yes are one step, nothing is picked beforehand, and "None of these" is always there.
- Someone acting for another person sees whose record it is before anything else.
- A request that changed, ran out, was answered or belongs to somebody else shows only its one sentence. No list of details, and no Yes.
- After a yes, the page says "sent" and "found" as two separate things.

## Piece 8. The sandbox

`sandbox-home` to `sandbox-keys`, with `sandbox-scenarios`.

**Message:** `Do piece 8 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- The sandbox is told apart by its address and its name. No badge or label says anything more.
- An agent of each kind can be tried. Swapping the person halfway through a Shared conversation is refused.
- "The answer is lost" is a real path: the run ends unknown, then settles on a later read.
- Each request and reply on the page is the one the contract gives, field for field.
- The private half of a key is never shown or sent. The page only shows the command that made it.

## Piece 9. The developer portal

`docs-home` to `docs-search`. Five parts: Quickstart, Build, Reference, Test and Inspector.

**Message:** `Do piece 9 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- Code is real text that can be selected and copied. Every sample is checked against `contracts/schemas` in a test, so a changed contract turns it red.
- The three kinds of test are never added up into one result. A developer's own readiness run says that it is a rehearsal.
- Declaring what a system can do never changes a rating.
- MCP stays marked as planned and not tested, with no client named.
- The changelog, the command line and its names are examples until there are real ones. None ships as drawn.

## Piece 10. The accounts

`account-signin`, `account-code`, `account-second`, `account-pick`, `account-signup`, `account-verify`, `account-recover`, `account-security`.

One account opens the console, the sandbox and the developer portal. The public site's sign-in page leads here.

**Message:** `Do piece 10 from docs/04-build-order.md. Start with account-signin and stop after it so I can look, then do the rest.`

**Done when**
- No page, wait or message shows whether an address, a workspace or an invitation exists. The answer for a wrong address and a wrong password is the same, and takes as long.
- An address is confirmed before the account opens anything, and the second step is on before the console opens.
- A link or a code works once. A new one ends the old one. A new password signs the person out everywhere else.
- How long things last, how many tries there are and what a password needs are read from settings. None is written in the code.
- The pages work with a password manager, and the six boxes take a pasted code.

## Piece 11. Messages, error pages, and receipts opened by anyone

The seven `mail` messages, the four `page` screens, `receipt-open` and `pack-open`.

**Message:** `Do piece 11 from docs/04-build-order.md, then stop and show me the pictures.`

**Done when**
- Every message, page and receipt carries the logo, the name and Decurrent in its title.
- A message never says what a change is, and pressing its button never says yes.
- `page-notfound` gives the same answer for no access and for an address that doesn't exist.
- `receipt-open` works with no account, sends nothing, and says so when the key came with the file or nothing was read back.
