# The shared parts

All in `src/parts`, all shown in every state at `/parts`. Their looks are the classes in `src/styles/parts.css`, which the pages of the design use too, so a part and its page can't drift apart. This page says what each is for and what isn't obvious.

**No part has a fixed width.** Each fills the room it is given and arranges itself, as `11-every-size.md` says.

| Part | What it is for | States and limits |
| --- | --- | --- |
| `Text` | All words. `look` is the type style, `tone` the colour, `as` the HTML element | Pick `as` for meaning. One `h1` on a page |
| `Button` | Acts, or goes somewhere with `to` | primary, secondary, danger, danger-line, quiet, white, dark, rust; `big`; `full`; `icon`; `disabled`. One primary on a screen |
| `Actions` | Buttons beside each other | `reach` keeps them at the bottom of a phone. For the one decision of a page |
| `Brand` | The logo, linked, and the name of the surface | In every frame. A screen never leaves it out or adds a second |
| `TextLink` | A link inside words | Always underlined |
| `State` | How an action stands | The twelve in `01-product.md`; `big` once, under a page title |
| `StateIcon` | The sign alone, as beside a check | Always with words next to it |
| `Reach` | How far an action got: in from the agent, through the wall, to the system | The same twelve. |
| `Tag` | A short label | neutral, green, amber, red, outline, rust, dark |
| `Mode` | OFF, READ, SHADOW, ASSISTED, GOVERNED | GOVERNED is rust, ASSISTED is outlined, the rest are grey |
| `Outcome` | What was decided | EXECUTE, REFUSE, HOLD, HANDOFF. In capitals, on dark, beside a big `State`. Left out where the contract gives none |
| `Initials`, `Mark` | A person is a round tile, an agent or system a square one | Never swap them |
| `Icon` | The line set, 52 names in `icon-paths.ts` | Decoration beside words. Never alone without an `aria-label` on its button |
| `LineIcon`, `StopSign`, `Logo`, `LogoMark` | Small signs, and the brand | Don't redraw the logo |
| `PageHead` | Crumbs, title, one sentence, buttons on the right | `beside` puts a label next to the title |
| `Section` | A titled part of a page | `text` under the title, `right` for a button |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Columns` | Pieces side by side while each has `room` px, and under each other when not | |
| `Notice` | One thing to know before the rest | amber, red, green, neutral, rust. At most one on a screen, unless the page has two |
| `Table`, `TwoLines` | Lists | Rows can be links, and a button inside one still works. In a narrow place each row is a card |
| `Details` | Names and values, side by side | `label` is where the values start. `valueLook` when the values have a style of their own |
| `Tabs` | Views of one thing | They are links, so the address changes |
| `Comparison` | Asked for, decided, found. The heart of the product | `gaps` fill a column that has nothing to show, and say why. On a phone, one block for each row |
| `Steps` | The nine stages, as far as they got | `rest` says which weren't reached or don't apply. On a phone each stage is a short block |
| `Field` | A labelled field | hint, error, optional, `options`, `height` for several lines |
| `Choice`, `Tick` | Radio or checkbox in a box, or a bare tick | The whole box is the press area |
| `Dialog` | Over the page, with the shade | 560 wide unless the page says otherwise. On a phone it comes up from the bottom. Escape closes it |
| `Empty` | A list with nothing in it | Always says what will appear and what to do |
| `Skeleton` | Loading | Put the group in one element with `aria-busy="true"` |
| `Art` | A drawing cropped to a box | It fills its box. `focus` keeps the part that matters in view |
| `SvgText` | Words inside a drawing | `y` is the top of the line, as in the drawings |
| `ConsoleShell` | The frame of every console page: logo, menu, search, status and Stop everything. It is the menu at the side and the menu behind a button | `status` has the six in `ConsoleShell.tsx`. Stop is on every console page |

## Frames that aren't built yet

- **`PersonShell`, in piece 7.** The bar and column of the person's page: `design/pages/person-home.html`. The Decurrent logo comes first, then the company's name. The four places are Confirmations, My agents, Activity and receipts, and Security. A request for a yes underlines none of the four.
- **The account frame, in piece 10.** Words on the left, 640 wide, and artwork on the right, or on top on a phone: `design/pages/account-signin.html`.
- **The sandbox and the developer portal** each have a frame too. Compare two pages of the same area. What is identical in both is the frame.

## Pressing, pointing and the keyboard

The drawings show each part at rest. These were added so that the parts work, and they are the only looks that aren't in the design:

- **Pointing at something:** the ground or border goes one step darker, using the same colours.
- **The keyboard ring:** 3px rust, 2px away from the part.
- **Off:** `disabled`.

## Colour and meaning

Green, amber and red carry meaning, so they never appear as decoration, and never without words or a sign. Rust is the brand. On a console page it marks what Decurrent read back, and a fact still missing.

## Typefaces

Special Gothic (400, 500, 600) and Sometype Mono (500), both under the SIL Open Font License, which allows use in a commercial product. The licences are in `public/fonts` and must stay beside the files. These replace Geist, which an older brand guide names.
