# EXE-18 · handoff connectors: registry, dispatcher, read-back source, kinds (HO slice)

State: In progress (draft PR noema#1713; the list of kinds is a second pull request stacked on it). Every result here is "tested against a simulator" (A1877). Nothing is wired.

# Session 2026-12-24 · EXE-18 · the core side

## Audit (AGENTS §3a)

| Part of the brief | What the base already satisfies | Built here |
|---|---|---|
| Four operations, safe send order, idempotency | `platform/connectorsdk`, `adapters/slack`, `adapters/webhook` | nothing |
| The gate on the connector's qualification | `execution/connector/handoff.go` | nothing; the controller calls it before the dispatcher |
| Which connector a tenant has | nothing | `registry.go`: one file, one lookup by tenant and connector ID |
| `controller.Dispatcher` for `deliver_handoff` | `execution/bridge` serves the case capabilities only | `dispatch.go` |
| The read-back rows of a handoff | the port `evidence/effectread.Source` | `source.go`, the same shape without the import |

Overlap: the package is new and no open pull request edits it. It was split from `adapters/handoffs` because the core and a connector may not change in one pull request (A1053).

## Session summary
- What changed: `services/core/execution/handoffconn/**`. Nothing is wired and no file that existed is changed.
- Why: A1870, one interface for every destination; REQ-EXE-006, REQ-EXE-007, REQ-EXE-010, REQ-CAP-007.
- Risks, and how they are contained: a connector's memory of what it sent ends with its process, so a new dispatch of a delivery the target does not show would send again. The controller's grant and key stop it; the README says so.
- Tests added: INV-07, INV-12, INV-14, INV-37, AGENT-07, AGENT-08, AGENT-13, AGENT-16, US-06, REQ-EXE-006, REQ-EXE-007.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Red, green and QA
- Red: `72a4c0062`, the tests with a stub; first failure `dispatch_test.go:93: handoffconn: not built` in `TestEachAnswerOfAConnectorIsTheTransportClassItIs`. Seen failing in CI, job `tests (2)`. The code had been drafted before the tests were committed. The table's case for sends at once, and the cases with a kind that accepts anything, came with the green commit.
- Hand mutants: 52, all compiled and killed at the end. Four survivors of the first pass gave new cases: the registry's own tenant and member rules, hidden behind the SDK's, and a bare handoff reference as a subject.

| Case | Test |
|---|---|
| Send once, replay, another key, two rows never | shared table, "a handoff is sent once and read back" |
| Lost reply, same and new process | shared table, "a lost reply is found and never sent again" |
| Concurrent | shared table, "the same handoff sent at once is one delivery" |
| Success with nothing held; not found is not absent | shared table, "what cannot be found stays unknown and is not resent" |
| Wrong tenant, unknown connector, no connector | shared table, "only the tenant's own connector is selected" |
| Prose, mention, control character, unmasked target, one name more or fewer | shared table, "only the closed parameters are sent" |
| A third kind with no other file changed | `TestAThirdKindOfConnectorPassesTheTableWithNoChangeToTheCoreOrTheAdapters` |
| Every answer to its transport class; one apply a call | `TestEachAnswerOfAConnectorIsTheTransportClassItIs` |
| Not bound, unreadable state, incomplete request | `TestARequestThatCannotBeSentSendsNothing` |
| Not known never becomes absent | `TestTheSourceNeverTurnsNotKnownIntoAbsent` |
| Bad file, no value in the error | `TestATargetsFileThatIsNotExactlyRightIsRefusedWithoutAValueInTheError` |
| Unset setting | `TestAnUnsetSettingIsAnEmptyRegistryThatIsReported` |

- The slot key: the first draft refused a request with no slot key, which every handoff has. HO found it before the green; the shared table now sends with none.
- Try to break: a targets file that maps two tenants to one destination is accepted; the connectors stay separate, but the destination is shared. It is the deployment's statement, and nothing here can tell that it is wrong.

## Pre-work for the next agent
- Exact next step: set `Dispatcher.ConnectorRef` to the reference that `controller.DispatchRequest` gets on `feat/EXE-18-handoff-plan`; then wire `Load`, the dispatcher and the source in `cmd/core`.
- Open questions (HO): the evidence entity name of the read-back binding (`Source.Entity` is a setting of the caller); where `ConnectorOf` reads the connector of a sent handoff.
- Files to read first: `services/core/execution/handoffconn/README.md`.
- Do not touch: `handofftest`. A kind that does not pass the table is changed, not the table.

# Session 2026-12-28 · EXE-18 handoff connectors (IO, review findings on #1713 at head `d91e93253`)

| Finding | Answer |
|---|---|
| SR2 blocking condition 1 (26 Dec) (`source.go:51`): a connector's own word becomes proof of absence: `FindAbsent` maps to `ABSENT_AUTHORITATIVE` without reading the signed qualification record (A1900; AGENTS §14); give `Source` the qualification reader and answer `NOT_YET_KNOWN` unless `ProvesAbsence(now)` | Fixed. `Source` has `Quals` (a `controller.Qualifier`) and `Clock`; an "absent" stands only when the record of the connector and `deliver_handoff` allows it now. With no reader, no clock, no record, an unreadable record, one that lists `NO_AUTHORITATIVE_ABSENCE` and an expired one it is `NOT_YET_KNOWN`. Red commit: the new `TestAConnectorsOwnWordIsNeverProofOfAbsence` does not build (`unknown field Quals`; the same commit also carries a slip of mine, a 3-for-4 assignment on `EffectRows`, that the green commit corrects), then green. 5 hand mutants, all killed (the record's leave removed; the read error ignored; a missing reader or clock treated as leave; the wrong command asked; the check dropped). The old row "proven absent" now runs with a record that allows it: the assertion is unchanged. This also answers EL's P2 test request: a connector with no proven absence never yields `ABSENT_AUTHORITATIVE`. `ProvesAbsence` (#1705) now has a non-test caller. |
| EL P2 (`dispatch.go:63`): `req.TargetRef` is compared with the handoff subject only when it starts with `noema.handoff:`; the Dispatcher should refuse a target it does not recognise | **Not changed, by design, and tested the other way**: the plan's target of a handoff step is the matter the decision was about (`x.record:...`), not the handoff, so refusing every target that is not `noema.handoff:` would refuse every real delivery; `TestARequestThatCannotBeSentSendsNothing` (its last case) pins that a matter's target is acknowledged. What binds the delivery is the closed `handoff_ref` parameter, which the plan source takes from the Record (#1716) and the dispatcher checks against any `noema.handoff:` target it is given. A new rule here would be a change of the design (A1884): needs HO's ruling. |
| EL P2 and SR (24 Dec): after a restart the connectors' in-process `sent` memory is gone, so protection rests on #1720's one-grant rule | Not fixable here: it is the rule of #1720 (SR checked it holds there). Nothing in this PR resends. |
| SR2 blocking condition 2: rebuild on `main`, the base #1712 conflicts and will not merge | Not fixable by IO: HO's rebuild once release A (#1787) is in `main` (A2184, A2185). |
| SR2 (release C): the webhook's absence rests on `Config.Absence`, a deployment declaration the signed record does not govern | Closed by the fix above: whatever the connector declares, `Source` now needs the signed record's leave before it answers `ABSENT_AUTHORITATIVE`. |

# Session 2026-12-24 · EXE-18 · the list of kinds (draft PR noema#1718, stacked on noema#1713)

## Session summary
- What changed: `services/core/adapters/handoffs/**`. No other file of `services/core` changes and nothing is wired.
- Why: A1870; the core takes the list as an argument and names no kind.
- Risks, and how they are contained: a loose configuration could reach a wrong place, so every member is required, exact, not null and without a default; no error holds a value.
- Tests added: REQ-CAP-007, INV-07, INV-12, INV-14, INV-37, INV-38, AGENT-13, AGENT-16, US-06.
- Regression cases added: none. Debt entries: none in the register; the code that starts the simulator now exists in three test packages. Conflicts raised: none.

## Red, green and QA
- Red: `5e0bc7eec`, the tests with a stub: `table.go:138: NOEMA_HANDOFF_TARGETS_FILE cannot be used: target 1 has a config its kind does not accept`. Seen failing in CI, job `tests (0)`. The code had been drafted before the tests were committed.
- Hand mutants: 28, all compiled and killed at the end. Survivors of the first pass removed two redundant checks and gave new cases: a target that is not a simulator with `synthetic` missing or null, numbers that wrap to a small positive duration, and the declared window reaching the connector.

| Case | Test |
|---|---|
| Both kinds over the core's table, unchanged; a kind without a target fails | `TestEveryKindPassesTheSameTable` |
| Every member missing, null, of another type, in capitals, empty | `TestEachMemberIsRequiredAndOfItsOwnType` |
| Repeated or unknown member, data after it, cut short, wrapping numbers, plain http, another host | `TestAConfigurationThatIsNotExactlyRightIsRefused` |
| A credential file that is empty or not there | `TestACredentialIsAFileThatHoldsSomething` |
| Absence declared in part | `TestAnAbsenceIsDeclaredWholeOrNotAtAll` |

## Pre-work for the next agent
- Exact next step: wire `handoffs.Builders()` into `handoffconn.Load` in `cmd/core`.
- Open questions (HO): the values of `timeout_ms`, `max_answer_bytes`, `page_limit`, `max_pages` and `lookback_seconds`. The product-name guard of noema#1689 allows a product's name only in a directory named after it, so it needs to allow `adapters/handoffs/handoffs.go` as well.
- Files to read first: `services/core/adapters/handoffs/README.md`.
- Do not touch: the shared table.

# Session 2026-12-28 · EXE-18 the list of kinds (IO, review findings on #1718 at head `585301720`)

| Finding | Answer |
|---|---|
| EL P2 (`adapters/handoffs/handoffs.go:118-125`): `held()` reads every credential file in full with `os.ReadFile` and has no size bound; bound it, "for example 64 KiB" | **Not fixable by IO: needs the Founder's value.** A maximum size for a credential file is a limit (AGENT-16), and I will not choose it. Today the read is only to check the file is readable and not empty, and the connectors read the file again at each use. Owner: Founder (the value), HO (the change). |
| EL P2 (`handoffs.go`): the same files are in #1721, "merge only"; two open PRs carrying the same new files will conflict or be reviewed twice | Not fixable by IO: which one closes is HO's (A2184: nothing is closed before the release merges). |
| EL P2 on #1703 / SR (24 Dec): confirm that `Config.Synthetic` is not settable from the targets file outside the bench profile | **It is settable here**, and I do not close it: `synthetic` is a required member of each kind's configuration (`chat` and `hook` in `handoffs.go` copy it into `slack.Config` and `webhook.Config`), so a deployment's targets file can switch off https-only and the public-address check. The file is the operator's, not a tenant's (nothing in tenant settings can reach it). Closing it needs a ruling on how a build knows it is the bench profile: no such setting exists in the core (`NOEMA_PROFILE` and the like do not exist), and adding one is a new setting (AGENT-14, AGENT-16). **Needs ruling: the Architect.** Proposed safe default, not applied: the registry refuses `synthetic: true` unless a bench-only setting is set. |
| SR (24 Dec): the webhook's absence-proof settings sit in the deployment targets file, not in the signed qualification record: a possible conflict with A1890 and A1900; config values with no default are Founder data (AGENT-16) | The first half is closed in #1713 (`Source` needs the signed record's leave before it answers absent). The second half stands: the five limits and the three absence facts are the Founder's values; this PR holds none. |
| SR2 condition 2: run the #1794 neutrality guard on the rebuilt branch | Not possible yet: #1794's guard is not in this tree and the branch is not rebuilt. `tools/ci/neutrality_guard.py` as it is at this head exits 0 on this tree (mode blocking, the findings of the baseline). To run again at the rebuild (HO). |
| SR2 condition 1: merge after #1713 and its absence fix; EL: leaves draft, #1713 merges first, retarget | The absence fix is in #1713 now (this push merges its new head). The rest is not IO's. |
