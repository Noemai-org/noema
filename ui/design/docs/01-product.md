# The product, in the words the screens use

## What it is

Decurrent is infrastructure for consequential actions in enterprise software: changing a record in an ERP, a claims system, a health record, an identity directory. Any agent can propose an action. Decurrent decides, executes and verifies it. The probabilistic side is never given the power to act.

It is neutral across agents, models and systems of record. It isn't an agent, a model, a login provider or a payment product.

## The nine stages

Always in this order, always with these names. They are the stages of `console-action-detail.v1`. Every request shows all nine, also when it ended early: a stage that wasn't reached stays in the list and says why.

| Stage | What happens |
| --- | --- |
| Request | A signed request, taken in as data. It grants nothing |
| Understanding | Which agent, which person it acts for, and the one exact record and values |
| Evidence | The facts, read just now from the systems that own them |
| Decision | Fixed rules apply the policy |
| Approval | A person says yes, if the policy asks for one |
| Grant | One grant, for exactly this, used once |
| Action | Written down first, then sent once |
| Outcome | We read the system ourselves, through a separate connection |
| Proof | A receipt, signed by the parts that decided, sent and checked |

The square beside a stage is black when it is done, rust where a person is waited for, red where it ended, amber while a sent action isn't known, green when the read-back proved it, and empty when it wasn't reached. In a list, the same nine are nine small bars.

## How an action can stand

| State | Words on the screen | Colour |
| --- | --- | --- |
| `happened` | Verified: happened | green |
| `did-not-happen` | Verified: did not happen | red |
| `unknown` | Sent, result unknown | amber |
| `refused` | Refused, nothing sent | red |
| `waiting` | Waiting for a person's yes | rust |
| `in-progress` | In progress | grey |
| `handed-off` | Handed off, nothing sent | rust |
| `expired` | Expired, nothing sent | grey |
| `answered` | Answered, nothing to change | grey |
| `watched` | Watched only, nothing sent | grey |

Before the state, One action, a held action and a handoff also show what was decided: Execute, Refuse, Hold or Handoff. A list may say both at once, as in "Hold, systems disagree".

"Did not happen" is a proven result, not a failure of Decurrent. It is red because a change somebody counts on isn't there. The words always say which it is, so red alone never has to.

## How far an agent may go

Off, Read, Shadow, Assisted, Governed, in that order. Shadow decides and never sends. Assisted asks a person about every change. Governed acts alone inside the policy and the limits people set. A mode belongs to one operation in one system, never to an agent.

## How the screens speak

- Plain, short sentences. They say what happened, what didn't, and what the person can do.
- "We" is Decurrent. "Halden" is a made-up company.
- They say what isn't known, and what a check doesn't cover.
- They never say that harm was prevented, that a result is guaranteed, or that anything is certified.
- Public pages say what Decurrent is *built to* do. No proof has been published yet.

## The example that runs through everything

Shipment SH-2207 is on hold in a warehouse. The fulfilment agent asks to release it to Dock 4, for Ines Duarte. Three systems disagree about it, and Quality is the one that decides on inspections. Ines says yes on Decurrent's own page. The release is sent once, and the answer never comes back. For 30 seconds nobody knows. Then the warehouse itself shows the release.

Follow it: the sandbox (Run an action), Ines's page (A request for your yes), the console (One action), then receipt `rcp_7KwQ2mXc`. Every number and time is in `RELEASE` in `src/data/halden.ts`. On the console, now is 14:02 UTC on Tuesday 12 January 2027. A second example shows a result that is still not known: 1,200 valves, sent once to an ERP that went quiet, at `inv_5Nq8RvHz`.
