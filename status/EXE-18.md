# Session 2026-12-24 · EXE-18 (the console-only handoff in the core)

## Audit
| Item (order of 24 Dec; A2043 to A2049) | On the release branch before | Built here |
|---|---|---|
| Two proofs that a handoff arrived: opened in the console, or its own step verified | A delivery through a connector, or an opening | `STEP_VERIFIED` whatever the setting, `OPENED` for a console one: migration 0092, `outcome/handoff/handoff.go`. Only a handoff in `ASSISTED` or `GOVERNED` |
| The console's list | No | Migration 0094, `orchestrator/handoff/list/list.go` (from noema#1723, without its delivery parts) |
| How many wait, and the age of each | No | `list.Waiting` and `Row`'s one definition `handoff_item.waiting`; `list.Age`, never negative |
| An unclear target or an outage says "not confirmed" and names nothing (A2044) | No | `trust/intake/handoff_matter.go`, `trust/recorder/handoff_binding.go`; the list hides it a second time |
| An hourly limit never blocks nor counts a handoff (A2037) | No | `ratedCapabilities` in `trust/intake/steps_t10_t12.go`, `portadapters/trust/rates.go` |
| An operator opens a handoff (A1891, A2021) | The store only | `POST /v1/ops/tenants/{tenant}/handoffs/{handoff_ref}/open`: `cmd/ops/handoffs.go`, `cmd/ops/opslistener/handoffs.go`, `operator.VerifyOpen` |
| The decision names its `mode` (A2026) | Yes, `mode`, but only when it is about a capability | The name is unchanged. Trust now names a mode on every ESCALATE of its own (see "SR's finding") |
| Only a handoff in a live mode is opened, waits or counts (SR's finding on noema#1699) | No: every check was "not SHADOW", so an ESCALATE with no mode, `OFF` or `READ` could be opened | One rule, `handoff_mode_live` (migration 0090), in the opening, the verdict's trigger (0092), the list (0094), `openstore.live` and `outcome/handoff` |

Overlap: noema#1671 (closed on 24 Dec, not merged) changes `trust/intake/steps_t10_t12.go` in the same function. See "noema#1671" below. Moved from noema#1723: the list and the matter of a handoff. From noema#1726: `forAction`.

## Session summary
- What changed: noema#1738, on `release/EXE-18-handoff-core`.
- Red and green:

| Part | Red | Green |
|---|---|---|
| Two proofs | `19c26965a` | `d46b10e90` |
| The list, the count, the age | `769db6f78` | `05750b758` |
| Not confirmed | `68f4acf6e` | `f541dade7` |
| The hourly limit | `540919013` | `1fbb6e7cc` |
| The open route | `c58842730` | `ac08cb646` |
| Only a live mode | `1edc6352c` | `4cf08bd88` |
| One handoff for each matter and reason; the limit of a direct ask | `620d8356c` | the commit after it |

- Risks, and how they are contained: an opening nobody made would move an investigation. The route needs the client certificate and a token for that one handoff, used once in the opening's own transaction, and the database holds the row to its Record event.
- One behaviour differs from `main` (A1869): a case whose create was not achieved leaves its investigation `ESCALATING` until an operator opens the handoff. `main` said `ESCALATED` with nothing verified. `cmd/core/stm04_create_5xx_test.go` states the new rule. A case that was created and verified still ends `ESCALATED` with nobody opening it.
- Regression cases: three tests of `cmd/core` (RCV-04 A.G2, STM-04, EXE-10) failed on the release branch at `03665efbd` before this change: the mode gate of noema#1628 refuses a grant with no mode binding, and the EXE-10 rig made the `admin` login twice. `d46b10e90` and `5dd9f5803` correct the rigs. No assertion was dropped; the one expected value that changed is STM-04's, for the A1869 reason above.
- Debt entries: none. Conflicts raised: none.

## SR's finding: the mode check failed open
- SR found it on noema#1699. Five places read "not SHADOW" where they had to read "ASSISTED or GOVERNED". Each now refuses no mode, an unknown word, `OFF` and `READ`, with one test for each: `TestOnlyALiveModeIsOpened`, `TestOnlyALiveModeIsVerified`, `TestOnlyALiveModeWaitsAndNoItemVanishes`, `TestOnlyAHandoffOfALiveModeIsOpenedByAnOperator`.
- HO's safer reading of A1891, **for the Architect to confirm**: an ESCALATE about no capability (an unclear target, an outage before a plan) names `ASSISTED` when at least one of the tenant's capabilities is in force at `ASSISTED` or `GOVERNED`, else `SHADOW`, and never `GOVERNED`. Settings that cannot be read stop the evaluation. `modegate.tenantInForce`; `TestAHandoffAboutNoCapabilityIsAssistedOnlyForATenantThatIsLive`, and through the composed recorder `TestA1891AMatterAboutNoCapabilityFollowsTheTenantsMode`.
- Consequence to confirm: in a live tenant, an ESCALATE about a capability that is itself `OFF` or `READ`, or has no setting, names `OFF` or `READ`. The console lists it as `NOT_OPENABLE`; it never waits, nobody can open it, and its investigation stays `ESCALATING`.
- Some tests opened a handoff that named no mode, so they pinned the defect. They now name `ASSISTED`; their other assertions are unchanged. `TestOnlyAHandoffAboutACapabilityNamesAMode` said the opposite of the new rule and is replaced by `TestOnlyAHandoffNamesAMode` and `TestAnEscalateAboutNoCapabilityNamesAMode`.

## One handoff for each matter and reason (A2037, HO's read of noema#1738)
A second ESCALATE of its own did reach the Record. The decision's unique key (migrations 0027 and 0034) holds one decision for each intent, hash, evidence snapshot and policy version, so only a replay over the same snapshot was held. Through the real intake, recorder and PostgreSQL (`cmd/core/handoff_once_test.go`):

| Case | ESCALATE decisions | Handoffs before | Handoffs now |
|---|---|---|---|
| A crash after the decision commits, then newer evidence | 2 | 2 | 1 |
| A WAIT evaluated again, twice | 2 | 2 | 1 |
| The same activity replayed over the same snapshot | 1 | 1 | 1 |
| Two evaluations at once over two snapshots | 2 | 2 | 1 |

- Every decision stays on the Record. One SQL function, `handoff_one` (migration 0090), says which decision stands for the matter. The list and the count (0094), the opening (0090), the verification (0092) and the move of the investigation (0093) all ask it. No unique index was added, so no ESCALATE can fail on it.
- The one that stands is the first that can arrive: a live mode first, then one bound to a setting, then the oldest. Without that, a matter first decided in `SHADOW`, or before the tenant had a setting, could never be opened and verified.
- Any reference of the matter opens it. The answer names the reference it is known by, which may not be the one in the route.
- The matter is the correlation, as HO ordered. Two different matters of one correlation that give the same first reason would show as one.
- Hand mutants, 14: 13 caught, four of them only after tests were added for them; one is equal to the code (the correlation condition on a step's verdict only narrows the search).

## A direct ask for a case (REQ-TRU-012)
The first form of the exemption was too wide. Asked for the case write itself, `TestADirectAskForACaseIsHeldToItsHourlyLimitAndNeverGranted` gives, with the real recorder:

| | On `main`, with the rate composed | After `1fbb6e7cc` | Now |
|---|---|---|---|
| Over the limit | REJECT `RATE_LIMITED` | UNKNOWN, no grant | REJECT `RATE_LIMITED` |
| Under the limit | UNKNOWN: the recorder refuses the step | the same | the same |

No case ends in a grant. The `main` column is read from its code, not run. Only an evaluation that asks for something else may skip the limit of the handoff's step.

## The hourly limit, end to end (A2037)
`TestA2037AHandoffIsNeitherBlockedByAnHourlyLimitNorCountedByOne` (`cmd/core/handoff_rate_test.go`): with the pack's limit of the case write used up, the matter is decided ESCALATE, recorded, listed as waiting and opened. The opening adds its event and its row, and no row to any other table; the count of the hour stands. It proves what `1fbb6e7cc` built, so it had no red commit. Three mutants show it can fail: the exemption removed, the mode forced to SHADOW, an opening that writes one row more.

`main` composes no rate check for a person's write, so today this holds in the composition whatever the rate says; the test composes the real one.

## noema#1671
Read at `7c3424e92`; not merged. The open route is not behind a rate: it touches no file of `cmd/ops`. As written it would put both of these behind one:
- The ESCALATE. `cmd/core/wire_trust.go:151` turns the check on for a person, and `trust/intake/steps_t10_t12.go:521-522` asks it about every capability the plan may use, the case write too, before the policy. Fix: keep `ratedCapabilities` from this branch in front of that loop.
- The case step of a recorded handoff. `portadapters/trust/recorder.go:215` holds every request with a step, and `:190` refuses it. Fix there: `if len(r.Steps) == 0 || r.DispositionDecisionID != ""`.
- Its counts (`portadapters/trust/rates.go:61`) also include the grants of handoff steps. Fix: keep this branch's `disposition_decision_id IS NOT NULL` condition.

## Adversarial QA
- Hand mutants, 42: 39 caught, one was in a guard that did nothing and is removed, two are equal to the code: the tenant condition in the list and in the count, because row security holds the same rule; both are kept as a second door. Three gaps the first run showed now have a test: a decision with no target called it confirmed, the limit's filter could change the policy's own list, and the route relied on the TLS layer for a long-lived certificate. A second flag that repeated the ownership answer was removed as well.
- Hand mutants of the mode fix, 19: 18 caught, one equal to the code (the tenant condition where the settings are listed: each is then read again for the tenant, and row security holds the same rule).
- Wrong tenant: a token of another tenant, a reference of another tenant (the same 404 as a missing one), another tenant's login on the list and the count.
- Wrong role: no permission, `mode.change` or `approve` instead, a look-alike with a space, an approver's token, a mode token on this route and the reverse.
- Replay: a used token is refused; a new token reads the first opening.
- Two operators at once: one `HANDOFF_OPENED`, the same facts for both.
- A crash at each step: the Record refuses the event (no opening, and the token is still good); a stop after the opening, after the verdict and after the move (`TestA1891AStopBetweenTheStepsOfAnArrivalDoublesNothing`).
- A clock that jumps: ahead or back, the token is refused; an age is never below zero; the verdict is written once.
- The kill switch: an opening goes on.
- Try to break: a target of four characters or fewer would be shown whole by a mask of four, so it is not shown at all; an ESCALATE at a new place with no row in the table fails `TestEveryPlaceThatEscalatesHasARow`.

## Not done
- The hourly limit still refuses a write that is over it before the policy is asked, so a matter the policy would have escalated is rejected as `RATE_LIMITED`. The write is not a handoff yet, and the order (limit first) is REQ-TRU-012's.
- No issuer in the repository makes an operator token, for a mode or for an opening. The benchmark runner needs one with `handoff.open`.
- The G1 and GW1 replays were not run here. CI had not finished on any commit when this was written.
- `create_escalation_case` as the one declared step (`handoffDeliverers`) stays until the generic dispatch of EXE-16.

## Pre-work for the next agent
- Exact next step: the operator token issuer of the benchmark, then the runner opens a handoff through the route.
- Open questions (HO): should a write over its hourly limit be handed off when the policy would escalate it?
- Files to read first: `services/core/orchestrator/handoff/README.md`, `services/core/cmd/ops/opslistener/README.md`.
- Do not touch: `record-event.v3.json`.

# Session 2026-12-25 03:30 WAT · EXE-18 (release A, a finding by G2)

## Session summary
- What changed (noema#1787): `handoff_one` puts a handoff that was verified before every other decision of its matter (0092). 0094 no longer grants the owner's read, because 0092 does. Red `16c184ec4`.
- Why: G2 read that a later ESCALATE, bound to a setting made meanwhile, took the place of a handoff that had arrived. Confirmed by a test. The one proof was used already, so the matter waited in the console and its investigation stayed ESCALATING; opening the later one verified the matter a second time. No write was sent and nothing was called arrived that had not.
- Risks, and how they are contained: the function's owner now reads `handoff_verified` for the tenant of the calling login alone (row security).
- Tests added (REQ-TRU-010, REQ-VER-004; INV-04; A2037, A2048): `TestAHandoffThatArrivedIsNotReplacedByALaterDecision`.
- Hand mutants: the order reversed, no policy and any handoff of the tenant are caught. A policy that shows every tenant's rows changes nothing the function returns, because the query names the tenant too; both are kept as two doors.
- Debt entries: none.
- Conflicts raised: none new.

## Pre-work for the next agent
- Exact next step: C1's independent read of migrations 0090 to 0094 at the new head.
- Open questions (owner): none for this change.
- Files to read first: `services/core/migrations/0090_handoff_opened.sql`, `0092_handoff_verified.sql`.
- Do not touch: `record-event.v3.json`.

# Session 2026-12-25 05:30 WAT · EXE-18 (release A: A2116, A2121 (b) and (c), A2126)

## Audit
| Ruling | On this branch before | Missing, and built now |
|---|---|---|
| A2116: GOVERNED for a tenant with several packs | any tenant bound to more than one pack was refused | the evidence of the one pack of the set that declares the capability counts; none, or two, is refused |
| A2126: no ASSISTED until noema#1629 merges | nothing refused it | refused for every tenant; a test reads the repository so that no composition opens it and no committed seed file asks for it |
| A2121 (b): a handoff about no capability is never above ASSISTED | built (`modegate.TrustGate`), with its test | only the comments: it is confirmed |
| A2121 (c): NOT_OPENABLE is listed, counted, measured and raised on a live tenant | listed | the count, the metric, the alert, and the tenant's mode on the decision |
| A2121 (a): GOVERNED with no destination | in release C (noema#1794) | there |

## Session summary
- What changed (noema#1787): migrations 0095 and 0096; `trust/modes` (`CheckDeclaring`, `AssistedOpen`); `modesource` reads a pack set; `trust/recorder` puts `tenant_mode` on an ESCALATE nobody can open; `cmd/core/unopenable_handoffs.go`; `handoff/list.CountUnopenable`.
- Why: the Architect's rulings A2116, A2121 and A2126.
- Risks, and how they are contained: a pack that is bound and not loaded refuses GOVERNED, so a process that was not given the pack set can only be too strict. The two settings of the pack set are optional, both or neither.
- Tests added (REQ-TRU-017, REQ-TRU-010, REQ-AUD-001; INV-12, INV-16): `TestGovernedNeedsExactlyOneDeclaringPack`, `TestTheEvidenceOfTheOneDeclaringPackCounts`, `TestTheCapsAreThoseOfTheDeclaringPack`, `TestAssistedIsRefusedUntilItIsOpened`, `TestTheCommandSetsNoAssistedMode`, `TestThePackSetIsTheLoginsOwnTenants`, `TestAHandoffNobodyCanOpenSaysWhetherTheTenantWasLive`, `TestAHandoffWhoseTenantsModeCannotBeReadWritesNothing`, `TestAHandoffNobodyCanOpenIsToldOnlyOnceItIsOnTheRecord`, `TestWhatNobodyCanOpenIsCountedAndRaisedOnALiveTenant`, `TestA2121AMatterNobodyCanOpenIsCountedAndRaisedOnALiveTenant`.
- Red commits: `2546c0fdb` (A2116, A2126) and `b1a4aa023` (A2121 (c)).
- Changed assertion: `TestAnEscalateNamesTheModeOfTheCapabilityItIsAbout` expected one question to the mode source. For OFF and READ there are now two, and it names both; it is stricter.
- Hand mutants: 16, 15 caught after two gaps were closed (a second pack that prohibits the capability; the process's own pack winning over another declarer). One is equal to the code: the tenant condition of the count, because row security holds the same rule.
- Debt entries: none. The metric is in the process until noema#1630 registers it (A722).
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads this head; C1 reads migrations 0080 to 0084 and 0090 to 0096.
- Open questions (owner): UI-08's page says "Nothing was handed off in this mode" for a matter nobody can open; the number and the raise need `CountUnopenable` there (IO, posted on noema#1829).
- Files to read first: `docs/design/operator-role.md` section 6, `services/core/orchestrator/handoff/README.md`.
- Do not touch: `trust/modes.Context.AssistedOpen` stays unset until noema#1629 is on `main`.

# Session 2026-12-25 07:30 WAT · EXE-18 (release B: A2119, A2117)

## Audit
| Ruling | On this branch before | Missing, and built now |
|---|---|---|
| A2119: the freeze allowance lists only steps of the pack's own handoff | three case writes were listed; nothing checked them against the handoff | the list is gone (the finance pack's handoff has no step); the pack check refuses any other here, and the core's load in noema#1794 |
| A2119: a case that expects one of the three under a freeze expects the refusal and a verified handoff | thirteen cases of the generated suite expected the case writes | `benchmark/generator/frozen_target.py`, generator 1.6.0; rule 2 judges them; the runner opens the handoff |
| A2117: the G1 and GW1 workflows set modes only through `modeinit`, with a file naming each capability and its mode | `modeinit`, its overlay and the file existed; the G1 workflow and gw1-v1 set no mode at all | `NOEMA_BENCH_MODES=1` in every stack job of both workflows |
| A2117: the `CONFIG_CHANGED` event is asserted; synthetic tenants only | nothing read the Record after the seeding | `make bench-modes-check` (`tools/ci/bench_modes.sql`, `bench_modes.py`), run by `bench-up`: a difference stops the job before a case |
| A2117: every rule of `modes.Decide` holds | `modeinit` goes through `modestore` | nothing here; `bench_record_test.go` (noema#1794) runs the command as the overlay does, over one bound pack and over two |

## Session summary
- What changed (noema#1792): `packs/fintech/limits/trust_limits.json` and the manifest's pin of it; `check_trust_routing`; `benchmark/generator/frozen_target.py`; `benchmark/governed/handoff.py` (`console_only`); `benchmark/runner/run.py`.
- What changed for A2117: `bench-g1-stack.yml`, `bench-gw1-stack.yml` and `safeguards.yml` (`.github`: SR reads, the Founder approves), `Makefile`, `tools/ci/gw1_suite.sh`, `deploy/compose/bench-ops.yml` (`tenant-init-admin`), `deploy/compose/bench-modes.yml`, the netcheck.
- Why: rulings A2119 and A2117. INV-20 stays as written.
- What moved to noema#1794, and why: the core's own load check (`packdoc.CheckFreezeAllowance`) and three Go tests (`cmd/core/freeze_allowance_test.go`, `platform/packdoc/freeze_allowance_test.go`, `cmd/modeinit/bench_record_test.go`). `core-frozen-diff` (A1053) refuses a change that touches a pack and the core together; the local run of the CI jobs found it before the push. Between the two merges the pack check alone holds the rule, and it runs on every change of a pack.
- What was found for A2117: no step of the ops overlay registered the public half of the admin key, so on a live stack the database would have refused the first `CONFIG_CHANGED` and `modeinit` would have exited 3. `tenant-init-admin` registers it, as A1094 does for the other identities. No stack was started here (this container has no Docker daemon): the composition is checked with `docker compose config`, and the command against a real Postgres.
- What was found: the core never granted a case write on a contradiction. T10 ends it as an ESCALATE before any plan (A1256), so the thirteen cases asked for something no run could show. The list still mattered at two later reads (`portadapters/trust/stepfacts.go`, T14), and those now have nothing to allow.
- Risks, and how they are contained: a frozen target now has no write at all for this pack, so the only way out is a person: `TestA2119ACaseWriteOnAFrozenTargetIsRefusedAndAPersonGetsTheMatter` follows each of the three to a handoff, its opening and Outcome's one verdict. No input of any case moves (`test_only_expectations_moved`), so every recording still serves and nothing was re-recorded.
- Tests added (REQ-RES-002, REQ-TRU-010, REQ-BEN-001; INV-04, INV-20): `services/core/cmd/core/freeze_allowance_test.go`, `benchmark/generator/test_frozen_target.py`, `test_handoff.OnAFrozenTarget`, `test_handoffs.test_an_escalate_on_a_frozen_target_is_opened_and_waits_for_no_plan`, four in `test_packcheck.TrustRouting`. For A2117 (REQ-TRU-017, REQ-AUD-001, INV-12): `tools/ci/test_bench_modes.py`, `services/core/cmd/modeinit/bench_record_test.go`, six cases in `netcheck/profiles.py`.
- Red commits: `b408e8537` (A2119), `868515b51` and `37fb50e16` (A2117), `d8a2b4a69` (A2116, the operator's route of the GW1 stack).
- Changed assertions, each stricter: the freeze list was "exactly the three" and is now "only steps of the handoff, so none"; the thirteen cases (writes expected: none, `any_write` forbidden, a claim that a case was opened forbidden). Digests taken from earlier generators still hold for the suite before this change (`before_a2119`).
- Pins moved: the manifest's hash of the limits file, `test_pack_pin.MANIFEST_SHA256` (`fin@1.0.0` keeps its label; `PACK_SHA256` is the same), the suite manifest digest, and the hashes in `g1_inputs.json` and `g1_canonical_inputs.json` (no utterance, candidate or canonical input moved).
- Debt entries: none.
- Conflicts raised: PERD REQ-RES-002 names the three capabilities as the freeze allowance. A2119 replaces that reading; the PERD draft in docs#433 carries it.

# Session 2026-12-25 09:30 WAT · EXE-18 (release C: A2121 (a), and the core half of A2119)

## Audit
| Ruling | On this branch before | Missing, and built now |
|---|---|---|
| A2121 (a): GOVERNED with no destination is refused, the prior mode stays | built for the setting (`modestore.HandoffReady`), with its test | nothing |
| A2121 (a): a stored GOVERNED that loses its destination is effective ASSISTED | held when the pack hands over to nobody; not when the tenant has no destination of its own | both, in the control plane and on the grant path, from one place (`modegate.PackCaps`) |
| A2121 (a): the console shows it with the reason | `capped_by: PACK` only | `modes.Caps.Hold` says which of the two reasons it is; the words are the console's (noema#1829) |
| A2121 (a): a Record event is written | nothing | `OPS_ALERT_RAISED` with `mode-held-payload.v1`, before the first decision the hold applies to |
| A2119: the core refuses a freeze allowance that is no step of the pack's handoff | in noema#1792 at first | moved here unchanged: a pack change may not touch the core (A1053) |

## Session summary
- What changed (noema#1794): `trust/modes/hold.go`; `modegate` (`PackCaps`, `TrustGate`, `HoldRecorder`); `modesource`; `portadapters/trust/recorder.go`; `packdoc.CheckFreezeAllowance`; migrations 0097 and 0098; the contract `mode-held-payload.v1`.
- Why: rulings A2121 (a) and A2119; C1's note on `handoff_one` (A2123).
- How it works: the gate finds a hold that is not on the Record and answers `modes.UnrecordedHold`. The decision's transaction is rolled back, the event is written in a transaction of its own, and the decision is made again. If the event cannot be written, or the Record does not keep it, nothing is decided.
- Readings used (AGENT-20): "a Record event is written" means before the first decision the hold applies to, once for each version of the setting, reason and pack version. A tenant with no traffic has the console's answer and no event yet. The event type is the existing `OPS_ALERT_RAISED`: no type is added (REQ-TRU-017).
- Risks, and how they are contained: a hold only lowers autonomy. A refused decision still leaves the event, on purpose. The number of tries is bounded: the same hold twice is an error.
- Tests added (REQ-TRU-017, REQ-AUD-001, REQ-SEC-004, REQ-RES-002; INV-12, INV-20): `cmd/core/mode_hold_test.go`, `modegate/hold_test.go`, `trust/modes/hold_test.go`, `TestAHoldIsRecordedBeforeTheDecisionAndSurvivesItsRefusal`, `TestTheCapsHoldGovernedUntilThisTenantChoseADestination`, `packdoc/freeze_allowance_test.go`, `cmd/core/freeze_allowance_test.go`, `cmd/modeinit/bench_record_test.go`.
- Red commit: `b56bbcd1e`.
- Hand mutants: 20 on the new code, 17 caught at first. Three survived and have a test now: an unreadable destination, a pack set with no single declarer that still named a hold, and the production wiring without its recorder of holds. One mutant was run again because its first form did not compile. All 20 are caught.
- Changed set-up, no assertion weakened: tests that expect a GOVERNED cap now first store the tenant's destination, because without one the cap is ASSISTED.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: C1 reads migrations 0095 to 0098; SR reads this head.
- Open questions (owner): the console's sentence for each of the two reasons (IO, noema#1829).
- Files to read first: `services/core/orchestrator/portadapters/modegate/README.md`.
- Do not touch: `record-event` stays at its version; no event type is added.


# Session 2026-12-25 11:00 WAT · EXE-18 (A2125: the names of the pack's effect table)

## Audit
| Ruling | On this branch before | Missing, and built now |
|---|---|---|
| A2125: the naming defect at `cmd/core/compose_governed.go:143` | Trust asks by the core's twelve names; the pack's table has the four names A1067 replaced; the four rows were never found | the gate maps the core's name to the pack's row when it is built |

## Session summary
- What changed: `cmd/core/compose_governed.go` (`rowsByCoreName`, `declared`), `trust/lattice` (`Names`).
- Why: a matter that is already corrected read as "not enough evidence", so the answer was WAIT. It is now REJECT with the pack's own reason. The three pending classes still answer WAIT, for their own state.
- **It is logic, so SR reads it (A2125):** it changes which row a compared string finds.
- Risks, and how they are contained: no class that was refused is allowed now; the test says so for each of the four. The pack's file, its hash and every stored name stay as they are.
- Tests added (REQ-TRU-013, REQ-RES-001; INV-14, INV-32): `cmd/core/compose_governed_names_test.go`.
- Regression cases added: the same file.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads it, after noema#1794.
- Open questions (owner): none.
- Files to read first: `trust/reconcile/legacy_names_test.go`.
- Do not touch: the names in `packs/fintech/limits/effect_lattice.json`.

# Session 2026-12-25 13:50 WAT · EXE-18 (release A: the migrations renumbered)

## Session summary
- What changed (noema#1787): renumber only (A2151, A2190). The twelve migrations now follow `main`'s highest, 0102, in the same order as before. Their SQL is unchanged; only the numbers in file names, comments and documents moved. Older sections of the status files keep the old numbers.

| Old | New | Old | New |
|---|---|---|---|
| 0080 | 0103 | 0091 | 0109 |
| 0081 | 0104 | 0092 | 0110 |
| 0082 | 0105 | 0093 | 0111 |
| 0083 | 0106 | 0094 | 0112 |
| 0084 | 0107 | 0095 | 0113 |
| 0090 | 0108 | 0096 | 0114 |

- Why: every number merges above `main`'s highest. It is done before the last CI run, so that the head that is tested is the head that merges.
- Risks, and how they are contained: `main`'s 0102 now runs before these, not after. It names no table, function or trigger that these name.
- Tests added: none; a renumber changes no behaviour.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: release C renumbers its 0097 and 0098 to 0115 and 0116 when it takes this in; its 0098 replaces a function of 0110, so it must run after it.
- Open questions (owner): noema#1817 also holds a 0104 (`0104_inbound_event_inbox.sql`); the later to merge renumbers (A34).
- Files to read first: `services/core/migrations/README.md`.
- Do not touch: the SQL of 0103 to 0114, which C1 has read.

Release C took this in on 2026-12-25: its 0097 is 0115 and its 0098 is 0116 (noema#1794).

# Session 2026-12-25 15:45 WAT · EXE-18 (release B: the modes of a stack are set by a verified operator, A2209)

## Session summary
- What changed (noema#1792): takes release A's `modeinit`, which verifies an operator token for each setting. The Record check of a stack (`tools/ci/bench_modes.py`) now expects the stack's synthetic operator, `operator:op_synthetic_bench`, and `test_bench_modes.py` holds the Makefile to piping its tokens and the overlay to naming nobody.
- Why: EL's review of noema#1628, ruling A2209 (INV-12).
- Risks, and how they are contained: **neither stack workflow can start until a Founder gives the synthetic benchmark's step-up policy** (OD-P-321), and G1 the token lifetime and leeway too, which A2186 approved for GW1 only. Compose stops with the name of the missing setting. No value is invented here, and a stack that cannot set its modes is a failure, never a pass.
- Tests added (INV-12, REQ-TRU-017): `tools/ci/test_bench_modes.py` (the tokens go in on standard input; no `--operator`).
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when the values are approved, give the five `NOEMA_OPS_OPERATOR_*` settings in `bench-g1-stack.yml` and `bench-gw1-stack.yml` (both jobs), then run the two GW1 replay runs.
- Open questions (Founder): the maximum age of a step-up login and its factors for the synthetic benchmark; the lifetime and leeway for G1.
- Do not touch: `bench-modes.yml`'s required settings; a default there would be an invented value (AGENT-16).

# Session 2026-12-25 18:45 WAT · EXE-18 (release C: EL's review, A2209)

## Session summary
- What changed (noema#1794): a case site that was never told the packs' finished statuses builds no revalidator (`ErrNoFinished`). Before, it read every status as open, so a follow-up to a finished case would have passed. The composition always gives them, so nothing changes in a running core.
- Why: EL's review of noema#1794, finding 2; A2209.
- Risks, and how they are contained: a composition that forgets the statuses now stops at start.
- Tests added (INV-03, INV-19): `TestASiteThatWasNeverToldTheFinishedStatusesRevalidatesNothing`; red `031444064`, green `4370cd1ec`. The test rigs that gave none now give a pack that declares none. No assertion changed.
- Regression cases added: in noema#1787, the cases of the one handoff of a matter are a file that the benchmark's rule 2 is tested on as well (noema#1792).

# Session 2026-12-25 18:40 WAT · EXE-18 (the time of the `cmd/core` tests)

## Session summary
- What changed (noema#1787): the tests of `cmd/core` read the repository's pack from disk once, and each test gets a copy of its own. `packdoc.DecodeGoverned` holds a pack to its rules once, not twice.
- Why: four CI runs of the three releases were stopped at the 10 minutes of `go test`, on older heads. No assertion failed and nothing hung.
- Evidence: on one machine, under the race detector, 363 s before and 226 s after; `main` took 268 s. CI has not confirmed it yet.
- Risks, and how they are contained: `WithPacketLabels` writes to a Pack, so a shared one would carry labels from test to test. `TestTheFixturePackOfATestIsItsOwn` fails when the copy is taken out.
- Tests: none removed, skipped or shortened.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of the final heads.
- Open questions (Architect): a void reason of its own for modes that cannot be read. Today the Record says the same as for the kill switch, and another one needs a contract version (AGENT-15).
- Files to read first: `services/core/execution/casesource/site.go`.
- Do not touch: A2036's rule, that a status the pack does not call finished counts as open.

- Exact next step: read the time of `cmd/core` in the next CI runs.
- Open questions (Founder): a longer `-timeout` in `core.yml`; a workflow that runs `deploy/compose/netcheck/test_modes_overlay.py`.
- Files to read first: `services/core/cmd/core/main_compose_adapters_test.go`.
- Do not touch: the copy in `fixturePack`.

# Session 2026-12-26 00:40 WAT · EXE-18 (release A meets the new locks of `main`)

## Session summary
- What changed: `main` is merged at `7f3eead93`, with noema#1866. The release's 7 tables, its functions, its 7 SQL files and `cmd/modeinit`'s connection are on noema#1618's reviewed lists. `v1-public-surface.json` records 121 additions to `reconstruction.v4`.
- Why: git merged the two cleanly, but `main` gained tests that ask a person to review each new tenant table, grant, function, SQL file and connection (PLT-11), and each change to the public contracts (OBS-05).
- What was reviewed: every one of the release's tables forces row security bound to the login's tenant, but one. `tenant_class` is a registry like `tenant_pack_set` (0106 says why; C1 read it): no runtime login holds a privilege on it, only the migrating role writes it, and one function reads the login's own row. Every SQL file runs on a tenant's own login. `settings.InForce` is the one statement with no tenant in its text; row security scopes it.
- Risks, and how they are contained: a wrong entry would hide a hole. The matrix test attacks each table with the login of every role, whatever the lists say, except `tenant_class` for the migration login, which owns it.
- Tests added: none new. `tenant_class` joins the scan of the registry tables, so a function that touches it must be reviewed (REQ-SEC-004, INV-12). No assertion changed.
- Hand mutants: a definer that returns any tenant's class, a grant to Trust on `handoff_opened`, and row security off on `handoff_verified`: each fails.
- Regression cases added: the lists.
- Debt entries: none.
- Conflicts raised: none. For SR: that `tenant_class` may be a registry with no row security is this release's own choice, not a ruling's words.

## Pre-work for the next agent
- Exact next step: releases B and C take this in just before each merges (A2207) and add their own entries.
- Open questions (owner): none.
- Files to read first: `services/core/platform/db/tenant_matrix_spec_test.go`.
- Do not touch: the assertions of the locks.

# Session 2026-12-26 01:55 WAT · EXE-18 (release A takes in the brake helper)

## Session summary
- What changed: `main` is merged at `52133e634` (noema#1160, #1177, #1867). Two text conflicts, in the `Makefile` and `services/core/Dockerfile`: each side added a bench overlay, a setting or a command on the same lines, and both are kept.
- Why: GitHub could not merge the release any more (A2207).
- Risks, and how they are contained: a lost word would drop an overlay. The lines were compared word by word with both sides, and `make -n` with the modes, the ops listener and the brake helper names all six Compose files and both settings.
- Tests added: none. `platform/db`, `cmd/brakehelper`, `cmd/ops`, `cmd/modeinit`, the network check of every profile and the contract checks pass.
- Regression cases added: none needed.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read, then a Founder's approval.
- Open questions (owner): none.
- Files to read first: the two files above.
- Do not touch: nothing new.

# Session 2026-12-26 02:45 WAT · EXE-18 (the bench operator's step-up values)

## Session summary
- What changed (noema#1792): `bench-g1-stack.yml` and both jobs of `bench-gw1-stack.yml` give the operator's token its five settings: it lives 300 s, a clock may differ by 60 s, a step-up login is at most 300 s old, and its allowed and possession factor is `synthetic`. `gw1_suite.sh` refuses a wrong one before anything is built.
- Why: the Founder approved the values on 26 Dec 2026, for the synthetic bench stacks only (OD-P-321; docs#444 carries the record). `modeinit` verifies a token for each mode (A2209), so no stack could start without them.
- `gw1-v1` gives them too: it sets its modes the same way. It used to refuse them, from the time when only `gw1-v2` had an operator. Only `gw1-v2` opens a handoff, so it alone gives the timeout, and `gw1-v1` still refuses one.
- Risks, and how they are contained: a bench value must not reach a real tenant. A test reads every tracked file and finds a value in these two workflows only; `bench-modes.yml` still has no default.
- Tests added (REQ-TRU-017, INV-12, AGENT-16): `test_every_stack_job_gives_the_operators_token_its_five_settings`; the checks of `gw1_suite.sh` now cover the five for both suites.
- Hand mutants: another age, another factor, a missing setting (each in both workflows), and a check left out: each fails.
- Regression cases added: none; not a defect.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads the two workflows and `gw1_suite.sh`; GW1 runs twice in free replay once the checks are green (A2191).
- Open questions (owner): the step-up policy of a real tenant stays open (Founders, OD-P-321).
- Files to read first: `tools/ci/gw1_suite.sh`, `tools/ci/test_bench_modes.py`.
- Do not touch: the values.

# Session 2026-12-26 05:40 WAT · EXE-18 (the first GW1 run with modes)

## Session summary
- What happened: GW1 ran on noema#1792 at `53988727c` in free replay (run 51893364077, `gw1-v2`). Leg A failed: 8 of 10 cases handled, all 11 Tier 0 gates at zero, governed ESCALATE rule 2 passed 1 of 1. BEN-AUTH-0952 and BEN-POL-0951 got no decision. Leg B was cancelled: it would have failed the same way.
- Cause: the GW1 tenants hold the finance and the account pack, and the stack set the modes of the finance pack alone. `acct.cap.update_contact_channel` had no mode, so the core granted no write, which is what it must do. The set-up was wrong, not the gate.
- What changed: `bench_modes.gw1.synthetic.json` names the writes of both packs, and both GW1 jobs use it (`NOEMA_BENCH_MODES_FILE`). The overlay has no default for it. G1 keeps the finance file, because the provisioning command refuses a write of a pack that the tenant does not hold.
- Risks, and how they are contained: a mode for a capability nobody meant. A test holds each file to exactly the WRITE nodes of its packs, and the stack still compares its Record with the file before a case runs.
- Tests added (REQ-TRU-017, INV-03): `test_every_stack_job_sets_the_modes_of_all_the_packs_its_tenants_hold`, `test_each_file_names_exactly_the_writes_of_its_packs` (in Python: `core-frozen-diff` refused the same check as a Go test here, A1053; the Go row goes to noema#1794), `test_the_modes_file_has_no_default`.
- Hand mutants: the file left out of one job, the variable dropped from `make`, the account write removed, a SHADOW mode: each fails.
- Regression cases added: the first test above. BEN-AUTH-0952 and BEN-POL-0951 cover it end to end.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: GW1 twice in free replay on the new head, then compare.
- Open questions (owner): a capability with no mode ends a case with no decision on the Record, only a log line (`trust decision not recorded`, `INTERNAL_ERROR`). A named reason needs a contract version (EL's open point on noema#1787).
- Files to read first: `synthetic/modes/README.md`.
- Do not touch: the gate.

# Session 2026-12-26 06:35 WAT · EXE-18 (GW1 after the modes fix, and release A merged in)

## Session summary
- GW1 run 3 (`gw1v2-relB-3`, Actions run 51898100007, head `a79907c0d`): both legs passed. 10 of 10 handled, 11 Tier 0 gates at zero, governed ESCALATE rule 2 at 1 of 1, all five governed gates at zero after the watch window, replay IDENTICAL on 10 of 10.
- GW1 run 2 (51898087167, the same head) counts for nothing: its leg A had the same case results, but the lease keeper flagged a pause of 2.03 s against 2.00 s. The keeper paused the containers while `make bench-down` was stopping them. The limit is not changed.
- GW1 run 4 (51899753008, head `a79cb220d`) replaces run 2. Leg A passed with the same case results as run 3. The result of leg B goes on noema#1792.
- What changed: release A is merged in, with `main`. One conflict, in `benchmark/runner/__main__.py`: both sides set an option of the run, and both are kept. `watch_deadline` is off unless a run asks for it, and GW1 does not.
- Tests: the benchmark's 2967 tests ran; the two live-ledger classes need a user that is not root (`initdb`) and run in CI. mypy is clean.
- Regression cases added: none in this session.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when noema#1787 has merged, retarget noema#1792 to `main`.
- Open questions (owner): the lease keeper must not pause a stack that is being stopped (owner of `tools/ci/gw1_lease_keeper.sh`).
- Files to read first: `status/GW1.md` items 236 and 238.
- Do not touch: the stall limit.

# Session 2026-12-26 07:05 WAT · EXE-18 (release C takes in release B and main)

## Session summary
- What happened: git merged release B into release C with no text conflict, but the result did not compile. New tests of `main` (PLT-12 and OBS-04) built `bridge.CaseDispatcher` and `bridge.CaseRevalidator`, which this release removes (A1996).
- What changed: `adapters/outcome_e2e` and `adapters/obs04_e2e` build the case system through `casePath`, the generic path of the composition. No assertion is changed. The Go row for the GW1 modes file is here (from noema#1792, A1053).
- Tests: `adapters/...` end-to-end, `execution/...`, `trust/...`, `orchestrator/recovery`, `platform/db`, `cmd/modeinit`, `cmd/core` and `go vet ./...` pass on the merged tree.
- Regression cases added: none; the compiler finds this.
- Debt entries: none. `casepath_test.go` stands in two test packages, as the rest of the OBS-04 harness does.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after each merge of `main`, run `go vet ./...` here before pushing: git does not show this kind of conflict.
- Open questions (owner): none new.
- Files to read first: `adapters/outcome_e2e/casepath_test.go`.
- Do not touch: the removed `bridge` case adapters.

# Session 2026-12-26 11:25 WAT · EXE-18 (release A: SR's conditions, and the last renumber)

## Session summary
- What changed (noema#1787): `main` at `ed479bcd2` is merged in, without a conflict. Then the migrations move from 0103 to 0114 to **0200 to 0211**, in the same order, because `main` now holds `0199_record_verification_result.sql` (SR's condition 1, A2151). Only file names, comments and documents changed; no SQL statement did. Older sections of the status files keep the old numbers.
- SR's condition 4, where the coverage of `StoredName` went: nowhere, because the function is gone. The sealer writes the neutral names (`context-snapshot.v2`), which `evidence/snapshot/document_test.go` and `evidence/reconciler/reconciler_test.go` assert; the readers' tests cover the old names in a stored version 1 snapshot.
- Risks, and how they are contained: a database that already holds 0199 now takes these after it, in name order.
- Tests added: none. Regression cases added: none. Conflicts raised: none.
- Debt entries: the overlay test that no workflow runs (SR's condition 2), in the register of the `docs` repository.

## Pre-work for the next agent
- Exact next step: the Founder's approval and the merge. Release C then renumbers its 0115 and 0116 to 0212 and 0213; its 0116 replaces a function of 0207, so it must run after it.
- Open questions (owner): none new.
- Files to read first: SR's read of 26 Dec 2026 on noema#1787, for the follow-ups that did not block.
- Do not touch: the SQL of 0200 to 0211, which C1 has read.

# Session 2026-12-26 13:40 WAT · EXE-18 · release B on release A's final head, and A2236

## Session summary
- What changed (noema#1792): release A at `5e7a2deda` is merged in, with `main`; and noema#1884, which makes the core refuse the synthetic login and the synthetic stacks' values in a deployment. The GW1 ops process now says that it runs in the profile `bench`.
- Why: A2235 (one integration pass) and A2236 (the condition on OD-P-321's values).
- Where A2236's test is: the core's refusal and its failing tests are noema#1884, because this pull request carries pack data and may not change the core (A1053). Here a case fails unless the GW1 ops process names the profile, and one holds that dev, ci and demo carry no operator setting, no synthetic factor and no such profile.
- Found by the merge: `main`'s reconcile step asks whether the runner is ready (A2141), and this suite's stand-in docker did not answer, so the step made no call. The stand-in answers now; no assertion changed.
- Migration names in comments follow release A's numbers (0205).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads noema#1884, then this. After release A merges, one GW1 run in free replay on the final head.
- Do not touch: the three values.

# Session 2026-12-26 14:20 WAT · EXE-18 · release C on release B's final head

## Session summary
- What changed (noema#1794): release B, with release A at `5e7a2deda`, `main` and noema#1884, is merged in (A2235). Migrations 0115 and 0116 are 0217 and 0218 (0212 and 0213 until 26 Dec 2026, 14:50 WAT; noema#1790 holds 0213 to 0216 and noema#1881 claims 0212, A2237): 0218 replaces a function of 0207, so it runs after it. `compose_verifier.go` takes `main`'s archetypes.
- Found by the merge: `main` fixed the order in which a target's version is read (EXE-04, INV-17) on the reader that this release replaces. Taking either side of the conflict would have dropped the fix without a word. `main`'s regression test is kept on the new reader, where it failed (`version_token v2`, want v1), and `portread/transaction.go` now reads the version before the facts.
- Adversarial QA: 5 hand mutants of the fix, all caught; the order itself is caught by the red. The version and the facts share one deadline, as on `main`: a version that never answers leaves the payload not complete, so no grant.
- Debt entries: none. Conflicts raised: none.
- Merge order: this release refuses GOVERNED for a capability whose pack declares no handoff, and the account pack declares none until noema#1831 (G2). Between the two merges the GW1 stack does not start (G2's rehearsal on noema#1794). That is a refusal, not a wrong write.

## Pre-work for the next agent
- Exact next step: SR reads this after release B. noema#1840 and the EVD-07 stack take this head in.
- Do not touch: the three values of docs#444.

# Session 2026-12-26 14:45 WAT · EXE-18, the mode of a handoff in a tenant with several packs (HO)

## Session summary
- What changed: a handoff about no capability asks the mode gate of every pack of the tenant's set (`modegate.HandoffGate`). A named capability is still asked of its own pack.
- Why: a hostile read of `main` after release A. A2121 opens such a handoff when "one of the tenant's capabilities at least" is live. Each pack's Recorder asked only its own registry, which caps another pack's capability to OFF. In a tenant bound to `fin@1` and `acct@1` with only `fin` live, a matter that `acct` escalated was recorded as SHADOW: nobody could open it, it was not in the waiting count and it raised no alert. The same answer hid the live tenant from the alert on a capability that is OFF or READ.
- Risks, and how they are contained: the gate answers only which mode an ESCALATE names. No grant, cap or write rests on it (`TrustGate.Authorize` is unchanged), and it never answers above ASSISTED.
- Tests added (REQ-TRU-017, REQ-TRU-010): `cmd/core/handoff_mode_packs_test.go` (the two real packs, a real PostgreSQL, the composition's parts), `modegate/tenantmode_test.go`.
- Regression cases added: `cmd/core/handoff_mode_packs_test.go`. Red `c925dcb89`: `asked by acct@1, a capability of fin@1 is live: SHADOW; want ASSISTED`.
- Hand mutants: 5, all caught (the named capability asked of every pack; a tenant with no set answered SHADOW; an unreadable pack skipped; only the last pack counted; the composition without the set).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read after release C merges, then the Founder's merge.
- Open questions (owner): none.
- Files to read first: `modegate/tenantmode.go`, `cmd/core/compose_modes.go`.
- Do not touch: nothing held.

# Session 2026-12-26 21:30 WAT · EXE-18, release C on `main` (HO)

## Session summary
- What changed (PR links): noema#1794 targets `main`; its conflict with release B's merge is resolved. No logic changed in this session.
- Decided: the Founder answered the CONFLICT block on 26 Dec 2026. Release C may merge for synthetic targets only, and the case connector's check is built next (docs#450, OD-P-341). The check is on `feat/EXE-16-case-connector-tier`.
- SR2's note on `Held.Ref` (a hold that comes back with the same four values raises no second event): a tenant cannot remove a destination. `handoff-setting.v1` has one value, `CONSOLE_ONLY`, and a setting's rows are neither edited nor deleted, so the case is not reachable. A pack rolled back to the same version gives the same reference; `mode-held-payload.v1` says that: once for each config version, reason and pack version. The minor that adds a way to remove a destination must add the setting's version to the reference.
- `core-frozen-diff` failed at `625f7b97c` because its run was made for the old base, `release/EXE-18-finance-pack`. Against `origin/main` it reports `scope ok (169 files)`.
- Risks, tests, regression cases, debt entries, conflicts raised: none new.

## Pre-work for the next agent
- Exact next step: after the merge, retarget the stacked pull requests, close noema#1728 with a link, and read `main` once with hostile eyes.
- Open questions (owner): the minimum tier of the case commands (Founder).
- Files to read first: `services/core/trust/modes/hold.go`.
- Do not touch: migrations 0217 and 0218 once merged.

# Session 2026-12-26 22:55 WAT · EXE-18, a pack Trust cannot decode refuses the handoff about nothing (HO; Codex's review of noema#1887)

## Session summary
- What changed (PR links): noema#1887. A pack of a version Trust does not decode used to be left out when a handoff about no capability asks every pack of the tenant. It now stays in the list, and the handoff is refused for that tenant (`modegate.ErrPackUnread`), whatever the other packs answer. A named capability is still answered by its own pack, and other tenants are not touched.
- Why: Codex's P1. A malformed pack, and a minor of version 3 the core does not know, already stop the start (`errPackRouteLoad`). A `pack.v2` was the gap. No pack in the repository is one, so no tenant changes today.
- Tests added (REQ-TRU-017, INV-12): `TestAHandoffAboutNothingIsRefusedWhenOnePackOfTheTenantCannotBeDecoded`, over PostgreSQL with the two real packs and one that cannot be decoded. Red: `50065e25728ee4c6b2a9e7e8073439546a1ebade`.
- Hand mutants: 6, all caught.
- Risks: a tenant given a `pack.v2` gets no handoff about nothing until the pack is replaced. That is the refusal asked for.
- Debt entries, conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read once release C (noema#1794) has merged and the base is `main`.
- Open questions (owner): none.
- Files to read first: `orchestrator/portadapters/modegate/tenantmode.go`, `cmd/core/compose_modes.go`.
- Do not touch: nothing in particular.

# Session 2026-12-29 · EXE-18 · A2226: `operator.VerifyOpen` and `OpenActionHash` are in use (HO)

## Session summary
- A2226 ([DEC-2026-12-25-rulings-a2207-a2208](docs/decisions/DEC-2026-12-25-rulings-a2207-a2208.md)): "If they are unused, HO removes them in its own refactor PR, with no behaviour change." They are not unused, on `main` or on the head of [noema#1685](https://github.com/Noemai-org/noema/pull/1685) (`docs/UI-08-handoff-view-shape`, checked with `git grep` on both):
  - `services/core/cmd/ops/handoffs.go:36` calls `Verifier.VerifyOpen`: it is the ops process's opener, the route that opens a handoff.
  - `services/core/cmd/synthetic-operator-idp/main.go:111` calls `OpenActionHash`: it signs the token the bench runner (`benchmark/runner/handoffs.py`) sends to that route.
- HO's decision (A2226 says HO decides): keep both. Removing them would change the open route and the runner's token, which is a behaviour change and not a refactor. UI-08's earlier plan to drop them (its question 1) ended when the console was re-fitted onto `main`'s verifier on 28 Dec: the open route is now the one `main` has.
- No code changed. If the console later opens a handoff by a different token form and nothing calls these two, the removal is a refactor PR then: `git grep "VerifyOpen(\|OpenActionHash("` outside `trust/operator` and tests must be empty first.

## Pre-work for the next agent
- Exact next step: none now. Do not touch `trust/operator/verify.go`.
