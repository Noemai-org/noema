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

# Session 2026-12-23 · TRU-11 · G2

## Session summary
- What changed (PR links): stacked on noema#1590; the pull request A1726 orders. A person's write (Mode 1) is held to the hourly rate the pack declares, as an agent's is. `cmd/core/wire_trust.go` composes `Rates` itself; `AgentRates` is gone; `RecorderAdapter.holdRates` no longer skips a request with no agent; `intake.RateQuery` names the asking evaluation (`IntentID`, `IntentHash`, `SnapshotID`) in place of `ProposedByAgent`, which nothing reads any more.
- Why: REQ-TRU-012; A1726 (`DEC-2026-12-22-rulings-a1724-a1743`): turning the limit on for Mode 1 writes is its own pull request with a free replay of the GW1 ten cases showing none is refused by the limit; IL runs it; no new paid recording.
- **Merge condition, not met yet:** no such replay was found in the repository on 23 Dec 2026. This must not merge before IL posts it.
- A662, found missing by the red: at the rate, a retry of a stored ALLOW was REJECT `RATE_LIMITED`, because T11 counted the retry's own grant. T11 now leaves out the grants of that very input (intent, hash, snapshot; A186). The count under the lock leaves out nothing, so the rate stays hard. This holds for agents too.
- Tests replaced openly: noema#1590's `TestA1726APersonsWriteIsNotRateCheckedByTheComposedPort`, `TestA1726APersonsRecordTakesNoRateLockAndIsNotRefused`, `TestA1726AgentRatesAsksOnlyForAnAgentsWrite` and `TestA1726TheRateQueryNamesAnAgentsIntent` pinned the rule A1726 orders this change to end. Each has the opposite assertion now (the third in `TestA1726APersonsWriteIsRateCheckedByTheComposedPort`, its type being removed). One exact comparison in `TestAPrincipalUnderTheRateGoesOn...` gained the three new members.
- No limit, threshold or window changed; no migration; no contract change.
- Risks, and how they are contained: see "What can now be refused".
- Tests added (REQ-TRU-012, REQ-NFR-002, INV-03, INV-12, INV-21): `portadapters/trust/person_rate_db_test.go` (the real intake T1 to T15, `Rates`, Recorder and PostgreSQL), `recorder_rate_test.go`, `cmd/core/wire_trust_rates_test.go`, `trust/intake/rate_limited_test.go`.
- Regression cases added: `TestARetryOfAPersonsStoredAllowAtTheRateIsNotRefused` (A662).
- Debt entries: DEBT-59's two acceptance tests exist now for a person's and an agent's writes; the Steward closes it on merge.
- Conflicts raised: none.

## Audit
| done_when item | what main satisfied | what this adds | what is missing |
|---|---|---|---|
| Limit breach gives WAIT or REJECT (person) | the check and its refusal; not wired | the sixth write of a rate of five is REJECT `RATE_LIMITED` through the composed port | IL's replay (A1726) |
| Limit breach gives WAIT or REJECT (agent) | not wired; noema#1590 wires it | nothing but the retry fix | noema#1590's merge |
| Never a write | nothing at the grant issue; noema#1590 for agents | the lock and the second count for a person | none |
| Tenant rate limits | not built, by A648 (OD-P-104) | nothing | a later decision |

## What can now be refused (measured, not changed)
- The packs declare five an hour for each person and capability. Every composed test in `cmd/core` passes, so none exceeds it.
- GW1: the ten cases have ten different people with at most one expected write of a capability each (counted from the generator), so one pass stays under the limit. More than five passes on one database within an hour would not.
- `generated-v1` (327 cases, default seed): two people, `usr_synth021` and `usr_synth176`, have six expected writes each of `create_escalation_case` and of `record_investigation_evidence`. A run of the whole suite on one database within an hour would have the sixth refused. For IL: a fresh database, or spread the run; not a higher limit.
- Opening a case for an escalation is a write too, so a person's sixth in the hour is refused like any other. A1726 makes no exception; the Architect may want to confirm it.
- When writes race and only the count under the lock sees the rate used up, the decision is UNKNOWN, not REJECT (noema#1590's design). There is no grant either way.

## Overlap (23 Dec 2026, files of this change)
| Pull request | Same files |
|---|---|
| noema#1590 | all; this is stacked on it |
| noema#1622 | `portadapters/trust/recorder.go` |
| noema#1625 | `cmd/core/wire_trust.go`, `portadapters/trust/recorder.go` |
| noema#1629, noema#1637 | `portadapters/trust/recorder.go`, `portadapters/trust/README.md` |
| noema#1657 | `portadapters/trust/recorder.go`, `portadapters/trust/README.md`, `trust/intake/steps_t10_t12.go` |
| noema#1658 | `portadapters/trust/confirmrow_e2e_test.go` (a test helper) |
| noema#1659 | `trust/intake/steps_t10_t12.go` |

In `recorder.go` this changes one condition and one comment (`holdRates`); in `steps_t10_t12.go`, one line (the rate question).

## Adversarial QA
- Hand mutants, each run against the named tests: the hard rate skipped for a person; the retry left counted; the exclusion without the intent, the hash or the snapshot; T11 off by one; the hard limit off by one; a failed count read as "not over"; missing rates allowed for a write; reads limited; the query without the snapshot; every principal counted; the port not composed. All 13 killed. A 14th, dropping the "snapshot is named" condition, is equivalent: a stored ALLOW always names its snapshot, so the query matches nothing.
- Concurrent: six writes at once of a rate of two give exactly two grants. Replayed: a stored ALLOW comes back unchanged. Wrong tenant and wrong identity: another tenant and another person are not counted and not limited. Empty: a query with no tenant, principal or capability is an error; no snapshot leaves nothing out.
- Crash at each step: not run again; the lock, the grants and the second count are one transaction, and the Recorder's rollback tests cover it. Huge: not applicable, the count is one indexed query.
- Try to break: a retry on fresh evidence is another input, so its own grant counts and it is refused. No rate port at T11: the grant issue still holds the rate. Clock skew: the hour is the database's clock.

## Pre-work for the next agent
- Exact next step: IL replays the ten GW1 cases for free on this head and posts that none is `RATE_LIMITED`.
- Open questions (Architect): whether opening an escalation case should stay under the person's rate.
- Files to read first: `portadapters/trust/rates.go`, `person_rate_db_test.go`.
- Do not touch: the packs' numbers; noema#1590's branch.
