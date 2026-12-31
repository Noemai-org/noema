# The design

| Folder | What it is | Use it for |
| --- | --- | --- |
| `pictures/` | Each state as a picture, at its real size. PNG | Looking |
| `layouts/` | Each state as text, with exact sizes, colours and parts. How to read them: `docs/03-reading-a-layout.md` | Building |
| `words/` | Every word of each state, with its style and place | Checking. `npm run words` and `npm run compare` read these |
| `screens/` | Each state as an SVG | The picture check opens these. Never put one on a page |
| `drawings/` | The drawings inside screens, on their own | Reference for rebuilding each as a component |
| `routes.json` | The index: every state, its address, size, parts, artwork and links | Finding things |
| `type.json` | Size and weight of each type style, for the checks | Leave it |
| `built.json` | The screens that are done | `npm run check` |

A state with `phone` in its name is drawn 390 wide. The others are 1440 wide.

`console-action--unknown` is the screen `console-action` in its state `unknown`. Don't edit anything in here except `built.json`.
