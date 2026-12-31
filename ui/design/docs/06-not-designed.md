# What isn't designed, isn't known, or isn't proven

Leave each of these visible. None may be filled in with something plausible.

## Facts only the company can give

The support, booking and website facts are listed with the website. Here, `rust` outlines mark any that remain.

## Things the screens say that need a yes

- "Stop everything" is built to work when other parts of Decurrent are down, and no new change starts then. Nothing has proven it yet.
- MCP is planned and not tested.
- The changelog, the command line and its names are examples.
- How long a code, a link or a session lasts, how many tries there are, and what a password needs. The pages say "a short while" and "make it long" until the founder sets them.
- The terms someone accepts when they create an account. There is no text yet, so the page has no line for them.

## Not drawn at all

- **Dark mode.** Don't add one.
- **Movement.** None is drawn.
- **Pointing at something, and pressing.** The parts use the plainest version, described in `02-parts.md`.
- **Very long names and lists.** Proposal: names wrap, numbers never do, and lists load 50 more at a press, as All actions does.
- **Text messages and exported files.** The emails, a receipt and an evidence pack opened in a browser are drawn. The files themselves aren't.
- **After Ruth answers an access request.** `person-confirm--access` is Ruth's, but its No and Yes lead to pages drawn for Tomas and the valves order. Link them as drawn, and ask for Ruth's own.
- **On the console.** The live count of actions at each of the nine stages, the "no data source yet" figure, the list of narrower stops in one place, key rotation, and a test of a past action against a new policy. `console-draft` shows a draft policy only.
- **Handoffs in SHADOW.** An item there has to say "would have been handed off". No screen shows one.
- **Loading, out of date and no access** are drawn once, on the Agents screens. Every other list follows that pattern.
- **In the sandbox.** A second company, and the table that compares what was expected with what happened under its own name. `console-scorecard` has that table.
- **Choosing which records to leave out, and an end date,** when a person connects an agent.
- **Languages other than English.**

## Sizes

Every screen has one page that fits a phone, a tablet, a laptop and a wide screen: `11-every-size.md`.

## Pictures

- All drawings were made for Decurrent.

## Not checked when this pack was made

- **Every page of the design is opened in a real browser** by `npm run fit`, at six widths, and nothing slides sideways, is cut off or lies on something else. That check doesn't say whether a page looks right.
- The picture check for built screens, `tools/compare.mjs`, now compares a built screen with its page at three widths. It has never run from start to finish.
- A screen reader, 200% zoom, other browsers and speed.
- The addresses in `05-routes.md` are proposals.
