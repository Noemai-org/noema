# PCK-08: the pack values proposed for gate G2

## State
Draft, for a Founder's decision. Every value here is SYNTHETIC and proposed by G2 (A1947 to A1977, relayed). None counts until a Founder merges this pull request. No value is any enterprise's real limit.

## The values

| Value | File and path (`packs/fintech/`) | Where it is used | Why this value | If it is absent |
|---|---|---|---|---|
| Speech confidence, 0.85 (`8500` basis points) | `limits/trust_limits.json` `/speech_confidence_threshold_bp` | Trust: a spoken amount, recipient or account below it is asked again (AMB-04) | Ruled in A1970 | No spoken value is clear enough, so each is asked again |
| The logged reference may go out while a target is frozen | `limits/trust_limits.json` `/allowed_under_freeze` gains `fin.cap.log_complaint_reference` | Trust and Execution, during a contradiction or an unknown outcome (RES-04) | A1965. After a confirmed reversal nothing is written, listed or not | The reference is stopped while the state is in doubt |
| A posted reversal is read as a reversal | `evidence_mapping/mapping.v1.json` (now version 6), row `reversal`: `state` | Reconciliation: the class that says a reversal is confirmed (RES-04, US-13) | A1965. The ledger's own entry type and posting status | That class is never reached. A late reversal still stops a write, because the target's version changed |
| That reversal is linked to its debit | same row, `original_debit_linked: true` | The same rule needs both facts | **An interpretation, for the Architect.** The ledger entry has no link field; this reads "in the same transaction's own list" as "linked" | As above |
| Approver login at most 300 seconds old | `limits/approval_evidence.json` `/max_age_seconds` | An approval by another person (TRU-15) | Equals the existing `approver_step_up_max_age_ms` (300000) | Every approval by another person is refused |
| Factors that count: `otp`, `hwk` | same file, `/allowed_amr` | The approval token's login factors | A one-time code and a hardware key. A password alone does not count | As above |
| Factor that proves possession: `hwk` | same file, `/possession_amr` | At least one factor an agent in the browser cannot complete | A one-time code can be read and typed by an agent; a hardware key cannot | As above |
| Channel name: `approver_app` | same file, `/channel` | Kept on the Record with every approval | A label only | As above |
| Automatic brake: 5 stale-version refusals, from 3 different people, in 10 minutes | `limits/tripwires.json`, one rule each for the reversal, the refund and the hold | Stops that one kind of write until a person clears it (EXE-13) | Low enough to stop a run of writes against moving targets; three people, so that one person cannot stop everyone (A833) | No rule engages a brake. A person still can, and a broken Record chain still stops the tenant |
| Reads guarded by a circuit: ledger, switch, destination | `packs/fintech_v1.json` `/evidence_sources/*/read_capability` = `fin.cap.lookup_transaction`, `fin.cap.query_switch_status`, `fin.cap.lookup_beneficiary` | Evidence: after enough failed reads, the reads of that source stop for a while (CAP-01) | Each is the pack's own read of that source; its limits are already in the pack | No read is guarded by a circuit, and readiness says so |

Settings that are not pack values stay unset: `NOEMA_METRICS_OBSERVE_INTERVAL_MS` is a deployment setting (one observer serves every tenant, so two packs could disagree). Absent, the observer does not run and its gates say NO SOURCE.

# Session 2026-12-24 17:50 WAT · PCK-08

## Session summary
- What changed: the files above, their pins in `manifest.v3.json`, and the tests that pin them.
- Why: these are the values the merged and open G2 code reads and finds absent.
- Risks, and how they are contained: an absent value fails closed today, so nothing is unsafe while this waits. The pack file gains one member on three evidence sources; no model request carries it, and the tests of the recorded G1 and GW1 requests pass unchanged.
- Tests added: none new. `test_manifest.py` lists the two new files and the new mapping version; one case that needed a mapping without a reversal row now removes the row itself.
- Regression cases added: none.
- Debt entries: DEBT-77 (both pins move under the label `fin@1.0.0`).
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a Founder reads the table. Merge after the four pull requests named in the description; until then packcheck refuses the values it does not know yet.
- Open questions (owner): the link reading (Architect); every number (Founders).
- Files to read first: the table above.
- Do not touch: any part of `packs/fintech_v1.json` that a model request carries (nodes, slots, vocabulary).
