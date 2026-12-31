# The product, in the words the screens use

## What it is

Decurrent is infrastructure for consequential actions in enterprise software: changing a record in an ERP, a claims system, a health record, an identity directory. Any agent can propose an action. Decurrent decides, executes and verifies it. The probabilistic side is never given the power to act.

It is neutral across agents, models and systems of record. It isn't an agent, a model, a login provider or a payment product.

## The nine stages

Always in this order, always with these names. They are the stages of `console-action-detail.v1`.

| Stage | What happens | Bar |
| --- | --- | --- |
| Request | Taken in as data. It grants nothing | grey |
| Understanding | Which agent, which person it asks for, and the one exact record | grey |
| Evidence | The facts, read just now | grey |
| Decision | Fixed rules apply the policy | grey |
| Approval | A person says yes, if the policy asks for one | grey |
| Grant | One permission, for exactly this, used once | grey |
| Action | Written down first, then sent once | black |
| Outcome | We read the system ourselves, on a separate account | rust |
| Proof | Signed, and anyone can check it | rust |

A refusal turns its stage's bar red. A result nobody knows turns Outcome amber. A stage that doesn't apply, or wasn't reached, is named in one sentence under the list.

## How an action can stand

| State | Words on the screen | Colour |
| --- | --- | --- |
| `happened` | Verified: happened | green |
| `did-not-happen` | Verified: did not happen | black outline |
| `unknown` | Sent, result unknown | amber |
| `refused` | Refused, nothing sent | red |
| `waiting` | Waiting for a person | outline |
| `watched` | Watched only, nothing sent | grey |
| `committed` | Committed, not sent | grey |
| `held` | Held, nothing sent | amber |
| `in-progress` | In progress | grey |
| `handed-off` | Handed off, nothing sent | outline |
| `expired` | Expired, nothing sent | grey |
| `answered` | Answered, nothing to change | grey |

Beside the state, One action, a held action and a handoff also show what was decided: EXECUTE, REFUSE, HOLD or HANDOFF.

The first five are the ones the public pages explain. "Did not happen" is not an error: it's a verified result, so it is never red. Red means refused, or stop.

## How far an agent may go

OFF, READ, SHADOW, ASSISTED, GOVERNED, in that order and in capitals. SHADOW decides and never sends. ASSISTED asks a person about every change. GOVERNED acts alone inside limits people set. A mode belongs to one action in one system, never to an agent.

## How the screens speak

- Plain, short sentences. They say what happened, what didn't, and what the person can do.
- "We" is Decurrent. "Halden" is a made-up company.
- They say what isn't known, and what a check doesn't cover.
- They never say that harm was prevented, that a result is guaranteed, or that anything is certified.
- Public pages say what Decurrent is *built to* do. No proof has been published yet.

## The example that runs through everything

An agent asks for 1,200 valves for Plant 2, for a buyer called Tomas. The ERP goes quiet, so for ten minutes nobody knows. The second read finds the order.

Follow it: sandbox (Run an action), Tomas's page (A request for your yes), console (One action), then receipt 7F2C 0941. Every number and time is in `VALVES_ORDER` in `src/data/halden.ts`. On the console, now is 14:01 on Tuesday 29 December 2026, in Lagos.
