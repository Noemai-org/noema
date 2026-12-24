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
