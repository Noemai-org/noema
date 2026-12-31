# Building beside the system

Read on 30 December 2026: this repository's `main` at `0a18483`, open pull request 1685, "Operator console", at `bf77ede`, and the held-action pull requests that build on it, 2055 to 2063. Nothing was run or changed. Pull request 1685 has since merged, so the console is on `main`. The repository's rules and its Architect's rulings win over this page.

## Where this goes

The console, the person's page, the sandbox and the developer portal belong in this repository, because the capabilities they need are here. That still needs its decision record (`AGENTS.md` section 2).

`ui/design` was chosen because nothing on `main` or in an open pull request uses that path.

## Settle these first

1. **A task.** The console is UI-08. The sandbox, the developer portal and the person's page get their IDs with the decision record. A pull request here needs a task ID, a PERD requirement and a SoT ID.
2. **One console, not two.** Pull request 1685 has seven screens on real contracts, in a plain look. The design is a new look and more screens. It shouldn't become a second console.
3. **Packages.** The parts here use `react-router` for links and CSS modules for styles. `ui/` is built with esbuild and has neither. **Settled:** the parts are adapted, and no package from here enters `ui/`.
4. **Scope.** The person's page, the sandbox and the portal are more than the console that is planned. **Settled:** the founder ruled on 30 December 2026 that all of them are built now, together.

## Where the design and the contracts disagree

**Settled on 30 December 2026: the contracts and rules win on every line below.** `10-what-the-rules-change.md` says what that means for each screen. It counts once the decision record is committed.

None of these is a mistake to fix quietly. 
| | The design | The contracts, or the rules |
| --- | --- | --- |
| One action | Ten steps: request, identity, target, decision, confirm, grant, commit, dispatch, verify, receipt | Exactly nine stages: request, understanding, evidence, decision, approval, grant, action, outcome, proof |
| Choose the right one | Shows two suppliers side by side and lets a person choose | No candidate is ever listed in a handoff |
| Take it | Puts a person's name on the work | No assignment exists |
| A held action | Has no Override, Refuse, Re-check now or Record outcome. The nearest screens are `console-handoff` and `console-settle` | Pull requests 2055 to 2063 add all four |
| People | Named: Tomas Lindqvist, Amara Oyelaran | "You", or a masked reference |
| Stop everything | Shows what each part answered | The switch is on or off, with a time and a count of scoped brakes |
| Roles | Six, from Administrator to Auditor | Three: ops, approver, audit |
| Long numbers | Order 4500 8842 is shown whole | No text may hold five digits in a row, and spaces and dashes don't break the run |
| Modes | Shown on the agent, and on Readiness for one of its actions | One for each capability and segment |
| States | Seven | Nine, four of them not drawn: in progress, handed off, expired, answered with no action |
| No access | Names the people who hold the right | One answer for no access, wrong company and not found, so that it gives nothing away |
| Small screens | Drawn 1440 wide only | The stop and the approvals have to work on a phone |

The ten steps also show on the public website and in the developer portal.

## Closest matches

From names and comments, not from running anything.

| Their screen | Closest here |
| --- | --- |
| Dashboard | `console-home` |
| Actions | `console-actions`, `console-action` |
| Approvals | `console-approvals`, `console-approval` |
| Handoffs | `console-unresolved`, `console-handoff` |
| Capabilities | `console-agent`, `console-readiness` |
| Analytics | `console-measures` |
| Health | `console-health` |
| The stop, on every page | `console-stop`, `console-lift` |

`07-contracts.md` goes screen by screen.

## What stays with the website

| Screens | Why | What they need from here |
| --- | --- | --- |
| Sign-in: `login`, `login-org`, `login-code`, `login-person` | They open before anyone is signed in, from the public site | The accounts, which are built here: `10-what-the-rules-change.md`, "Signing in". The pages are redrawn |
| Get started: six `start` screens | The public way in | Making a sandbox, once there is one |
| Book a demo: two `book` screens | A form on the public site | Nothing |
| Support: seven `support` screens | Public help, status and security pages | Nothing. The three case screens aren't built |

Links from these screens to those (`support-home`, `support-new`, `login`, `start-pick`, `web-home`, `web-trust`) leave this repository. Their addresses come from settings, not from code.

The emergency stop, `login-stop`, is here and not with sign-in. It has to work when sign-in doesn't.

## A safe first step

Bring over the look before any new screen: the values in `src/styles/tokens.css`, the typefaces and the parts, applied to the seven screens that already read real contracts. `ui/` keeps one tokens file, so the values go into it. Then One action, with the nine stages.
