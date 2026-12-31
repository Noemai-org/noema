# The product, in the words the screens use

## What it is

Decurrent is infrastructure for consequential actions in enterprise software: changing a record in an ERP, a claims system, a health record, an identity directory. Any agent can propose an action. Decurrent decides, executes and verifies it. The probabilistic side is never given the power to act.

It is neutral across agents, models and systems of record. It isn't an agent, a model, a login provider or a payment product.

## The ten steps

**The contract has nine stages, and it wins.** The names below are the ones drawn. `10-what-the-rules-change.md` has the nine.

Always in this order, always with these names.

| Step | What happens | Bar |
| --- | --- | --- |
| Request | Taken in as data. It grants nothing | grey |
| Identity | Which agent, and which person it asks for | grey |
| Target | The exact record, not a guess | grey |
| Decision | Fixed rules apply the policy | grey |
| Confirm | A person says yes, if the policy asks for one | grey |
| Grant | One permission, for exactly this, used once | grey |
| Commit | Written down before anything is sent | black |
| Dispatch | Sent once | black |
| Verify | We read the system ourselves, on a separate account | rust |
| Receipt | Signed, and anyone can check it | rust |

A refusal turns its step's bar red. A result nobody knows turns Verify amber.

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

The first five are the ones the public pages explain. "Did not happen" is not an error: it's a verified result, so it is never red. Red means refused, or stop.

## How far an agent may go

OFF, READ, SHADOW, ASSISTED, GOVERNED, in that order and in capitals. SHADOW decides and never sends. ASSISTED asks a person about every change. GOVERNED acts alone inside limits people set.

## How the screens speak

- Plain, short sentences. They say what happened, what didn't, and what the person can do.
- "We" is Decurrent. "Halden" is the made-up customer.
- They say what isn't known, and what a check doesn't cover.
- They never say that harm was prevented, that a result is guaranteed, or that anything is certified.
- Public pages say what Decurrent is *built to* do. No proof has been published yet.

## The example that runs through everything

An agent asks for 1,200 valves for Plant 2, for a buyer called Tomas. The ERP goes quiet, so for ten minutes nobody knows. The second read finds the order.

Follow it: sandbox (Run an action), Tomas's page (A request for your yes), console (One action), receipt 7F2C 0941, then support case CASE-0118. Every number and time is in `VALVES_ORDER` in `src/data/halden.ts`. On the console, now is 14:01 on Tuesday 29 December 2026, in Lagos.
