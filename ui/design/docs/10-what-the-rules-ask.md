# What the rules ask of every screen

The founder and the Architect settled these points on 30 and 31 December 2026. The screens in this folder follow them, and were drawn again on 2 January 2027, so the pages, the words and this page now say the same thing. If you find a place where they don't, this page wins: say where it is.

Each point counts for good once its decision record is committed. Read the committed record and the product design beside it first. If they say something else, they win over this page.

**Everything in this folder is in scope now.** The accounts, the console, the principal's page, the sandbox and the developer portal are built together. None of them is put off.

## On every screen

| Rule | What it means |
| --- | --- |
| **No SYNTHETIC badge, label or word, on any screen** | Fixtures, tests, benchmark output and documents keep their labels. This replaces the badge that REQ-UI-005 asks for, once the record is committed |
| **Decurrent on every screen** | The logo and the name are at the top of every page, message and receipt, and in every page title, with the surface's name beside the logo: Console, Sandbox, Developer, Account, or the company's own name on the principal's page. The logo comes from `public/logo` and is never redrawn |
| **The environment** | No label beside the company's name. The sandbox is told apart by its own address and its name |
| **Every size** | One page that fits a phone, a tablet, a laptop and a wide screen: `11-every-size.md` |
| **Four outcomes** | EXECUTE, REFUSE, HOLD or HANDOFF, before the state. The screen writes them as Execute, Refuse, Hold and Handoff. A hold also says why, and whether to repeat the action |
| **Long numbers** | No text holds five digits in a row, and a space or a dash doesn't break the run. Amounts, dates and times come from their own fields. An order number arrives masked, as "•• 8842" |
| **People** | "You", or a masked reference. The names drawn are examples |
| **Roles** | The screens show six: Administrator, Security reviewer, Risk owner, Operator, Approver and Auditor. The contract has three today: ops, approver, audit. Until a committed record says which, build what the contract gives. Nobody gives themselves more, or approves what they asked for |
| **Modes** | One for each operation in a system, never one for an agent |
| **Kinds of agent** | Workforce, Personal or Shared, on every agent's page. A kind only sets limits. It never gives an agent anything |
| **Publishers** | Whoever makes an agent is its publisher. A publisher is unreviewed, approved, restricted or blocked |
| **No access** | One answer for no access, wrong company and not found, the same on every surface: "There's nothing here for you to open". It names nobody |
| **Words** | For our own work, don't write ticket, case, complaint, investigation, resolution, queue, unresolved or customer. Say waiting on people, held, handoff, person, principal, action, target, authority, evidence, effect |

## The four outcomes

The backend sends the outcome. The page never works it out.

| State on the screen | Outcome | What else it shows |
| --- | --- | --- |
| Verified: happened | EXECUTE | |
| Verified: did not happen | EXECUTE | Never counted as a success |
| In progress | EXECUTE | |
| Sent, result unknown | HOLD | "Do not repeat this action", and what is being read |
| Held, before anything is sent | HOLD | Why it is held, and that nothing was sent |
| Waiting for a person's yes | HOLD | Who has to answer |
| Refused, nothing sent | REFUSE | The reason |
| Handed off, nothing sent | HANDOFF | Who it went to |
| Expired. Answered | **Ask.** Nothing says which outcome they show, so none is drawn | |
| Watched only | **Ask.** None is drawn. The page shows the mode, Shadow, in its place | What would have been decided |

What happened after sending is never rewritten. An unknown result stays unknown until it is read.

## Waiting on people

Three lists, each under its own name in the console's menu.

| List | What is in it |
| --- | --- |
| **Approvals** | Actions that need a named person's yes |
| **Held** | Actions stopped before anything was sent, and actions whose result isn't known |
| **Handoffs** | Requests we can't finish safely. Each goes to one named person who is allowed to finish it. The page says whether they have opened it. It lists no candidates, assigns nothing, and never says that the work was done |

## Held actions

From `console-held-action.v1` and `console-held-decision.v1` in open pull request 2055, and the page in 2056. Read those before building. They win over the drawing.

- **What it shows:** the exact action, the masked target, why it is held, the evidence, the advice and the four controls. The backend says which are offered. The page adds none.
- **Nothing sent yet:** Override and Refuse.
- **Sent, result unknown:** Re-check now and Record outcome. Never Override.
- **A control that isn't offered stays in view,** with the backend's reason beside it.
- **Every control opens a dialog** with the exact action and a fresh sign-in. Override, Refuse and Record outcome also ask for the person's own reason, which is required and holds no run of five digits.
- **Override isn't a bypass.** It asks for a fresh decision. The page never says the action went through because someone pressed it.
- **Re-check now** is read-only.
- **Record outcome** keeps what a person saw as that person's word. It is never shown as verified.
- **Who:** a person with the permission. Never the one who asked, and never an agent.

## Signing in

There are two kinds of people, and they never share a way in.

| | The company's own team | Everyone else in the company |
| --- | --- | --- |
| **Who** | Ops, developers, administrators, approvers, auditors | The people an agent acts for |
| **Uses** | The console, the sandbox, the developer portal | The principal's page |
| **Signs in with** | An account here, on the `account` screens. We run sign-in, sign-up, password recovery and sessions | The company's own sign-in. We never see that password, and the page has no sign-in screens |

- **"Sign in again"** before a yes, an export or a restart is a fresh sign-in. It counts for one thing only.
- **A yes shows who vouched for the person:** the company's own sign-in, or their account here. The company can ask for its own sign-in on any kind of action, and then an account here isn't enough. Vouching only says who somebody is. It never approves anything.
- **The one who answers is never the one who asked,** or the owner of the agent that asked. When that can't be shown, the yes isn't taken.
- **Never say** whether an address, a workspace or an invitation exists.
- **Signing in through the company's own provider** can stand beside the account later. It is never the only way in, and it isn't drawn.
- **On the principal's page,** there is no password, second step or recovery. Profile and security shows who they are, where they're signed in, and "This wasn't me", and links to the company's own page for the rest.
- **Times and limits,** such as how long a code lasts, are the founder's to set. Read them from settings, and have no value in the code.
- **The emergency stop** opens while signed out and doesn't depend on any sign-in.

## The three kinds of agent

| | Works for | Whose authority | What its page has to show |
| --- | --- | --- | --- |
| **Workforce** | Staff, or a service identity | That person's or that identity's | A named owner and a backup. When the owner's access ends, it stops acting alone at once |
| **Personal** | One person who connected it | That person's | The ceiling the company set. A person can make it tighter and never wider. The company can't see or manage a person's own agent |
| **Shared** | Many people, one at a time | Whoever is present | The attestation service, the independence test, and the six questions for each action |

**The six questions,** each with its own answer, never folded into one: who is this, are they here now, what may they do, what have they agreed to, do they want this exact change, and what does the company permit. A person being there never means that they agreed. A Shared agent acts alone only when all six are answered.

## On every size

One page for each screen, at every width. The logo, the stop and the one decision of a page are always within reach, and No and Yes stay the same size. `11-every-size.md` has the rules and the widths.

## Built to be changed

The founder asked for the words and the look to be easy to change later. So four things stay apart: what a screen does, the parts, the values, and the words. `12-changing-the-design.md` says where each one is, how to change it, and what a new look may not change.

## This folder and the product

- **Nothing here is imported.** Copy a value or a part into `ui/` and adapt it. `react-router`, `vite`, `@vitejs/plugin-react`, `pixelmatch` and `pngjs` never enter `ui/package.json`.
- **One set of parts.** Look for a pull request that has already brought the values and parts over, and build on it. Don't bring them over twice.
- **The website uses the same values.** Its colours, type and parts are the same files as here.
