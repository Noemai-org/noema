# What the rules change in the design

The founder and the Architect settled these points on 30 December 2026, after the drawings were made. They win over the drawings. Each one counts for good once its decision record is committed, so read the committed record and the product design beside it first. If they say something else, they win over this page.

**No drawing has been taken out or redrawn.** Where a picture and this page disagree, this page wins. A screen marked "New drawing" waits for it, and the rest can be built.

**Everything in this folder is in scope now.** The console, the person's page, the sandbox and the developer portal are built together. None of them is put off.

## On every screen

| Rule | What to do |
| --- | --- |
| **No SYNTHETIC badge, label or word, on any screen** | None is drawn, so add none. Fixtures, tests, benchmark output and documents keep their labels. This replaces the badge that REQ-UI-005 asks for, once the record is committed |
| **The environment** | The console's menu says "Sandbox" under the company's name, not "Sandbox, made-up data". The backend sends the environment's name |
| **Four outcomes** | Every action shows one of EXECUTE, REFUSE, HOLD or HANDOFF. A hold also shows its reason, and whether to repeat the action or not. The table below matches them to the drawings |
| **Long numbers** | No text holds five digits in a row, and a space or a dash doesn't break the run. Amounts, dates and times come from their own fields. An order number arrives masked, as "•• 8842" |
| **People** | "You", or a masked reference. The names drawn are examples |
| **Roles** | The contract has three: ops, approver, audit. The six that are drawn are views of the same permissions, not six more rights |
| **Modes** | One for each capability, never one for an agent |
| **No access** | One answer for no access, wrong organisation and not found: "This is unavailable." It names nobody |
| **Words** | For our own work, don't write ticket, case, complaint, investigation, resolution, queue, unresolved or customer. Say principal, action, target, authority, evidence, effect, held action, handoff, person |

## Words that changed

`design/word-changes.json` holds every small change, such as "Unresolved" to "Held". `npm run words` and `npm run compare` read it, so they ask for the new word. A picture still shows the old one, and the picture check will mark that spot. One action already has them all.

## The four outcomes

The backend sends the outcome. The page never works it out.

| As drawn | Outcome | What else it shows |
| --- | --- | --- |
| Verified: happened | EXECUTE | Verified happened |
| Verified: did not happen | EXECUTE | Verified did not happen. Never counted as a success |
| Committed, not sent | EXECUTE | Not sent |
| Sent, result unknown | HOLD | "Do not repeat this action", and why it is held |
| Refused, nothing sent | REFUSE | The reason |
| Waiting for a person's yes | HOLD | What it waits for |
| A person outside has to do it | HANDOFF | Who may receive it |
| Watched only | **Ask.** It says what would have been decided, and never "done". Nothing says which outcome it shows | |

What happened after sending is never rewritten. An unknown result stays unknown until it is read.

## Screen by screen

| Screen | What changes | New drawing |
| --- | --- | --- |
| `console-action`, six states | Nine stages in place of ten steps: request, understanding, evidence, decision, approval, grant, action, outcome, proof. Finished stages fold to one line, and the one that stopped opens by itself | Yes |
| `sandbox-record`, `docs/01-product.md`, the part `Steps` | The same nine. The part takes its rows from the data, so only its names change | Yes, for the screen |
| `console-actions` | Four states aren't drawn: in progress, handed off, expired, answered with no action | Yes |
| `console-unresolved` | Two lists with their own names: Held, and Handoffs. With Approvals they make "Waiting on people" | Yes |
| `console-handoff` | No "Take it", and never two suppliers side by side. Show the action, the target, the reason, the evidence and who may receive it | Yes |
| `console-home` | The row about the two suppliers changes with `console-handoff`. The rest stands | Small |
| `console-settle` | Nearly right already. See "Held actions" | Small |
| A held action | Override and Refuse aren't drawn. See "Held actions" | Yes, new |
| `console-reauth`, `console-you`, `console-settings`, `console-setup` | Sign-in with their own account here, not with "Halden's sign-in". See "Signing in" | Yes |
| `console-noaccess` | One sentence for everything | Yes |
| `console-stop`, `console-lift`, `login-stop`, `console-approvals`, `console-approval` | A phone layout. These come first, then the rest | Yes |

The other screens can be built as drawn, with the rules above.

## Signing in

There are two kinds of people, and they never share a way in.

| | The company's own team | Everyone else in the company |
| --- | --- | --- |
| **Who** | Ops, developers, administrators, approvers, auditors | The people an agent acts for |
| **Uses** | The console, the sandbox, the developer portal | The person's page |
| **Signs in with** | An account here. We run sign-in, sign-up, password recovery and sessions | The company's own sign-in. We never see that password, and the page has no sign-in screens |

- **"Sign in again"** before a yes, an export or a restart is a fresh sign-in on that same account. It counts for one thing only.
- **Signing in through the company's own provider** can stand beside the account. It is never the only way in.
- **Never say** whether an address, a workspace or an organisation exists.
- **Times and limits,** such as how long a code lasts, are the founder's to set. Read them from settings, and have no value in the code.
- **The emergency stop** opens while signed out and doesn't depend on any sign-in.

The public sign-in page is with the website. The new sign-in, sign-up and recovery screens aren't drawn yet.

## Held actions

From `console-held-action.v1` and `console-held-decision.v1` in open pull request 2055, and the page in 2056. Read those before drawing or building anything.

- **What it shows:** the exact action, the masked target, why it is held, the evidence, the advice and the buttons the backend offers. The page adds none.
- **Before anything may have been sent:** Override and Refuse.
- **Sent, result unknown:** only "Re-check now" and "Record outcome". Never Override.
- **Every button opens a dialog** with the exact action, target, reason and evidence, and a box for the person's own reason. The reason is required and holds no run of five digits.
- **A button that isn't allowed stays visible,** switched off, with the backend's reason beside it.
- **Override isn't a bypass.** It asks for a fresh decision. The page never says the action went through because someone pressed it.
- **Who:** a person with the permission, after a fresh sign-in. Never the one who asked, and never an agent.

`console-settle` already does two of these. "Read it now" is Re-check now. "Record this" is Record outcome: it asks how the person knows, marks the answer "Reported by a person" and never shows it as verified. Its labels change to the two above.

## This folder and the product

- **Nothing here is imported.** Copy a value or a part into `ui/` and adapt it. `react-router`, `vite`, `@vitejs/plugin-react`, `pixelmatch` and `pngjs` never enter `ui/package.json`.
- **One set of parts.** Look for a pull request that has already brought the values and parts over, and build on it. Don't bring them over twice.
- **The website uses the same values.** Its colours, type and parts are the same files as here.
