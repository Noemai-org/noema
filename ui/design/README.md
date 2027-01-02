# ui/design: the accounts, the console, the principal's page, the sandbox and the developer portal, as designed

This folder is a design to build from. It holds 110 screens in 261 states. Each is a real page that fits a phone, a tablet, a laptop and a wide screen, with the shared parts as working code and every sentence in one file for each surface. It changes nothing outside itself: no service, no contract and no other file under `ui/` reads it. The `ui` and `ui-console` workflows skip it, and `ui-design` checks it.

| Surface | Screens | States |
| --- | --- | --- |
| Accounts: sign in, sign up, second step, new password, security | 8 | 26 |
| Console | 45 | 124 |
| Emergency stop, open while signed out | 1 | 3 |
| Principal's page | 12 | 47 |
| Sandbox | 7 | 22 |
| Developer portal | 24 | 25 |
| Messages, error pages, and receipts opened by anyone | 13 | 14 |

The public sign-in page, booking a demo, support and the website are designed too. They are kept with the website, and their sign-in page leads to the accounts here. `docs/09-beside-the-system.md` says what they need from here.

**This is a first version.** Most of the words and many of the screens will still be reworked. Before you build a screen, look for a newer version: the last commit to this folder on `main`, and any open pull request that touches `ui/design`. If you can't tell which is newest, ask.

**It is a reference, not the product.** A builder copies values and parts from here and never imports them, and follows `docs/10-what-the-rules-ask.md`, which holds what the founder and the Architect settled on 30 and 31 December 2026. The drawings follow it too. Every page was drawn again on 2 January 2027 around what Decurrent does: agents ask, nine stages decide, one change is sent, and the system itself is read back.

## To look at it

Open any file in `design/pages` in a browser, and make the window narrower. Links between the pages work. `console-home.html`, `person-home.html`, `sandbox-home.html`, `docs-home.html` and `account-signin.html` are where to start.

## To change it

`docs/12-changing-the-design.md` says where the words, the colours, the parts and the menu are. A sentence is changed in `design/copy`, and `npm run copy` puts it on every page that uses it.

## Read in this order

1. `AGENTS.md` at the root of the repository. It wins over everything in this folder.
2. `CLAUDE.md` here.
3. `docs/10-what-the-rules-ask.md`: the rules every screen here follows, and what is still open.
4. `docs/09-beside-the-system.md`: what to settle, and where the design and the contracts disagree.
5. `docs/07-contracts.md`: which contract could feed which screen, and which screens have nothing behind them yet.
6. `docs/04-build-order.md`: the order of the screens.
7. `docs/11-every-size.md`: how a screen fits every width.

## A first message for an agent,

```
Task <the task ID>. Read AGENTS.md, then ui/design/README.md and the files it names.
Then read ui/console, docs/design/operator-console.md and the console contracts in contracts/schemas.

Write no code. Give me a short plan: how the design's values, typefaces and shared parts
reach the seven console screens that already read real contracts, in which order, and what
each step needs from me. List every place where the design and a contract disagree. Then stop.
```

`ui/console` and those contracts are on `main`, with pull request 1685.

## To see it on its own

From this folder, with the Node version in `ui/.nvmrc`: `npm ci`, then `npm run dev`. One action is finished, in its ten states, on made-up data, at `/console/actions/inv_7KwQ2mXc`. `/parts` shows every shared part. `npm run fit` opens every page in a real browser at six widths, and the `ui-design` workflow does it on every change. `docs/06-not-designed.md` says what isn't checked.

`public/art` and `public/logo` hold the whole artwork set and the logo files. The screens use only some of them.

All data here is made up: the company, the people, the numbers and the receipts are made up.
