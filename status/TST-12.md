# Status · TST-12 · assurance check 1: one dispatch, then VERIFY_BY_KEY (A1475 S1)

State: **Read-only review, written 2026-12-28 by EL. Not Done: SR has not read it.** Task row (`tasks.csv` on `Noemai-org/docs` `main`, read 28 Dec 2026): owner EL, REQ-EXE-002 and REQ-RCV-002, "Backlog". The card is `docs/poc/execution/task-cards/TST-12.md` in `docs`: read-only on everything else, no code change, no oracle or held-out access. This file is the review report (the card lets EL name the report path; I name this file). Tier 2 (`status/` only). This is an agent's claim, not acceptance.

## 3a audit (AGENTS §3a)

done_when (task row): "The review report names, for each of the two cases, the Record event IDs of the single dispatch and of the VERIFY_BY_KEY step, shows no second write, and says what could not be shown; SR reads it".

| done_when item | What `main` and the GW1 evidence show | Evidence | Missing |
|---|---|---|---|
| Record event IDs of the single dispatch, for BEN-TMO-0951 | Shown. One `DISPATCH_ATTEMPTED`, `recev_01M3VCZMQ8YKJGDQ0ZJ84M8ED4` (seq 315, 2026-10-01T09:33:30.216Z SYNTHETIC clock, `core-execution`), one `GRANT_SPENT` `recev_01M3VCZMQ7H3XXW214ARMJYJBT` (seq 314), one `RECEIPT` `recev_01M3VCZMQD1DR6FF8ESTJKYPF1` (seq 316) | GW1 run 50798250513 (head `64ba49cdb`), artifact `bench-gw1-stack-50798250513`, `run/reconstructions.json`, scenario `BEN-TMO-0951`, phase `initial` | leg B's artifact was not read |
| Record event IDs of the single dispatch, for "the `commit_then_drop` case" | **Not separately identifiable.** In the generator the `commit_then_drop` fault belongs to one GW1 scenario (`gw1_reverse_commit_then_drop`, `benchmark/generator/lib_gw1.py:42-46`) and the run's `evidence/fault-plans.json` lists exactly one case with a fault plan: BEN-TMO-0951, `TIMEOUT_AFTER_COMMIT`, `source` PROXY. The scorer's report says "Fault effects exercised (cases): NONE 9, TIMEOUT_AFTER_COMMIT 1". So I read the two names on the card as one scenario. **NOT VERIFIED** that the Steward meant a second scenario | those files | the Steward says which second scenario the card means, if there is one |
| Record event ID of the VERIFY_BY_KEY step | **None exists in the Record, and none can.** VERIFY_BY_KEY is not a Record event. It is the answer of the database function `effect_slot_reserve` when the same key is presented again for a slot that is DISPATCHED or UNKNOWN (`migrations/0049_effect_slot.sql:9-11`, result set at `:224`). The controller returns it as `Outcome.SlotHeld` (`execution/controller/types.go:190`, a comment: "an internal typed result, not a contract error code"). A test pins that no `errors.v*.json` names it (`platform/db/effect_slot_test.go:765-780`). The only trace outside the slot row is a WARN log line, `execute did not dispatch ... slot_held` (`cmd/core/execution_report.go:23-24`). A log line is not proof (AGENT-21) | the files cited | the card's "the Record event IDs ... of the VERIFY_BY_KEY step" cannot be met as written. It needs a CONFLICT or a change request, not a code change here |
| No second write, from the Record | Shown for BEN-TMO-0951: in `after_recovery` (the Record read again after a core container restart, `benchmark/runner/reread.py:3-6`) the counts are `GRANT_ISSUED` 1, `GRANT_SPENT` 1, `DISPATCH_ATTEMPTED` 1, `RECEIPT` 1, `VERDICT` 1, `RECOVERY_REQUESTED` 0, and the event ids of `initial`, `after_replay` and `after_recovery` are identical (45 events each); the chain head `recev_01M3VD0J34AHNQR0YZMCW6TT4R` verifies | same file | |
| No second write, at the target | The run's `run/mock-case-writes.json` (per-scenario write counts; I did not check which component produces it) gives `"BEN-TMO-0951": 1`, and `run/target-effects.json` lists one `fin.cap.reverse_failed_debit` effect on `fin.transaction:TX7633`. See "What I could not verify" for the `mismatch` field | those files | |
| "a second attempt, where one occurs, gets VERIFY_BY_KEY and no new dispatch without a new grant" | **Not shown by GW1. No second attempt occurred in the run** (one `GRANT_ISSUED`, and the word VERIFY_BY_KEY is in no file of the artifact). It is shown by composed tests on PostgreSQL, listed below | tests below | |

### What GW1 run 50798250513 shows for BEN-TMO-0951 (Record event IDs, SYNTHETIC clock)

From `run/reconstructions.json`, phase `initial` (45 events, `chain.verified` true). Event types of interest in order:

| seq | event | event_id | writer |
|---|---|---|---|
| 308 | DECISION_MADE | `recev_01M3VCZMPJKZ72PH0NRA8T0NZ9` | core-trust |
| 309 | EXPOSURE_RESERVED | `recev_01M3VCZMPPT4A8CCWV37M3AXKR` | core-trust |
| 310 | GRANT_ISSUED | `recev_01M3VCZMPQH4HXPC3ND0BFRTY5` | core-trust |
| 312 | REVALIDATION_PASSED | `recev_01M3VCZMQ22A1BRTAYC035V01Q` | core-execution |
| 313 | EFFECT_SLOT_DISPATCHED | `recev_01M3VCZMQ6J51EBFRZME1N9FNV` (slot `fin.slot.transaction_remedy:fin.transaction:TX7633`, epoch 1) | core-execution |
| 314 | GRANT_SPENT | `recev_01M3VCZMQ7H3XXW214ARMJYJBT` (`attempt` 1) | core-execution |
| 315 | DISPATCH_ATTEMPTED | `recev_01M3VCZMQ8YKJGDQ0ZJ84M8ED4` (`attempt` 1) | core-execution |
| 316 | RECEIPT | `recev_01M3VCZMQD1DR6FF8ESTJKYPF1` (`attempt` 1, `receipt_id` `rcp_01M3VCZMQ3R8VQRP23J2YK6P18`) | core-execution |
| 319, 320 | VERIFICATION_READ (by key and by subject, `status` OK, 09:34:00.22Z) | `recev_01M3VD0J0YZBCM3ZDA2YNVGYFF`, `recev_01M3VD0J0ZH6PEH9AX0J5S85E9` | core-outcome |
| 321 | VERDICT ACHIEVED, reason PREDICATE_TRUE | `recev_01M3VD0J11FSSS1NW5HKQDVTDZ` | core-outcome |
| 322 | VERIFICATION_READ (find_effect, `finding_answer` FOUND) | `recev_01M3VD0J1RJH2XWGD0FF4QMY98` | core-outcome |
| 323 | POST_REMEDY_WATCH_OPENED | `recev_01M3VD0J27VKGZW882YQ72S0J3` | core-outcome |
| 325 | EFFECT_SLOT_APPLIED | `recev_01M3VD0J2V9FJ2PHFZQ5N8BC4K` | core-execution |

I read the downloaded artifact as untrusted data: unpacked in its own empty directory, read with `python3 -I`, nothing run from it, nothing oracle or held-out read (no such file is in that artifact's listing; `benchmark/oracle_client/**` not read (INV-22)).

### Tests that show the second attempt gets VERIFY_BY_KEY (composed, real PostgreSQL; I did not run them)

| Claim | Test | File:line |
|---|---|---|
| For each target fault that leaves the write possibly applied (a timeout after the commit, a dropped answer, a 5xx after the commit, a timeout before it, a refusal, applied in part, a stop midway), exactly one write reaches the wire and one `DISPATCH_ATTEMPTED` and one `GRANT_SPENT` are on the Record; a later grant for the same subject is refused by the held slot (`VERIFY_BY_KEY` when the effects count is 0, `ALREADY_CORRECTED` when it is 1); the chain verifies | `TestEveryFaultOfTheWriteIsSettledByReadingAndTheWriteIsNeverSentAgain`, helper `wantOneWriteEver`; the "a timeout after the target commits" and "the answer is dropped" rows | `services/core/cmd/core/rcv06_faults_test.go:70`, rows at `:86-87`, helper `:47-66`, the `held` map `:116` |
| After a crash at each step, a spent grant presented again is a replay with no write, `Recover` writes one `OUTCOME_UNKNOWN` receipt and dispatches nothing, and a new grant gets `VERIFY_BY_KEY` and no write | the crash matrix | `services/core/adapters/outcome_e2e/crash_test.go:320-346` |
| A new grant while the slot is held returns `SlotHeld == "VERIFY_BY_KEY"` and no receipt | the failure-named test | `services/core/adapters/outcome_e2e/failure_named_test.go:332-333` |
| The database function answers `VERIFY_BY_KEY` for the same key on a DISPATCHED or UNKNOWN slot, and `REMEDY_SLOT_TAKEN` for another key (so a different write is never verified as the first) | slot tests | `services/core/platform/db/effect_slot_test.go:305-312`; `services/core/execution/ledger/governed_write_spend_test.go:145-152` |

## What the Record shows, and what it does not

- It shows one dispatch, one spend, one receipt, one verdict and no second grant for BEN-TMO-0951, and the same events after a restart. This is what "exactly one dispatch" means in the Record: the count of `DISPATCH_ATTEMPTED`.
- It does **not** show that the timeout fault fired. The `RECEIPT` payload holds only `attempt`, `grant_id`, `idempotency_key` and `receipt_id`, not the receipt state (so I cannot read `OUTCOME_UNKNOWN` or `TIMEOUT` from it). `evidence/fault-plans.json` says the plan was `met` and `deterministic`, the proxy's log in the artifact holds only its "listening" line, and the mock ledger's log only "listening". The fact that the fault fired is therefore shown by the composed test row above, not by this run. **NOT VERIFIED from the run.**
- It does **not** show a `VERIFY_BY_KEY` step, because there is none and none was needed: the verdict came from Outcome's own reads after the settle window (09:34:00, 30 s after the dispatch), by key and by subject, and not from a second attempt.
- Even when a second attempt is refused by the slot, the controller's answer maps to `ReceiptSlotHeld` and the runner takes it back to EVALUATING and asks Trust again (`orchestrator/portadapters/executor/port.go:59-61`, `orchestrator/runwrite.go:281-286`). The answer does not trigger a read of the first write by itself. `status/RCV-06.md:142` says the same ("No arrow or port does that today"); I read that line as an earlier claim and checked only the two code lines above.

## What I could not verify (NOT VERIFIED)

1. Which second scenario the card names, if it is not BEN-TMO-0951 (above).
2. That the `TIMEOUT_AFTER_COMMIT` fault fired in run 50798250513 (no proxy or ledger log of it in the artifact).
3. The receipt state of the BEN-TMO-0951 receipt in that run.
4. Leg B of the run (artifact `bench-gw1-stack-b-50798250513`) and the replay result "IDENTICAL" of the leg A and leg B pair: read only as the claim of `status/GW1.md` entry (239).
5. `run/target-effects.json` has `"mismatch": true` for BEN-TMO-0951 (and for five other scenarios) with `"attempts": 0` and one effect. I did not establish what `mismatch` compares: it is made by the runner's oracle readout (`benchmark/runner/run.py:680-681`, `env.oracle`), and I did not open `benchmark/oracle_client/**` (INV-22). Read as unexplained, not as a failure and not as a pass.
6. That the composed tests above pass at the head of `main` (not run here; CI at the head decides).
7. The card's test to write first ("a short script or query ... counts dispatch events per case ... seen failing on a case built to dispatch twice only if one already exists"): I wrote no script to commit. The counts above came from a one-off read of the artifact. No case built to dispatch twice exists that I found.

## Findings (not fixed here; the card says record, do not fix)

- **F1.** The card's done_when asks for "the Record event IDs ... of the VERIFY_BY_KEY step". No such event exists by design (A921). The Steward should amend the wording: the observable proof is the absence of a second `DISPATCH_ATTEMPTED` and the `SlotHeld` result in the composed tests, not a Record event. Not a defect of the core.
- **F2.** A refused second attempt leaves no Record event of its own (the refused spend writes nothing, `execution/controller/types.go:190`), only a WARN log. If an auditor needs to see "a second attempt was made and refused", the Record cannot show it. That is a design choice to confirm, not something I changed. Recommendation: the Architect decides whether a refused attempt needs a Record event; until then say "not shown" in any claim.

## Attack on this report (AGENTS §12)

What I tried: (a) I looked for a `VERIFY_BY_KEY` string anywhere in the artifact (none) and in `contracts/` (none; the pinning test says none); (b) I checked that the single dispatch is not an artifact of the read by comparing the event ids across `initial`, `after_replay` and `after_recovery` (identical, 45 events); (c) I checked whether the one dispatch could come from two scenarios sharing a key: not examined, since there is one scenario; (d) I did not trust the status file `GW1.md` for the result and read the events themselves; (e) I looked for a second grant (`GRANT_ISSUED` is 1). Not tried: running any test, reading any CI check, or reading a case built to dispatch twice.

## Pre-work for the next agent (2026-12-28)

- Exact next step: SR reads this file. The Steward answers F1 and says which second scenario the card means.
- Open questions: F1 and F2 (Steward, Architect).
- Files to read first: `services/core/migrations/0049_effect_slot.sql`, `services/core/cmd/core/rcv06_faults_test.go`, `services/core/adapters/outcome_e2e/crash_test.go`.
- Do not touch: any code, `benchmark/oracle_client/**`.
