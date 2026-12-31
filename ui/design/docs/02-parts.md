# The shared parts

All in `src/parts`, all shown in every state at `/parts`. Values are in their `.module.css` files. This page says what each is for and what isn't obvious.

| Part | What it is for | States and limits |
| --- | --- | --- |
| `Text` | All words. `look` is the type style, `tone` the colour, `as` the HTML element | Pick `as` for meaning. One `h1` on a page |
| `Button` | Acts, or goes somewhere with `to` | primary, secondary, danger, danger-line, quiet, white, dark, rust; `big`; `icon`; `disabled`. One primary on a screen |
| `TextLink` | A link inside words | Always underlined |
| `State` | How an action stands | The twelve in `01-product.md`; `big` once, under a page title |
| `StateIcon` | The sign alone, as beside a check | Always with words next to it |
| `Reach` | How far an action got: in from the agent, through the wall, to the system | The same twelve. 172×26 in tables, 58×16 in a legend, 150 wide on a person's page |
| `Tag` | A short label | neutral, green, amber, red, outline, rust, dark |
| `Mode` | OFF, READ, SHADOW, ASSISTED, GOVERNED | GOVERNED is rust, ASSISTED is outlined, the rest are grey |
| `Outcome` | What was decided | EXECUTE, REFUSE, HOLD, HANDOFF. In capitals, on dark, beside a big `State`. Left out where the contract gives none |
| `Initials`, `Mark` | A person is a round tile, an agent or system a square one | Never swap them |
| `Icon` | The line set, 52 names in `icon-paths.ts` | Decoration beside words. Never alone without an `aria-label` on its button |
| `LineIcon`, `StopSign`, `Logo`, `LogoMark` | Small signs, and the brand | Don't redraw the logo |
| `PageHead` | Crumbs, title, one sentence, buttons on the right | `beside` puts a label next to the title |
| `Section` | A titled part of a page | `text` under the title, `right` for a button |
| `Notice` | One thing to know before the rest | amber, red, green, neutral, rust. At most one on a screen, unless the layout has two |
| `Table`, `TwoLines` | Lists | Rows can be links, and a button inside one still works |
| `Details` | Names and values, side by side | `label` is where the values start. `valueLook` when the values have a style of their own |
| `Tabs` | Views of one thing | They are links, so the address changes |
| `Comparison` | Asked for, decided, found. The heart of the product | `gaps` fill a column that has nothing to show, and say why |
| `Steps` | The nine stages, as far as they got | `rest` says which weren't reached or don't apply. A row with 74 letters or more is taller |
| `Field` | A labelled field | hint, error, optional, `options`, `height` for several lines |
| `Choice`, `Tick` | Radio or checkbox in a box, or a bare tick | The whole box is the press area |
| `Dialog` | Over the page, with the shade | 560 wide and 132 from the top unless the layout says otherwise. Escape closes it |
| `Empty` | A list with nothing in it | Always says what will appear and what to do |
| `Skeleton` | Loading | Put the group in one element with `aria-busy="true"` |
| `Art` | A drawing cropped to a box | `focus` and `zoom` are on the layout line |
| `SvgText` | Words inside a drawing | `y` is the top of the line, as in the drawings |
| `ConsoleShell` | The frame of every console page: menu, search, status and Stop everything | `status` has the six in `ConsoleShell.tsx`. Stop is on every console page |

## Frames that aren't built yet

- **`PersonShell`, in piece 7.** The bar and column of the person's page: `design/layouts/person-home.txt`. It needs `place` (which of the four links is underlined: `read-strong`, 2px ink), `person`, and `width`, 640 or 1000. A request for a yes underlines none of the four.
- **The phone frame, in piece 4.** A bar 64 high with the mark, the status and Stop, the page with 20 at each side, and the buttons that matter fixed at the bottom: `design/layouts/console-approval--phone.txt`.
- **The account frame, in piece 10.** Words on the left, 640 wide, and artwork on the right: `design/layouts/account-signin.txt`.
- **The sandbox and the developer portal** each have a frame too. Compare two layouts of the same area. What is identical in both is the frame.

## Pressing, pointing and the keyboard

The drawings show each part at rest. These were added so that the parts work, and they are the only looks that aren't in the design:

- **Pointing at something:** the ground or border goes one step darker, using the same colours.
- **The keyboard ring:** 3px rust, 2px away from the part.
- **Off:** as `kind=off` in the design.

## Colour and meaning

Green, amber and red carry meaning, so they never appear as decoration, and never without words or a sign. Rust is the brand. On a console page it marks what Decurrent read back, and a fact still missing.

## Typefaces

Special Gothic (400, 500, 600) and Sometype Mono (500), both under the SIL Open Font License, which allows use in a commercial product. The licences are in `public/fonts` and must stay beside the files. These replace Geist, which an older brand guide names.
