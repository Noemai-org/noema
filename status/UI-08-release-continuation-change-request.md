# Change request · UI-08 · the release continuation needs one state-machine transition (plan §19)

Date: 2027-01-01 · Author: IO · Decision owner: the Architect · Status: PROPOSED (nothing here is adopted; no code changes the adopted specification)

## What is asked
Add ONE transition to `services/core/orchestrator/transitions.yaml` (PERD §28.2), and the PERD/SoT line it mirrors, in a new version file with a decision record (plan §19; the PERD is never edited in place):

`{from: BLOCKED_UNKNOWN, to: EVALUATING, on: "an operator's override of the hold, recorded (UI-08, O9); the fresh evaluation is a new decision, never the held one"}`

and the same line for `WAITING → EVALUATING` (the override is a triggering event of the hold) and for `ESCALATING` only if the Architect decides a held ESCALATE may be released (proposed: NOT, see below).

## Why
An operator can today record an override of a held action (`trust/held.Release`, `held_release`, migration 0244, merged through the held-action backend). The override releases nothing by itself: a release is spent once by a NEW Trust decision (INV-03, INV-17, AGENT-08). The adopted machine has no edge from the states a hold leaves an investigation in (`BLOCKED_UNKNOWN`, `WAITING`, `ESCALATING`) to `EVALUATING` on an override: `BLOCKED_UNKNOWN → EVALUATING` is a timer, at most 2 times; `WAITING → EVALUATING` is a timer or a triggering event the wait itself defines. Without the edge, the override is recorded and nothing follows it.

## Why it is the safer reading
- The edge goes to EVALUATING only; it never goes to PLANNED. A grant still comes from Trust's own path for an ALLOW, once (INV-03, INV-17).
- The fresh evaluation runs with no model on the path (INV-01) and `trust/held.Release` refuses a release when the fresh evaluation still finds a prohibition or contradictory authoritative evidence, whatever the override says (tested: `trust/held/release_test.go`).
- The override is bound to one hold, one version and one operator who is not the requester, and is spent once (`held_release` primary key and trigger).
- `ESCALATING` is excluded in the proposal: an escalation is already a human's, and a release of it would be a second decision about the same handoff (A1882).

## What I built, and what waits on this ruling
Built and merged or open: the release rules, the stores, the decision route, the step-up, the console route and page (noema#2062, noema#2063).
Not built, because it would need the edge: `cmd/core/held_continue.go` (after an override commits, the write runner takes the investigation to `EVALUATING`, Trust evaluates fresh, `Release` is called with the findings, and the fresh `DECISION_MADE` names the override's event). The recorder's next minor (the `DECISION_MADE` payload naming the override) goes with it.

## What I will build the day the edge is adopted (test first)
1. `orchestrator.Table` accepts the edge; the machine test lists it.
2. `confirmationContinuation`'s twin for an override: reads the hold's investigation under the orchestrator's own login, refuses when the state is not one the table allows, and otherwise runs the fresh evaluation as the requester's recorded session (never the operator's, INV-12).
3. Record events asserted: `HOLD_DECISION_RECORDED` (the override), the fresh `DECISION_MADE`, `HOLD_RELEASED`; no grant without an ALLOW.
4. Faults: a crash after the override and before the evaluation (the override stays unspent, the continuation is retried once by the sweep, never twice), a second override of the same hold (refused), the operator is the requester (refused), the fresh evaluation still refuses (the hold stays).

## "Check again" on an unknown outcome
Needs a governed re-read in the core (there is none). It is a different request: a read-only re-evaluation of an outcome after dispatch, and a post-dispatch unknown is a HOLD "do not repeat" (standing rule). I propose it as its own change request after this one, not as part of it.

## What I did not do
I did not add the edge, change `transitions.yaml`, or build a component that calls a transition the adopted machine refuses (AGENT-03, AGENT-27).
