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
