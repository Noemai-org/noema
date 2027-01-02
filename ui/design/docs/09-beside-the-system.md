# Building beside the system

Read on 30 December 2026: this repository's `main` at `0a18483`, open pull request 1685, "Operator console", at `bf77ede`, and the held-action pull requests that build on it, 2055 to 2063. Nothing was run or changed. Pull request 1685 has since merged, so the console is on `main`. The repository's rules and its Architect's rulings win over this page.

## Where this goes

The console, the principal's page, the sandbox and the developer portal belong in this repository, because the capabilities they need are here. That still needs its decision record (`AGENTS.md` section 2).

`ui/design` was chosen because nothing on `main` or in an open pull request uses that path.

## Settle these first

1. **A task.** The console is UI-08. The accounts, the sandbox, the developer portal and the principal's page get their IDs with the decision record. A pull request here needs a task ID, a PERD requirement and a SoT ID.
2. **One console, not two.** Pull request 1685 has seven screens on real contracts, in a plain look. The design is a new look and more screens. It shouldn't become a second console.
3. **Packages.** The parts here use `react-router` for links. `ui/` is built with esbuild and doesn't have it. The styles are plain CSS with one set of classes, so they carry over as they are. **Settled:** the parts are adapted, and no package from here enters `ui/`.
4. **Scope.** The principal's page, the sandbox and the portal are more than the console that is planned. **Settled:** the founder ruled on 30 December 2026 that all of them are built now, together, with the team's accounts.

## Where the design and the contracts disagree

The first version of these drawings disagreed with the contracts on eleven points. The contracts won, and the screens were redrawn on 31 December 2026: nine stages, all nine states, no list of candidates, no "Take it", the four held-action controls, a mode for each action, one answer for no access, no long numbers, and a page that fits every width. `10-what-the-rules-ask.md` has each rule.

Five are left, and none is a mistake to fix quietly. The last three came with the pages drawn on 2 January 2027.

| | The design | The contracts, or the rules |
| --- | --- | --- |
| People | Named: Ines Duarte, Tomas Lindqvist, Amara Oyelaran | "You", or a masked reference |
| Stop everything | Shows what each part answered | The switch is on or off, with a time and a count of scoped brakes |
| Roles | Six: Administrator, Security reviewer, Risk owner, Operator, Approver and Auditor, and a few powers held by name | Three: ops, approver, audit |
| Decision words in a reply | The screens say Execute, Refuse, Hold or Handoff. The samples in the portal and the sandbox show the words the contract has today | `ALLOW`, `REJECT`, `CONFIRM`, `CLARIFY`, `WAIT`, `UNKNOWN`, `ESCALATE`. `docs-changelog` says that four words are coming, as an example |
| Times with seconds | Written whole, as 09:41:54 | The check for long numbers in `ui/src/privacy.ts` also stops on a time with seconds. Times need their own field there, or a form without seconds |

## Closest matches

From names and comments, not from running anything.

| Their screen | Closest here |
| --- | --- |
| Dashboard | `console-home` |
| Actions | `console-actions`, `console-action` |
| Approvals | `console-approvals`, `console-approval` |
| Handoffs | `console-held`, `console-handoffs`, `console-handoff` |
| Capabilities | `console-agent`, `console-readiness`, `console-catalogue` |
| Analytics | `console-measures` |
| Health | `console-health` |
| The stop, on every page | `console-stop`, `console-lift` |

`07-contracts.md` goes screen by screen.

## What stays with the website

| Screens | Why | What they need from here |
| --- | --- | --- |
| The public sign-in page: `login`, `login-person`, `login-org` | They open from the public site | `login` leads to `account-signin`, `account-signup` and `account-recover` here. The other two are for people who only say yes, and lead to the principal's page |
| Get started: six `start` screens | The public way in | Making a sandbox, once there is one |
| Book a demo: two `book` screens | A form on the public site | Nothing |
| Support: four `support` screens | Public help, status and security pages | Links to a held action, the docs and the emergency stop |

Links from these screens to those (`support-home`, `support-security`, `start-pick`, `web-home`, `web-trust`) leave this repository. Their addresses come from settings, not from code.

The emergency stop, `login-stop`, is here and not with sign-in. It has to work when sign-in doesn't.

## A safe first step

Bring over the look before any new screen: `tokens.css`, `base.css` and `parts.css` in `src/styles`, the typefaces and the parts, applied to the seven screens that already read real contracts. `ui/` keeps one tokens file, so the values go into it. Then One action.
