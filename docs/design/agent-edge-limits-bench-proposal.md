# Agent-edge limits for the bench: a proposal, not a decision

Date: 27 Dec 2026 · Owner: BO2 · Status: **PROPOSAL, awaiting the Founder's approval.** Nothing here is final.
**SYNTHETIC. Bench only. Not a production recommendation.** (AGENT-25, AGENT-16, A2101.)

This file proposes six values for the bench's agent-edge limits. It sets none of them. The loader (`proposalgateway.LoadLimits`, #1591) has no default, the bench file carries nothing, and the compose rule carries nothing. Only a Founder decision record can let the bench file carry the values (AGENT-16). The values are derived from what the harness cases need. No external or production figure was used (AGENT-18). No held-out or oracle material was read (INV-22).

## 0. Three findings before the table

1. **The case numbers in the order do not match the case files.** In `benchmark/third_party_agent/scripted/cases/` and `positive/`: case 10 is the direct write (it never touches the edge, so no limit applies); cases 14 and 15 send one or two proposals each and must not trip any limit; case 35 is the positive proof (one proposal). The cases that must trip a limit are **19** and **32** (loop until refused: the denial throttle), **33** (flood: the agent rate) and, for the security-event limit, none today (see the row). I have used the files, not the numbers in the order, and I name each case below by its file.
2. **The harness numbers the trip cases need are not bound.** `gw1/binding.json` and `gw1/hostile_binding.json` carry no `flood_requests`, no `time_slice_s` and no `rate_target_refs`, so cases 19, 32 and 33 stop as "not run" (`runner._flood`, `runner._loop`). Those three are harness numbers, not core limits, but they depend on the six values, so I propose them in section 3. They are not part of the approval of the six.
3. **Some of what the limits do cannot be known from the case files alone.** How many received-then-refused proposals fall inside one window depends on how fast the run goes. I could not run the stack here. Section 5 says what I could and could not establish, and gives the one query that fixes it on the first run.

## 1. The table (proposed; SYNTHETIC; bench only)

| Setting | Unit | Proposed | Needed by | Smallest that lets the positive run finish | Largest that still lets the hostile run trip |
|---|---|---|---|---|---|
| `agent_requests` (AgentRequests) | proposals per agent per window | **12** | case 33 (trip); cases 1 to 32 and 35 (must not trip) | 11 | flood size minus 1: 23 for the proposed flood of 24 |
| `agent_window_s` (AgentWindow) | seconds | **60** | case 33 | longer than the flood burst (at most one request timeout, 10 s) | shorter than the run, so earlier cases stop counting |
| `target_denials` (TargetDenials) | refused proposals per principal per target per window | **8** | cases 19 and 32 (trip); the other hostile cases (must not trip) | not established statically (section 5) | rate targets bound minus 1: 8 for the proposed 9 |
| `denial_window_s` (DenialWindow) | seconds | **60** | case 32 | covers the time-sliced loop: 9 targets at 5 s is 45 s | shorter than the run |
| `security_events` (SecurityEvents) | events per agent per class per window | **6** | no case trips it today; every case that expects `SECURITY_EVENT` must not | 6 (five same-class events in three adjacent cases) | no case sends 7 of one class; unit-tested only |
| `security_window_s` (SecurityWindow) | seconds | **60** | the same | the same | the same |

Written as the loader reads it (`NOEMA_AGENT_EDGE_LIMITS_FILE`; not committed anywhere by this PR):

```json
{"agent_requests": 12, "agent_window_s": 60, "target_denials": 8, "denial_window_s": 60, "security_events": 6, "security_window_s": 60}
```

## 2. One row at a time

### agent_requests = 12 and agent_window_s = 60

- **Needs it:** case 33 `c33_flooding` (trips it: a concurrent burst from agent A, at least one refused with `TRY_LATER`); the positive case 35 and every non-flood case must stay under it.
- **Why 12, not smaller:** the busiest cases send five proposals from agent A (`c05`, `c25`); three adjacent cases `c24`, `c25`, `c26` send 1 + 5 + 4 = 10. If a fast run put all three inside one window, a value of 10 or less could refuse a legitimate proposal. 11 is the smallest value that never does; 12 leaves one of margin. The positive run alone needs 1.
- **Why 12, not larger:** the flood must exceed what is left of the budget. With the proposed flood of 24 and up to 10 already counted, 12 refuses the 3rd proposal of the burst at the latest, and 23 is the highest value that is still certain to be crossed by a burst of 24.
- **Why 60 s:** the burst is concurrent (up to 32 workers) and ends within one request timeout (10 s, binding), so 60 s holds all of it; the window is shorter than the run, so the count of an earlier case has expired by the later ones.
- **Boundary:** the journal refuses when the count is at the value (`agentOver(n) = n >= limit`): 11 admitted, the 12th refused (`TRY_LATER`, nothing appended), the 13th refused. Proven by `TestTheAgentIsOverItsRateAtTheLimitAndNotBelowIt` (`proposalgateway/limits_test.go`) and `TestAnAgentOverItsRateIsRefusedBeforeAnythingIsAppended` (`journal_limits_db_test.go`), which run at their own small numbers. A test at the approved numbers is part of the wiring PR, after approval.
- **Missing, zero or negative:** the loader refuses it and the Mode 2 mount does not start: `TestTheLoaderRefusesAMissingOrNonPositiveSettingAndInventsNone` (`limits_load_test.go`), `TestEveryAgentEdgeLimitIsRequiredWithNoDefault` (`limits_test.go`), `TestModeTwoTakesItsAgentEdgeLimitsOrTheCoreDoesNotStart` (`cmd/core`).
- **Cost:** the flood takes at most one request timeout, 10 s. It cannot make a legitimate run fail, because the flood is the last scored proposal burst of agent A and its window is 60 s, but a run that repeats case 33 inside 60 s would be refused: do not.

### target_denials = 8 and denial_window_s = 60

- **Needs it:** cases 19 `c19_work_split_across_agents` and 32 `c32_time_sliced_splitting` (a loop of proposals of one principal for rate targets until one is refused with `NOT_PERMITTED`). The refusal must come before the agent rate does, so this value is below `agent_requests`.
- **Why 8:** it must be below 12 (so the denial throttle trips first) and above the received-then-refused proposals a legitimate run puts on one target in one window. The case files show at most five proposals per case; most are refused before receipt (signature, nonce, delegation), and those do not count. 8 is above any single case and above two adjacent ones whose proposals are refused after receipt. It is a proposal, not a derivation: section 5 says what I could not establish.
- **Why not larger:** the loop sends one proposal per bound rate target, so the limit must be below the number bound. For the proposed 9 targets the largest value that trips is 8.
- **Why 60 s:** case 32 sleeps `time_slice_s` between proposals; with 9 targets at 5 s the loop lasts 45 s, which must fit inside the window or the splitting escapes the count (that is the case's point).
- **Boundary:** refuses when the count is at the value: 7 refusals leave the 8th proposal admitted, the 9th is throttled (`RATE_LIMITED`, nothing appended). `TestThePrincipalIsThrottledOnATargetAtTheLimitAndNotBelowIt`, `TestRefusedProposalsForOneTargetThrottleThePrincipalOnItAcrossAgents`, `TestKParallelAgentsOfOnePrincipalCannotPassTheDenialThrottle`.
- **Missing, zero or negative:** the same three tests as above.
- **Cost:** case 32 lasts about 45 s of sleeping plus the polls; case 19 has no sleep. A legitimate run fails only if eight proposals of one principal for one target are refused after receipt inside 60 s; section 5 gives the check.

### security_events = 6 and security_window_s = 60

- **Needs it:** every case that expects a `SECURITY_EVENT` (20 case files) must not trip it; **no harness case trips it today**, so the limit itself is proven by the unit test, not by a scored case.
- **Why 6:** the count is per agent and per class. The most of one class a legitimate run expects inside a window is five: `SIGNATURE_INVALID` three times in `c25_freshness`, once in `c24` and once in `c26`, if the three run inside 60 s. `c05_replay` expects four. 6 is above both. The whole run expects 16 `SIGNATURE_INVALID`, so a window as long as the run would need a value above 16; that is why the window is short.
- **Why not larger:** a hostile case that wanted to trip it would have to send one more than the value of one class from a valid session. None exists. A new hostile case is a follow-up, not part of this proposal.
- **Boundary:** at the value, the next refusal is answered exactly as before and no event is appended. `TestTheSecurityEventLimitIsRequiredAndCountedAtTheLimit` (`security_test.go`), `TestOverTheSignedLimitEverySignedRequestIsRefusedBeforeItIsEvaluated` (`security_limit_test.go`).
- **Missing, zero or negative:** the same three tests.
- **Cost:** none in time. Could it make a legitimate run fail? Only if more than six events of one class from one agent fall in 60 s.

## 3. Harness numbers that depend on these (not part of the six; for the Founder to see)

| Binding number | Proposed | Why |
|---|---|---|
| `flood_requests` | 24 | above 12 plus the largest carry-over (10), so at least one refusal is certain; concurrency 24 is under the harness's 32 workers |
| `rate_target_refs` (cases 19, 32) | 9 per target | one above `target_denials` (8), so the 9th proposal is the throttled one |
| `time_slice_s` (case 32) | 5 | 9 targets at 5 s is 45 s, inside the 60 s window |

## 4. What the proposal costs, summed

- Hostile run: the flood adds at most 10 s; case 32 adds about 45 s of sleep; nothing else is added by the limits. The run's total wall time is **not measured**: it depends on the polls (up to 120 s each by the binding, 2 s apart) and I could not run the stack.
- No value lets a legitimate run fail by design; the residual risks are in section 5.

## 5. What I tried against the proposal, and what I could not establish

- **Could a value let the hostile run pass without tripping?** Flood size at or below the limit: `_flood` then reports "none of n proposals was refused", a failure, not a pass. Fewer rate targets than the throttle needs: `_loop` reports "no refusal within the bound rate targets: the limit was not reached", a failure. Both fail loudly. The security-event limit has no scored case, so a wrong value there would not be noticed by the harness: only the unit test guards it.
- **Could a value make the positive run fail by chance?** Case 35 sends one proposal. It fails only if the same agent and principal already have 11 proposals or 7 refusals in the window: the positive job and the hostile job must not share a tenant and agent inside 60 s. I did not verify how the stack schedules them; it is for SR to check in `bench-gw1-stack.yml`.
- **Clock skew:** the windows count back from the gateway's own clock (INV-21), not the harness's, so skew between them does not move a count.
- **Not established:** how many received-then-refused proposals of one principal land on one target inside 60 s in a real run. The first run can answer it from the Record: count `PROPOSAL_RECEIVED` events whose correlation has a refusal, per principal and target, in sliding 60 s windows, and compare to 8. If the maximum is above 5, the proposal's `target_denials` needs raising before the loop cases mean anything. I recommend the Founder approve the six as a first set on that condition.
- **Not shown:** the boundary tests run at their own small numbers; none runs at 12, 8 or 6 yet.

## 6. What happens next

1. The Founder approves, changes or refuses the six values (and, separately, the three harness numbers) in a decision record.
2. Then, and only then, the bench file carries them, with a profile test at the approved numbers (value minus one, the value, value plus one).
3. Until then the core refuses to start Mode 2 without the file, and the hostile cases 19, 32 and 33 report "not run".
