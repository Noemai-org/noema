# What the screens could read

Read on 30 December 2026 from this repository: `main` at `0a18483`, and open pull requests 1685 at `bf77ede` and 2055 at `ff4c05b`. These are matches from names, fields and notes. Nothing was run, and the people who wrote the contracts weren't asked. The contracts win.

**In short:** the console has the most behind it, and it is in the open pull request. The principal's page has a start. The sandbox and the developer portal have pieces to draw on and no service or page of their own.

## The console

The `contracts/schemas/console-*.v1.json` call themselves provisional. The routes are in `docs/design/operator-console.md`, section 7. Pull request 1685, which brought them, has merged since this was read.

| Screens here | Contract | What the design shows that it doesn't carry |
| --- | --- | --- |
| Every page: name, person, status, stop | `console-session.v1` | |
| `console-home` | `console-dashboard.v1` | How many passed each of the nine stages, what each agent may do, and how many results each system read back |
| `console-actions` | `console-actions-list.v1` | |
| `console-action` | `console-action-detail.v1` | Asked, decided and found, field by field. The names of people |
| `console-approvals`, `console-approval` | `console-approvals-list.v1`, `approval-packet-view.v1`, `confirmation-answer.v1` | Today's value beside the new one. The agent's own note |
| `console-handoffs`, `console-handoff` | `console-handoff-list.v1` | Who it went to, and when they were told. The contract says only waiting to be opened, or opened |
| `console-held`, `console-held-action` | `check_again` in `console-action-detail.v1`, and `console-held-action.v1`, `console-held-decision.v1` and `console-held-result.v1` in pull request 2055 | The table of what was read, and when. That pull request says the core's side isn't built yet |
| `console-agent`, `console-readiness` | `console-capabilities.v1`, `console-mode-preview.v1`, `console-mode-change-result.v1` | Nothing: both show the mode for each action in a system |
| `console-measures` | `console-analytics.v1`, `console-measure.v1`, `console-definitions.v1` | |
| `console-health` | `console-health.v1` | |
| `console-stop`, `console-lift` | `console-action-start.v1`, `console-action-result.v1`, and the stop in `console-session.v1` | What each part answered |

**No contract found for:** `console-agents` and `console-register` (agents are a file for each tenant today, `agent-key-list.v1`), `console-publishers`, `console-publisher`, `console-agent-personal`, `console-agent-shared`, `console-allowed`, `console-catalogue`, `console-operation`, `console-attack`, `console-check`, `console-pack`, `console-scorecard`, `console-policy`, `console-draft`, `console-limits`, `console-systems`, `console-system`, `console-receipts`, `console-receipt`, `console-export`, `console-settings`, `console-setup`, `console-retention`, `console-log`, `console-access`, `console-search`, `console-you`, the eight `account` screens, and `login-stop`, the stop that opens while signed out.

## The principal's page

| Screens here | What exists on `main` | What is missing |
| --- | --- | --- |
| `person-confirm` | `POST /v1/confirmations/{id}` with `confirmation-answer.v1`. An end user can answer only a request whose approver is `SELF`. The confirmation card in `overlay-card.v1` is the nearest view | Whether it can be undone, and today's value beside the new one |
| `person-after` | `GET /v1/investigations/{id}`, the conversation's events, `customer-answer.v1` | "Sent" and "found" as two separate things |
| `person-alone` (let an agent act without asking each time), `person-agents`, `person-connect` | Delegations in `agent-key-list.v1`, a file for each tenant that an operator mounts | Any way for a person to give, see or take back one |
| `person-home`, `person-activity`, `person-receipt`, `person-report` | Nothing found | A list of one person's own requests and actions, their receipts, and a way to pause their agents and report something |

The present page in `ui/` is an overlay inside a host's app, and the host supplies the session. The design is a page of its own.

## The sandbox

No sandbox service was found. The requests and replies on "Run an action" pass the schemas on `main`. What a service could draw on: the made-up companies in `synthetic/`, the `SYNTHETIC` tenant class, the fault plans under `benchmark/fault_plans/` for "Break it", and `action-proposal.v1` with `proposal-reply.v1` for "Run an action". Those faults exist only in the benchmark and test profiles, and `AGENTS.md` keeps them there. Keys a person makes themselves (`sandbox-keys`) don't fit today's rule that keys are files with no route.

## The developer portal

No portal was found. Its requests and replies were written from `contracts/schemas` on `main` on 2 January 2027, and every sample was checked against them. What isn't built yet says so on the page. What the pages could be kept up from:

| Screens here | Source on `main` |
| --- | --- |
| `docs-connector` | `docs/connectors/guide.md` and `services/core/platform/connectorsdk` |
| `docs-api` | `contracts/v1-public-surface.json` and `docs/api/v1-compatibility.md` |
| `docs-contract`, `docs-signing` | The operation contracts and the signed-request rules in `contracts/schemas` |
| `docs-reasons` | `contracts/schemas/errors.v5.json` and the reason catalogues in the packs |
| `docs-unknown`, `docs-concept` | `outcome-verdict.v1`, `enums.v5` |
| `docs-verify` | `services/core/cmd/record-verify`, which is a job that reads the database. The page describes a check anyone can run on a receipt, and that wasn't found |
| `docs-mcp` | Nothing on `main`. The page says planned and not tested. Keep it so |
| `docs-schemas` | `contracts/schemas` and the must-pass and must-fail examples beside them |
| `docs-packs`, `docs-mappings` | The packs in `packs/` and their validator. The pages follow the ten sections a pack has to fill |
| `docs-qualify`, `docs-matrix` | The connector conformance tests |
| `docs-debugger`, `docs-signin`, `docs-release`, `docs-readiness`, `docs-test` | Nothing found that answers a person. The results on them are examples |
| `docs-quickstart`, `docs-recipe`, `docs-changelog`, `docs-search` | Nothing found. The commands on them are examples |

## The rule for reading

A screen never reads a backend type. One file per kind of thing turns what the backend sends into the types in `src/data/types.ts`. The screens don't change.

## A first proposal for the state

| The backend says | The screen shows |
| --- | --- |
| `VERIFIED_RESOLVED`, or verdict `ACHIEVED` | Verified: happened |
| `NOT_ACHIEVED` | Verified: did not happen |
| `OUTCOME_UNKNOWN`. Also verdict `UNKNOWN` or `PENDING_EXTERNAL`, or execution `DISPATCHED` or `ACKNOWLEDGED` with no verdict | Sent, result unknown |
| `REFUSED`, or decision `REJECT` | Refused, nothing sent |
| `IN_PROGRESS` | In progress |
| `HANDED_OFF` | Handed off, nothing sent |
| `EXPIRED` | Expired, nothing sent |
| `ANSWERED_NO_ACTION` | Answered, nothing to change |
| A held action whose `execution_state` is `NOT_SENT` or `NOT_COMMITTED` | Hold, and why it is held. The top of a held action says that nothing was sent |
| `WAITING_FOR_A_PERSON`, or decision `CONFIRM`, `CLARIFY` or `ESCALATE` | Waiting for a person's yes |
| Decision `WAIT` or `UNKNOWN` | Not drawn. Ask |
| Verdict `PARTIALLY_ACHIEVED` or `COMPENSATED` | Not drawn. Ask. Never show either as "happened" |
| Execution `REJECTED_BY_TARGET`, `REJECTED_STALE_VERSION` or `FAILED_TERMINAL` | Not drawn. Ask. Something was sent, so "nothing sent" would be wrong |

`ACKNOWLEDGED` means the system answered. It never makes a screen green.

## Before a screen touches real data

- **Yes and No become real acts.** On the made-up pages an answer is a link, so opening an address looks like a yes. With real data an answer is sent once, and the next page opens only from what came back. The same goes for stop, lift, block, override, refuse and record.
- The console names no environment beside the company. If it ever has to, the backend sends the name. No screen shows the `SYNTHETIC` badge that the present pages have: `10-what-the-rules-ask.md`.
- Masked numbers arrive masked.
- An unreadable or half-finished answer shows what is missing. `console-home--partial` is the pattern.
