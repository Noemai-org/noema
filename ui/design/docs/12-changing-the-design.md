# Changing the design later

The words, the look and the arrangement will be reworked. Each of them is kept in one place, so a change to one doesn't touch the others, and none touches what a screen does.

| To change | Change this | Then |
| --- | --- | --- |
| **A sentence** | `design/copy/<surface>.json`. Keep the key, change the words | `npm run copy` puts it on every page of the design that uses it. The built screens read the same keys |
| **A colour or a typeface** | `src/styles/tokens.css` | Nothing. Every page and every part reads them |
| **How a part looks**, such as a button, a table, a size of type or a corner | Its classes: text, links, buttons and labels in `src/styles/base.css`, every other part in `parts.css`, and the frames in `principal.css`, `developer.css` and `account.css` | `npm run fit`. The design pages and the built parts use the same classes |
| **How things fit a width** | The `@media` rules beside the part, at 700 and 1,100 px | `npm run fit` |
| **The menu: its names** | `design/copy/console.json`, like any sentence | `npm run copy` |
| **The menu: its order** | `PLACES` in `src/routes.ts` for the built screens, and the pages | `npm run fit` |
| **The logo** | The files in `public/logo` and `public/icons` | Nothing. Nobody draws it anywhere else |
| **What is on a screen** | Its page in `design/pages`, and its component | `npm run fit`, `npm run words`, `npm run compare` |

## The four layers

1. **What a screen does.** Reading data, sending an answer, permissions, the nine stages, the four outcomes, every safety rule. It draws nothing and holds no sentence.
2. **Parts and arrangement.** A screen is put together from `src/parts` and nothing else. A part gets its data and its words from outside.
3. **The look.** Colours and typefaces in `tokens.css`, and sizes and spacing in the class of each part. None of them in a screen.
4. **Words.** One file for each surface. A screen names a key and never holds a sentence. Reasons, states and advice come from the backend, so new words can never change what a refusal means.

## The list of screens

`design/routes.json` lists every screen: its address, who it is for, its parts, where its words are, and every state it has. A new screen is one new entry and one new file. `src/routes.ts` is made from it.

## What a new look may not change

These keep people safe, so they stay however the screens are redrawn:

- No and Yes have the same weight, and neither is chosen beforehand.
- The stop is always in view, and says in words whether it is on, off, finishing or settled.
- "Asked", "allowed", "sent" and "proven" stay four different things. Nothing is green before it was read back.
- On a request for a yes, what will be done comes first, and nothing the agent wrote is a reason to agree.
- The four outcomes and the nine stages keep their names and their order.
- A control that isn't offered stays in view, with its reason.
- No limit is shown to an agent, a developer or the person.
- The logo and the name Decurrent are on every page, message, receipt and page title.
- Contrast, the keyboard and a screen reader work at least as well as before.
