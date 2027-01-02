# Change request · UI-08 · "Check again": a governed re-read of an outcome that is unknown (plan §19)

Date: 2027-01-02 · Author: IO · Decision owner: the Architect · Status: PROPOSED (written on the Architect's R22: "Check again is a separate change request, approved for writing now"). Nothing here is adopted; no code reads an outcome again.

## What is asked
One new read-only core operation, and the console control that calls it: **re-check the outcome of one action whose result is unknown.** It asks the qualified connector for the target's current state through the same read the Outcome power uses, and Outcome evaluates it, as it does for any verification.

## Why
A hold whose execution state is `SENT_RESULT_UNKNOWN` takes, by O9, only two decisions: a re-check and a recorded outcome (`held_decision`, migration 0243; never an override or a refusal, INV-07). The console offers the re-check control and the route accepts the decision, but the core has no governed re-read behind it: the decision is recorded and nothing reads the target. An operator is told "checking again" and nothing checks.

## The rule (proposed)
1. **A read, never a write.** The re-check uses the connector's read capability only. It never dispatches, never retries the write and never takes a grant (INV-03, AGENT-08). "Do not repeat" stays the advice on the hold (BD-10).
2. **Outcome decides, not the operator.** The result is an `OUTCOME_VERDICT` from Outcome on the re-read evidence (INV-04, AGENT-21): ACHIEVED, NOT_ACHIEVED or UNKNOWN again. The operator's decision is the request, not the verdict. An HTTP 200 or a connector's own "ok" is not an outcome (AGENT-21).
3. **Bounded.** One re-check for each request of the operator, each with its own fresh sign-in bound to it (not a fresh three-part one, as the route already has it), at most one in flight for a hold, and none after the hold's maximum age (60 minutes, approved). The count of re-checks for a hold is a config field with no default in code (AGENT-16). R34 recommends 3 for each hold, inside the 60-minute age: a Founder value, so the field is named here and the recommendation is not written into code or into a default.
4. **The Record.** `HOLD_DECISION_RECORDED` (the re-check request, as built) and then the verdict event Outcome already writes. No new event type. The console shows only what the Record holds.
5. **A timeout or silence is UNKNOWN** (INV-07): it is a re-check that found nothing, and the hold stays.

## What it is not
- Not a retry of the action; not an override; not a second status source. BO2 reads the hold and handoff Record events for the agent status route and callback; this adds no event shape.
- Not a change to the state machine: the investigation's state is not moved by a re-check.

## Tests I will write the day it is adopted (test first)
1. A re-check of an unknown hold reads the target once and writes exactly one verdict event; the write capability is never called (the connector's write is counted: zero).
2. The read answers ACHIEVED: the hold is not released by it; it is a fact on the Record that an operator then sees, and the next decision is the operator's (a recorded outcome).
3. The read times out: the verdict is UNKNOWN, the hold stays, nothing is retried.
4. A second re-check while one is in flight is refused; one after the maximum age is refused; one past the configured count is refused.
5. The wrong tenant, the wrong operator (the maker) and a stale hold version are refused and write nothing.
6. A crash between the request and the read leaves the request recorded and the read to be made once by the sweep, never twice.

## Needs
- The Architect: adopt or refuse the five rules above.
- The Founder: the count of re-checks for one hold (a config field, no default; R34 recommends 3).
