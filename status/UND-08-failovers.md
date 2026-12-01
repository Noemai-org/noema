# UND-08 · the failovers member of the compile answer

Updated 2026-11-29. All data is SYNTHETIC. Owner: C2. Order: A790 (committed in `DEC-2026-11-29-architect-rulings-a784-a793`): "The compile response gains an optional `failovers` member (additive, both Founders)"; OD-P-146 holds it as OPEN and NON-CANONICAL; SR's condition 8: data for logging only, the core never uses it to decide (INV-02).

## Task card
- Task: UND-08 (plan row; slice 2) · REQ-INT-002 (PUS-04) · SoT: INV-02, INV-29, AGENT-09, AGENT-15 · Needs: UND-03.
- Done when (plan): PUS-04 and EC-E15 pass. **Not met.**
- Allowlist: `services/model/noema_model/understanding/compiler/{failovers.py,compiler.py,route.py,README.md}`, `services/model/tests/test_compile_failovers.py`, `services/core/understanding/{client.go,client_failovers_test.go,README.md}`, `contracts/README.md`, this file.

## State
- **Built:** the model service notes the failovers of the turn's harness calls (`failovers.py`: a context-bound collection, three reasons mapped from the attempt outcomes, at most 32) and the route answers them as `failovers` only when there are some. The core's client reads the optional member strictly (`Compiled.Failovers`) and refuses the whole answer as MALFORMED for any other shape. The change record is in `contracts/README.md` (no schema file exists for the answer).
- **Order of merge:** one pull request for both sides, because an old core client refuses a three-member answer.
- **Not built, and why:**
  1. Recording `PROVIDER_FAILOVER` in the Record from `Compiled.Failovers`: the Interpreter's recorder and the event's emitter (`core-workflows` through the orchestrator login: which event types its database role may append has not been read here), and the reconstruction projection (`record/reconstruct`, Tier 1). A later slice, with the owner of the Record's projection.
  2. A compile in which every provider failed: its answer is the `PROVIDER_UNAVAILABLE` envelope, which has a fixed shape and carries no failovers; so the all-down case of PUS-04 records only the rejection (noema#1090), not the failovers that led to it. Decision needed (Architect): add the same optional member to the envelope, or leave it to the model service's own metric (`noema_provider_failover_total`, which exists).
  3. EC-E15 end to end (a failover that reads the turn differently is a new Intent Object version; resolution and Trust run again): needs the INP-01 composition (EL).

## Session 2026-11-29 · C2 · UND-08
### Session summary
- What changed (PR links): see the pull request of this file.
- Why: PUS-04 wants `PROVIDER_FAILOVER` visible in the Record; the model service holds no Record credential (INV-29), so the core must be told.
- Risks, and how they are contained: the answer's shape grows by one optional member: contained by the strict decode on the core side and by one pull request for both sides. The member is ids and codes only.
- Tests added (REQ-INT-002, INV-02): `test_compile_failovers.py` (6; model, red at `f5fb74244`), `client_failovers_test.go` (4 functions; core, red at `5fe8e9c26`). Hand mutants: model 7 run, 7 killed after one test was added for the surviving "no reset" mutant; core 9 run, 7 killed, 2 not killed (one equivalent: an unnamed third member is refused either way) after two tests were added for the others.
- Regression cases added: none beyond the tests. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Architect rules item 2; the Interpreter's recorder appends `PROVIDER_FAILOVER` per failover before the gate (Record first), after the emitter and the projection are settled.
- Files to read first: `services/model/noema_model/understanding/compiler/failovers.py`, `services/core/understanding/client.go` (`decodeFailovers`).
- Do not touch: the harness's failover order and timeouts (AGENT-28).
