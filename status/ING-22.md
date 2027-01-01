# Session 2027-01-01 · ING-22

## Session summary
- What changed: `action-proposal.v2` (optional `investigation_ref`, pattern `inv_` and a ULID), fixtures, inventory row, README migration note, regenerated models, `not_legacy` excuse for v1 (the gate still binds to v1).
- Why: the Architect's ruling of 1 Jan 2027 (agent follow-up reference; an agent follows up only on its own tenant, principal and agent).
- Tests: `python3 tools/contracts/validate.py` (red first: the fixtures had no schema; then green), `tools/contracts` unit tests (1269 OK), `make codegen-check`, lint.
- Not built yet (each its own PR, stacked as named): the gate change that reads v2 and calls `resume.OpenForAgent` ([noema#2131](https://github.com/Noemai-org/noema/pull/2131)); the hold Record events; `outcome-updated.v2` and the deliverer; the extended read route.

## Hold Record events: where they stand (AGENTS 3b)
No open branch defines held, released, refused or expired events. [noema#2124](https://github.com/Noemai-org/noema/pull/2124) (TRU-14) adds `record-event.v7` (reason codes only) and says the chain writer does not admit major 7 yet. The hold events need a new major on top of that, so they stack on #2124 and wait for its writer admission to be decided. Not invented here.

## Pre-work for the next agent
- Exact next step: gate accepts v2 (red test: a follow-up with another agent's reference is not found plus a security event), then the hold event types as `record-event.v8` stacked on #2124.
- Do not touch: pinned contracts; `action-proposal.v1`.
