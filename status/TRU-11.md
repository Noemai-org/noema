# Status · TRU-11 (Core Engineer 1) · the per-principal rate limit at T11

Updated 2026-11-24. Plan task TRU-11: owner C1; REQ-TRU-012; Needs TRU-02 (Done); done when the descriptor's `limits.rate_per_principal_per_hour` is enforced as a policy-layer check (REJECT `RATE_LIMITED`, no write). Ruling A630 (interim, relayed): count as C1 proposed, migration, Tier 1, independent read.

## State: draft pull request noema#952 (red pushed, green local until the red CI job is read). TRU-11 is not Done until merged evidence.

## Session 2026-11-24 · TRU-11

### Session summary
- What changed (PR links): noema#952. `trust/intake` (port `Rates`, the check in T11), `orchestrator/portadapters/trust/rates.go` (the count), `trustpack.Pack.RatePerPrincipalPerHour` and `registry.Registry.RatePerPrincipalPerHour` (the limit, from the descriptor), migration `0041_grant_principal_rate_index.sql` (one index).
- Why: REQ-TRU-012. The requirement names the check but not where attempts are counted; A630 takes the AGENT-02 default: the principal's grants for the capability in the last hour on the database clock.
- Risks, and how they are contained: (1) **not composed in `cmd/core`**: no deployment limits anything until a composition root passes the adapter; composing it changes G1 behaviour, and A622 keeps G2 work off the G1 path (Architect/EL to say when). (2) Every grant counts whatever its status, and every capability of the authorized set is checked: both the stricter reading, open for the Architect. (3) The tenant-wide limit of the task title has no descriptor field and no ruling: not built. (4) The replay of a decision gives the same REJECT only while the count is the same; the decision records the reason, not the count.
- Tests added (REQ-TRU-012, REQ-TRU-004, INV-12, REQ-NFR-002): `trust/intake/rate_limited_test.go` (over the rate, any capability of the set, under the rate and what is asked, a read never asks, no port, error and panic fail closed); `portadapters/trust/rates_test.go` (real PostgreSQL: the limit, the hour, another principal, capability and tenant, an undeclared limit, fail closed, config); `portadapters/trustpack/rate_limit_test.go` (the limit read from the pack file); `platform/db/principal_rate_index_test.go` (the named index).
- Test defect found at the green: the red expected the capabilities in the order create_case then adjust_record; the set is sorted, so adjust_record comes first. The expectation was fixed, no assertion weakened.
- Regression cases added: the tests above. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after the G1 run, wire `trustport.NewRates(pools, pack, timeout)` into `cmd/core` (compose_trustinputs.go) as `Service.Rates` (optional, not a `Ports` field: cmd/core wires every `Ports` field and refuses to start without it); the timeout is the one of the other trust adapters (AGENT-16).
- Open questions (Architect): the three choices in the risks above; the tenant-wide limit.
- Do not touch: the Writer's grant insert and the 0001/0012/0014 guards of `decision_grant`.

# Session 2026-12-24 · TRU-11 · G2 (the hourly rate of a person's writes)

## Session summary
- What changed (PR links): cut again from `origin/main` for people only; it takes the place of noema#1671, which was stacked on noema#1590. The agent-specific parts stay with noema#1590 (BEN-39).
  - `cmd/core/wire_trust.go` composes `Rates` over the pack's declared rates; Trust is not built without them.
  - The Recorder takes a lock for the tenant, the principal and the capability, and counts again before the commit. Two writes at once cannot both take the last place.
  - A write that loses that race is REJECT `RATE_LIMITED` and is recorded (`trust/intake/over_rate.go`). It was UNKNOWN `INTERNAL_ERROR`.
  - A retry of a stored ALLOW is not refused by its own grant (A662).
  - **The limit never blocks a handoff (A1968):** T11 does not ask, and the Recorder does not lock or count, for a capability of the pack's handoff plan.
- Why: REQ-TRU-012; A1675, A1726, A1968. OD-P-267 is answered by A1968.
- Risks, and how they are contained:
  - The exemption opens no unlimited write. The Writer refuses a grant for a handoff-plan capability without the ESCALATE disposition it follows (INV-25), so those capabilities can never be granted as an ordinary write.
  - One handoff for each investigation: the same step recorded twice at once gives one decision and one grant (`TestA1968AHandoffAtTheLimitIsIssuedOnceEvenWithTwoAtOnce`); the workflow of a disposition is started once, and the target's create is conditional. None of that is changed here.
  - A recorded refusal is keyed by its input. The same input evaluated again after the hour conflicts with it and ends UNKNOWN: never a write. A new attempt on fresh evidence is a new input.
- Tests added (REQ-TRU-012, REQ-NFR-002, INV-03, INV-12, INV-25): `portadapters/trust/person_rate_db_test.go` (T1 to T15, `Rates`, the Recorder and PostgreSQL), `recorder_rate_db_test.go`, `recorder_rate_test.go`, `rates_tenant_test.go`, `cmd/core/wire_trust_rates_test.go`, `trust/intake/rate_limited_test.go`.
- Regression cases added: `TestARetryOfAPersonsStoredAllowAtTheRateIsNotRefused` (A662).
- Debt entries: DEBT-59's acceptance test for a person's writes exists now; the Steward closes it on merge.
- Conflicts raised: none. No limit, threshold or window changed; no migration; no contract change.

## Audit
| done_when item | On `main` | What this adds | Missing |
|---|---|---|---|
| Limit breach gives WAIT or REJECT | T11's check and its refusal, not composed | composed; the write over the rate is REJECT `RATE_LIMITED`, also when it loses a race | the ten-case replay (below) |
| Never a write | nothing at the grant issue | the lock and the second count | none |
| Tenant rate limits | not built, by A648 (OD-P-104) | nothing | a later decision |

## The free replay of the ten GW1 cases (A1726): NOT RUN
- What stops it: the harness runs only as the Compose stack of `bench-gw1-stack` (`deploy/compose/bench-gw1.yml` over the bench stack, profile `vellum`): the runner is executed inside that stack and needs the core, the workflow engine, the model replay service and the synthetic targets. There is no mode without containers, and `benchmark/replay` only compares two finished runs.
- What was measured instead, from the generator (`gw1-v1`, default seed): the ten cases are asked by ten different people, one case each. The packs declare five an hour for a person and a capability, and handoff steps no longer count, so one pass on a fresh database is expected to stay under the limit. That is a count, not the replay.
- Exact next step: dispatch `bench-gw1-stack` (mode full) on this head and read that no decision is `RATE_LIMITED`.

## Overlaps with open branches
- noema#1590 and noema#1671 (BEN-39): `rates.go`, `recorder.go`, `wire_trust.go`, `rate_limited_test.go`. This is the same lock and count without the agent parts; the later of the two to merge drops its copy.
- `portadapters/trust/recorder.go`: noema#1622, #1625, #1629, #1637, #1657, #1658, #1674, #1678. `trust/intake/steps_t10_t12.go`, `gates_t13_t15.go`: the EXE-18 branches, noema#1657, noema#1665.

- **PLN-03 (`feat/PLN-03-plan-created`):** merges with no text conflict, but it makes an ALLOW name its plan's path. The later of the two to merge gives the planner double of `person_rate_db_test.go` a `Path`; without it four tests here fail closed (seen on a trial merge).

## Adversarial QA
- Red `3b5572b23`, seen failing locally on assertions (five grants for a rate of two; six ALLOWs of six writes at once). Not seen in CI: the branch is not pushed from here.
- Hand mutants: 20 run, 19 killed by a named test, one of them (a count that failed read as "not over") only after `TestTheRateAdapterFailsClosed` got a case for it. One is equivalent: without the check of an ended context the refusal cannot be recorded either, so the answer stays UNKNOWN.
- Two at once: run under `-race`. Replayed: a stored ALLOW comes back unchanged. Wrong tenant and wrong person: not counted and not limited. Empty: no tenant, principal or capability is an error. Crash: the lock, the grants and the second count are one transaction. Clock jump: the hour is the database's clock.
- Try to break: naming a handoff capability in an ordinary write to pass the limit is refused by the Writer. Missing rates: Trust is not built, and the Recorder refuses a write.
- Not applicable: huge (one indexed count).

## Pre-work for the next agent
- Exact next step: the replay above.
- Open questions (owner): none new. The benchmark owner: in `generated-v1` two people have six writes each; those that are handoff steps no longer count, so check whether any stays over five before a one-hour run.
- Files to read first: `portadapters/trust/rates.go`, `person_rate_db_test.go`, `trust/intake/over_rate.go`.
- Do not touch: the packs' numbers.

# Session 2026-12-24 22:30 WAT · TRU-11 · G2 (the free replay found a refused handoff)

## Session summary
- What changed: `trust/intake`: T11 asks the rate where it did, and applies it only to a request that would go on to a write or to the confirmation of one (`over_rate.go`: `overRate`, `endsAtT12`, `rateLimited`). A request that the policy, the governed gate, a clock or the dispatch budget hands to a person gets that ESCALATE.
- Why: the free replay of the ten GW1 cases (Actions run 51619816845, run_id `tru11-people-a1`) handled nine of ten. In BEN-STATE-0953 one person sends five writes and then one that goes to a person because the envelope is full. The limit is five, so the sixth got REJECT `RATE_LIMITED` before the gate was asked. A1968: the hourly limit never blocks a handoff. The case is not changed.
- Risks, and how they are contained: more is asked for a person over the rate (the policy, the plan, the gate and T12), all of it reads. No grant and no reservation follows. The Recorder's own count under its lock is unchanged.
- Tests added (REQ-TRU-012, REQ-TRU-014, EC-U05, A1968): `TestA1968ARequestThatGoesToAPersonIsNotRefusedForTheRate`. One assertion changed on purpose: `TestAPrincipalOverTheRateOfACapabilityIsRejectedRateLimitedAtT11` said that the policy is not asked for a person over the rate; it now says that it is, because only the policy and the gate know whether the answer is a handoff. The answer, REJECT `RATE_LIMITED` at T11, is unchanged.
- Regression cases added: the test above; BEN-STATE-0953 is the case. Debt entries: none.
- Conflicts raised: one, in the pull request: REQ-TRU-012 names the sixth case creation, and A1968 exempts it (SR2). The Architect decides.

## Adversarial QA
- Hand mutants, 6 of 6 killed: a clock's handoff is refused; the limit is never applied; a confirmation is not limited; the refused write keeps its reservation; a failed count is "not over"; a read is limited.
- Try to break: a person over the rate cannot use a handoff as a way to write: a handoff step has no grant without the ESCALATE it follows, and one investigation has one handoff.

## Pre-work for the next agent
- Exact next step: the replay again at this head; its result goes on noema#1766.
- Open questions (owner): none.
- Files to read first: `trust/intake/over_rate.go`.
- Do not touch: `generated-v1`, any GW1 case.

# Session 2026-12-24 23:10 WAT · TRU-11 · G2 (what counts as a handoff)

## Session summary
- What changed: T11 asks `ratedCapabilities` which capabilities a limit applies to, and the count leaves out the grant of a step that follows a recorded ESCALATE. The lines are the ones of EXE-18 (noema#1787), so the two merge without a difference in meaning.
- Why: SR2 found that A1968 and REQ-TRU-012 (the sixth case creation is rejected) overlap. The exemption was by capability, so a person's direct request for a case was exempt as well. Now a handoff is a step that follows a recorded ESCALATE. A direct request is counted, and the sixth is rejected. Both texts hold, so the conflict is closed; docs#434, section 3, states the reading.
- Tests added (REQ-TRU-012, REQ-TRU-010, INV-03): `trust/intake/rate_handoff_test.go`, `TestTheGrantOfAHandoffStepDoesNotUseUpTheRate`.
- Regression cases added: `TestARequestForTheHandoffStepItselfIsHeldToItsRate`. Debt entries: none.

## Pre-work for the next agent
- Exact next step: the review; whichever of noema#1766 and noema#1787 merges second takes the other's lines.
- Do not touch: the packs' numbers.
