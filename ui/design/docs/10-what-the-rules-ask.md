# What the rules ask of every screen

The founder and the Architect settled these points on 30 and 31 December 2026. The screens in this folder were redrawn on 31 December to follow them, so the pictures, the layouts, the words and this page now say the same thing. If you find a place where they don't, this page wins: say where it is.

Each point counts for good once its decision record is committed. Read the committed record and the product design beside it first. If they say something else, they win over this page.

**Everything in this folder is in scope now.** The accounts, the console, the person's page, the sandbox and the developer portal are built together. None of them is put off.

## On every screen

| Rule | What it means |
| --- | --- |
| **No SYNTHETIC badge, label or word, on any screen** | Fixtures, tests, benchmark output and documents keep their labels. This replaces the badge that REQ-UI-005 asks for, once the record is committed |
| **The environment** | The console's menu says "Sandbox" under the company's name, and nothing more. The backend sends the environment's name |
| **Four outcomes** | EXECUTE, REFUSE, HOLD or HANDOFF, beside the state. A hold also says why, and whether to repeat the action |
| **Long numbers** | No text holds five digits in a row, and a space or a dash doesn't break the run. Amounts, dates and times come from their own fields. An order number arrives masked, as "•• 8842" |
| **People** | "You", or a masked reference. The names drawn are examples |
| **Roles** | Three: ops, approver, audit. The screens say Operations, Approver and Audit. A view changes what someone sees first, and never what they can do |
| **Modes** | One for each action in a system, never one for an agent |
| **No access** | One answer for no access, wrong company and not found, the same on every surface: "There's nothing here for you to open". It names nobody |
| **Words** | For our own work, don't write ticket, case, complaint, investigation, resolution, queue, unresolved or customer. Say waiting on people, held, handoff, person, principal, action, target, authority, evidence, effect |

## The four outcomes

The backend sends the outcome. The page never works it out.

| State on the screen | Outcome | What else it shows |
| --- | --- | --- |
| Verified: happened | EXECUTE | |
| Verified: did not happen | EXECUTE | Never counted as a success |
| In progress. Committed, not sent | EXECUTE | |
| Sent, result unknown | HOLD | "Do not repeat this action", and what is being read |
| Held, nothing sent | HOLD | Why it is held |
| Waiting for a person | HOLD | Who has to answer |
| Refused, nothing sent | REFUSE | The reason |
| Handed off, nothing sent | HANDOFF | Who it went to |
| Expired. Answered. Watched only | **Ask.** Nothing says which outcome they show, so none is drawn | |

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
| **Uses** | The console, the sandbox, the developer portal | The person's page |
| **Signs in with** | An account here, on the `account` screens. We run sign-in, sign-up, password recovery and sessions | The company's own sign-in. We never see that password, and the page has no sign-in screens |

- **"Sign in again"** before a yes, an export or a restart is a fresh sign-in on that same account. It counts for one thing only.
- **Never say** whether an address, a workspace or an invitation exists.
- **Signing in through the company's own provider** can stand beside the account later. It is never the only way in, and it isn't drawn.
- **Times and limits,** such as how long a code lasts, are the founder's to set. Read them from settings, and have no value in the code.
- **The emergency stop** opens while signed out and doesn't depend on any sign-in.

## On a phone

The stop, starting again, signing in again, the approvals, the emergency stop and one request on the person's page are drawn at 390 wide. The press that matters stays at the bottom. No and Yes stay the same size. `06-not-designed.md` has proposals for the rest.

## Built to be changed

The founder asked for the words and the look to be easy to change later. So keep three things apart: the words of a surface in one file, the look in the values of `src/styles`, and what a screen does in code that draws nothing. `CLAUDE.md` says how.

## This folder and the product

- **Nothing here is imported.** Copy a value or a part into `ui/` and adapt it. `react-router`, `vite`, `@vitejs/plugin-react`, `pixelmatch` and `pngjs` never enter `ui/package.json`.
- **One set of parts.** Look for a pull request that has already brought the values and parts over, and build on it. Don't bring them over twice.
- **The website uses the same values.** Its colours, type and parts are the same files as here.
