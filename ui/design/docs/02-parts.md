# The shared parts

All in `src/parts`, all shown in every state at `/parts`. Their looks are the classes in `src/styles/parts.css`, which the pages of the design use too, so a part and its page can't drift apart. This page says what each is for and what isn't obvious.

**No part has a fixed width.** Each fills the room it is given and arranges itself, as `11-every-size.md` says.

| Part | What it is for | States and limits |
| --- | --- | --- |
| `Brand` | The logo, linked, and the name of the surface | In every frame. A screen never leaves it out or adds a second |
| `PageHead` | The title, one sentence, labels under it, buttons on the right | `back` names the page before this one, and the reference of what is open. One on a page |
| `PlaceTabs`, `Chips` | The pages of one place; one list seen in different ways | They are links, so the address changes. Chips carry how many are in each |
| `Button` | Acts, or goes somewhere with `to` | solid, line, stop; `big`. One solid button on a page, and never on No or Yes alone. `stop` is the one in the top bar |
| `Actions` | Buttons beside each other | `reach` keeps them at the bottom of a phone. For the one decision of a page |
| `TextLink` | A link inside words, or a small action beside them | Always underlined |
| `Tag` | A short label | plain, green, amber, red, rust. What each means is under Colour and meaning. The words for outcomes, states and modes are in `src/data/outcomes.ts` |
| `Notice` | One thing to know before the rest | The same five. At most one on a screen, unless the page has two |
| `Section` | A titled part of a page | `text` under the title, `right` for a link or a button |
| `WithSide`, `Box` | What goes with a page, on its right | `dark` is only for what Decurrent itself proved, or told an agent |
| `Facts` | Names and values, side by side | `under` is a quieter line |
| `Figures` | Three to five large figures | Every one comes from the record. The page works none of them out |
| `Table` | Lists | A cell is words, or a strong line with a quieter one under it. `hot` marks the row that waits for this person. On a phone each row is a block |
| `Comparison` | Asked for, decided, found. The heart of the product | The middle column is Decurrent's, and the black one. A finding is good, bad or open. On a phone, one block for each row |
| `Steps` | The nine stages, all nine, always | done, wait, stop, open, proven, skip |
| `Track` | The same nine as small bars, in a list | Always beside words that say how it stands |
| `Checks` | Things that were checked | yes, no, open, later. The words say the same as the mark |
| `Field` | A labelled field | hint, error, and `long` for a reason, which holds 500 characters at most |
| `Choice` | One of several answers | The whole box is the press area |
| `Dialog` | A panel over the page, with the shade | From the right, and from the bottom on a phone. Escape closes it |
| `Empty` | A list with nothing in it | Always says what will appear and what to do |
| `Listing` | A request or a reply, as the contract has it | On dark. It is never our wording, so it isn't in the copy file |
| `Icon`, `MenuSign`, `Logo`, `LogoMark` | The line set, 52 names in `icon-paths.ts`, and the brand | An icon is decoration beside words. Don't redraw the logo. `LogoMark` is only for the document of a receipt |
| `ConsoleShell` | The frame of every console page: logo, menu, search, status and Stop everything | `status` has the six in `ConsoleShell.tsx`. Stop is on every console page, at every width |

## Frames that aren't built yet

- **`PersonShell`, in piece 7.** The bar and column of the principal's page: `design/pages/person-home.html`. The Decurrent logo comes first, then the company's name. The places are Home, Requests, Connected agents, Permissions, Activity, and Profile and security. A request for a yes shows none of them, so nothing competes with the question. On a phone they are behind the menu button.
- **The account frame, in piece 10.** Words on the left and artwork on the right, or words alone on a phone: `design/pages/account-signin.html`.
- **The sandbox and the developer portal** share a frame, with their own name beside the logo. Compare two pages of the same area. What is identical in both is the frame.

Each of these frames has its own style file: `principal.css`, `account.css` and `developer.css`.

## Pressing, pointing and the keyboard

The drawings show each part at rest. These were added so that the parts work, and they are the only looks that aren't in the design:

- **Pointing at something:** the ground or border goes one step darker, using the same colours.
- **The keyboard ring:** 2px rust, 2px away from the part.

## Colour and meaning

Colour never stands alone: the words beside it say the same.

| Colour | Meaning |
| --- | --- |
| Green | Proven, allowed or working. An action is green only after the system was read back |
| Amber | Not known yet, or not complete |
| Red | Refused, stopped, or proven not to have happened |
| Rust | Waits for a person. It is also the brand, on the page you are on |
| Black | What Decurrent itself decided, sent or proved |

## Typefaces

Special Gothic (400, 500, 600) and Sometype Mono (500), both under the SIL Open Font License, which allows use in a commercial product. The licences are in `public/fonts` and must stay beside the files. These replace Geist, which an older brand guide names.
