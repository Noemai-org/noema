# ING-21 · agent follow-ups and agent status (Architect ruling of 1 Jan 2027, items 2 to 5)

## Session 2027-01-01 · BO2

### AGENTS §3a audit: what `main` already satisfies, and what is missing

| Item | What `main` has | Missing |
|---|---|---|
| Follow-up by reference for an agent (ruling 2) | `understanding/resume.Resolver.Open` for a customer session (`resume.go`); REQ-INP-004 tests in `resume_test.go`. | Built here: `OpenForAgent` (owner = tenant, principal and `principal.agent_id`), `agent_test.go` (7 tests). Not wired: no route takes a reference from an agent yet (see below). |
| Pull route (ruling 3a) | `GET /v1/proposals/{proposal_id}` exists (`cmd/core/wire_proposals_run.go`), reads the verified Record of the proposal's own correlation (`proposalView`, `wire_proposals_view.go:56`), replies `proposal-reply.v1` with `progress` in {RECEIVED, DECIDED_NO_ACTION, AWAITING_CONFIRMATION, EXECUTION_STARTED, NOT_EXECUTED, EFFECT_CONFIRMED, EFFECT_NOT_ESTABLISHED} and a coarse decision view. It is template-built from Record rows and carries no reason code. | The four-outcome vocabulary (EXECUTE, REFUSE, HOLD, HANDOFF) and the hold state (awaiting, released, refused, expired) are not in `proposal-reply.v1`; that is a new contract version (AGENT-15). A rate limit on the route, as a config field with no default, is not present. |
| Hold and handoff Record events (ruling 3) | `HANDOFF_OPENED` in `record-event.v4` to `v6` (EXE-18). `modegate/hold.go` writes a hold of a governed write that runs ASSISTED (a different thing: a mode downgrade). | No Record event for a held action (awaiting, released, refused, expired) exists in `record-event.v4`, `v5` or `v6` on `main`, and none on the IO or G2 branches I could read (`git grep` for hold event names across `origin/*IO-*`, `*G2-*`, `*hold*` found none). The ruling says to read IO's and G2's events; they are not there to read. |
| Tenant `outcome.updated` callback (ruling 3b) | The contract `outcome-updated.v1` (event_type const `outcome.updated`, `verdict` only, signed, `event_id`) and the URL guard `platform/egress`. | The deliverer is not built: `outcome/callbacks` is an empty package (`doc.go` only). There is no "existing callback" to add event types to. Held and handed-off event types need `outcome-updated.v2`, and the deliverer (at-least-once, signed, retry budget and timeout as config fields with no default) needs to be built first. |
| Hold max age (60 minutes) | none found | Not a value I may choose; it is the Founder's (config field with no default). |

### What is built and what waits

- Built (this PR): `OpenForAgent` and its tests; mutants: agent comparison removed fails three tests; no-agent guard removed fails one.
- Wiring waits: the proposal request has no field that carries an `inv_` reference, so no route can call `OpenForAgent` without a contract change to the request (AGENT-15). Needs a decision on the field (proposed: `follows` on the proposal request, a new major of `action-proposal`, which is pinned).
- Parked, in one line each: **needs Founder**: the hold's Record event types and their owner (IO or G2) before the status read can read them; the 60-minute max age, the callback retry budget and timeout, and the poll-rate limit on the read route as config values; `outcome-updated.v2`'s held and handed-off event types.
- [OPEN] entry for per-agent push endpoints, default "pull plus the tenant callback", is to be added to `docs/open-decisions.md` in the `docs` repository (this repository does not hold it).

### Tests the ruling names, and where each is

| Test | Status |
|---|---|
| owner follows up; another agent gets not-found and a security event; cross-tenant is not found | built: `agent_test.go` |
| no notification before its Record event; a retry after a timeout carries the same `event_id`; a hold that expires produces one expired notice; another tenant's agent never reads the status; a reason text never appears | not built: the hold events and the deliverer do not exist (table above) |

## Pre-work for the next agent
- Exact next step: decide where the hold events are defined (IO or G2 on `main`), then add `outcome-updated.v2` and the deliverer with no default for budget and timeout.
- Do not touch: the branches of IO and G2 (A771); `integ/gw1`.
