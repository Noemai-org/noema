# EXE-18 · The handoff core (HO)

State: In review as a stack of draft pull requests. Each part has its own file: `status/EXE-18-*.md`, `status/TRU-25*.md`, `status/CON-14.md`, `status/CON-15.md`, `status/EXE-16.md`. This file holds what covers the whole: the audit, the compatibility matrix, the proof of each required property and the split of EXE-16.

# Session 2026-12-24 · EXE-18

## Audit against `main` (24 Dec 2026)
| Required | On `main` before | Built in |
|---|---|---|
| A handoff made from the Record, opened once by an operator | No | noema#1696, #1699 |
| A tenant's versioned choice of destination, changed by an authenticated operator | No | noema#1702, #1726 |
| The decision names the choice and the mode it was made under | No | noema#1706, #1719 |
| ESCALATED only after proof; an alert otherwise | No: ESCALATED came without proof | noema#1710, #1711 |
| Pack-declared steps and terminal statuses, unknown status closed | No | noema#1705, #1708 |
| The tier exemption, from the signed record only | No | noema#1700 |
| Generic dispatch and revalidation, with parity | Governed writes only | noema#1709, #1704 |
| Slack-shaped and signed-webhook connectors, each with a simulator | No | noema#1701, #1703, #1707, #1713, #1718 |
| The outbound network of the core | No | noema#1714 |
| One delivery: decided, sent once, read back | No | noema#1715, #1716, #1717, #1720, #1722, #1724 |
| The console's list | No | noema#1723 |
| Handoff steps in the packs | No | `acct`: noema#1725. `fin`: noema#1727, held |
| GOVERNED refused without a step and a destination | No | noema#1728, held by noema#1727 |
| The contract wording | No | noema#1729 |

## Does the pack data change a recorded model request?
No, measured for both packs: every G1 and GW1 request is served by the committed recordings. Nothing was re-recorded.

## Compatibility matrix (A1863)
| Shape | Change | Old reader, new data | New reader, old data | Stored history |
|---|---|---|---|---|
| `record-event.v4` 4.13 | `HANDOFF_OPENED` added | refuses the new type | reads it | not touched |
| `pack.v3` 3.1 | `DELIVER_HANDOFF`, `handoff` added | refuses a pack that uses them | reads it, same result | packs keep their versions |
| `connector-qualification-record` 1.2 | `safety_checks_passed` added | refuses the record: no send | reads it: no handoff | records are not signed again |
| Handoff setting, alert and verdict payloads | new files | not applicable | not applicable | none |
| `DECISION_MADE` payload | the setting and the mode of an ESCALATE | reads the event; the extra members are not shown | an ESCALATE recorded without them is never sent to a channel. If its investigation is still ESCALATING, one "not configured" alert is raised | not touched |
| `integration-contract` 3.0, `handoff-delivered` 1.0 | new version, new file | refuses | refuses | none |
| Migrations 0090 to 0096 | tables and functions added, forward only | an older core does not call them | needs them | no row is rewritten |

Deploy the core, with its migrations, before a pack at 3.1 is served and before a 1.2 record is signed.

## The proof of each required property
| Property | Test |
|---|---|
| A lost reply, a retry, a crash or a new process sends no second message | `TestALostReplyIsFoundAndNeverSentAgain`, `TestACrashAfterTheSendNeverSendsASecondMessage`, `TestTwoWorkersSendOneMessage`, `TestAHandoffIsDeliveredOnceProvenAndOnlyThenEscalated` |
| A second start after the engine's retention (A1861) | `TestASecondRunOfTheSameInvestigationSendsNoSecondMessage`: the delivery is driven by the Record, and a second decision meets the first one's key |
| A new investigation sends its own (A1883) | `TestANewInvestigationSendsItsOwn` |
| Absence not proven: nothing is resent, and it is shown | `TestADeliveryThatCannotBeProvenIsNeverResentAndStaysEscalating`, `TestWhatCannotBeFoundStaysUnknownAndIsNotResent` |
| SHADOW sends nothing, and ASSISTED nothing without its approver | `TestADeliveryWhoseOwnModeIsAssistedIsNotSentWithoutItsApprover`, `TestShadowAndConsoleHandoffsAreLeftAlone`, `TestWhatStopsADeliverySendsNothing` |
| The kill switch stops the send, not the console; clearing it sends nothing | `TestTheKillSwitchStopsAGrantedSendAndClearingItSendsNothing` |
| A freeze allows the declared handoff alone | `TestUnderAFreezeTrustItselfGrantsTheDeliveryAlone` |
| One tenant's handoff never reaches another's channel | `TestAHandoffNeverGoesThroughAnotherTenantsConnector`, `TestOneTenantsHandoffIsNeverAnothers`, `TestATargetsFileGivesEachTenantItsOwnConnectors` |
| A message holds references and codes only, and no mention | `TestAMessageHoldsReferencesAndCodesAndNothingElse`, `TestADeliveryCarriesTheClosedSetAndNothingElse`, `TestADeliveredHandoffIsOneMessageWithFixedWordingAndOneReference` |
| A refund labelled as a handoff is refused at load; the exemption is the signed record's | `tools/packcheck/test_exe18_handoff.py`, `TestClaimingTheHandoffArchetypeChangesNothing`, `TestAHandoffDispatchesOnlyOnBothStatementsOfTheRecord` |
| An expired qualification stops the send | `TestAHandoffQualificationLostBetweenBindAndE7StopsTheSend`, `TestAQualificationThatLapsesBetweenBindAndE7IsARefusalAtE7` |
| A third connector with no core file edited (A1900) | `TestAThirdKindOfConnectorPassesTheTableWithNoChangeToTheCoreOrTheAdapters`; every composed delivery test runs over all three |

"Works" here means: tested against a simulator. No real Slack or enterprise system was used (A1877).

## EXE-16: the split proposed to EL, its owner
| Part | Who |
|---|---|
| Generic dispatcher and revalidator, and their parity proof | HO: noema#1709, #1704 |
| Wiring them in place of the case-specific ones, and retiring those | EL, after the parity pull requests merge |
| `buildWorker` | EL, EXE-19 |
| `buildEscalatePorts` and the old escalate path (A1893) | HO, after the `fin` pack declares its handoff: until then that pack uses them |

noema#1464 overlaps noema#1704; EL closes one of the two.

## This session's change
- What changed: this file, and `cmd/core/wire_handoff_again_test.go`.
- The tests are of behaviour that was there, so there is no red run. Their strength is shown by hand mutants of `compose_plansource_handoff.go`: the handoff's reference in the key (a second message arrives, killed), one key for every investigation (the second's message is swallowed, killed).
- Found: a second decision while the first send is not known gets a grant, and Execution voids it with `BINDING_MISMATCH` and a `SECURITY_EVENT`. That is safe. The event is noise in this one case, and the second handoff reads FAILED while the first reads UNKNOWN.

## Pre-work for the next agent
- Exact next step: the rulings on noema#1727. Open questions: OD-P-284 to OD-P-297, and HO's proposal under OD-P-216, in the docs pull request of EXE-18.
- Files to read first: this file, then `orchestrator/handoff/delivery`. Do not touch: a stored event, a merged migration, a recording.
