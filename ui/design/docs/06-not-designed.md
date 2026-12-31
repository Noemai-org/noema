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

- **Phones, beyond the first ones.** The stop, starting again, signing in again, the approvals, the emergency stop and one request on the person's page are drawn at 390. Everything else is drawn at 1440 only. Proposals are below.
- **Tablets.**
- **Dark mode.** Don't add one.
- **Movement.** None is drawn.
- **Pointing at something, and pressing.** The parts use the plainest version, described in `02-parts.md`.
- **Very long names and lists.** Proposal: names wrap, numbers never do, and lists load 50 more at a press, as All actions does.
- **Emails, text messages and exported files.** The screens mention them and none is designed.
- **After Ruth answers an access request.** `person-confirm--access` is Ruth's, but its No and Yes lead to pages drawn for Tomas and the valves order. Link them as drawn, and ask for Ruth's own.
- **Languages other than English.**

## Proposals for smaller screens

**These are proposals for the screens with no phone drawing, and nobody has agreed to them.** Where there is a `phone` state, follow it. For the rest, finish the desktop screens of a piece, and show one screen first.

| Width | Proposal |
| --- | --- |
| 1440 and up | The console keeps its menu on the left and its 1144 of content beside it, with the spare space on the right.  |
| 1100 to 1439 | The page's sides go from 36 to 24. A side column goes under the main one when the two no longer fit. Tables scroll sideways inside their own box, never the page |
| 700 to 1099 | The console's menu becomes a button at the top. Two columns become one |
| Under 700 | Sides are 16. A table row becomes a small card, first cell as its title. Page titles go from 40 to 30. Buttons fill the width, and No and Yes stay the same size, side by side |

Whatever the width:

- Stop everything stays on screen, with its words.
- `Comparison` turns on its side: one block for each row, with asked, decided and found under each other in that order, and each with its name. Never drop a column.
- `Steps` keeps the coloured bar. The time goes above the words, and "by whom" under them.
- Everything that can be pressed is at least 44 high.
- The person's page is the one people will open on a phone, so do that area first.

## Pictures

- All drawings were made for Decurrent.

## Not checked when this pack was made

- **Nothing has been opened in a real browser**, because none could run where it was made. One action was drawn with a page renderer instead: every word was present in the six states it had then and sat within 1.5px of the design. It has ten states now, and the words were checked in all ten. That renderer needed a few layout rules rewritten in an equal form, so treat piece 1 as the real test.
- The picture check in `tools/compare.mjs` has never run from start to finish. Its comparing half was tested on those pictures.
- To test the pack itself, `person-confirm` and `console-approvals` were also built from it alone, in all ten states. Every word matched. The few differences left in the header and in table buttons come from the page renderer. Those two screens aren't in the pack, because they haven't been seen in a browser.
- A screen reader, 200% zoom, other browsers and speed.
- The addresses in `05-routes.md` are proposals.
