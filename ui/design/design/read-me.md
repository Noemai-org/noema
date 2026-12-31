# The design

| Folder or file | What it is | Use it for |
| --- | --- | --- |
| `pages/` | Each state as a real page that fits every width. Open one in a browser and change the width of the window | Looking, and building. How to read them: `docs/03-reading-a-page.md` |
| `copy/` | Every sentence, in one file for each surface | Changing words, with `npm run copy` |
| `words/` | Which sentences each state shows, by key | Checking. `npm run words` reads these |
| `routes.json` | The list of screens: address, who it is for, parts, words, states and links | Finding things |
| `built.json` | The screens that are done | `npm run check` |

`console-action--unknown` is the screen `console-action` in its state `unknown`. Don't edit anything in here except `built.json`, unless the design itself is being changed.

The pages take their look from `src/styles`. To see them, run `npm run dev` and open `/design/pages/console-action--unknown.html`, or open the file itself.
