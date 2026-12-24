# CON-15 · the signed webhook connector (HO slice)

State: In progress (draft PR noema#1707). SYNTHETIC targets only: every result here is "tested against a simulator" (A1877). No real receiver was used.

# Session 2026-12-24 · CON-15

## Audit (AGENTS §3a)

| Part of the brief | What `main` or the base already satisfies | Built here |
|---|---|---|
| Safe order, idempotency, read-back, the port for a proof of absence | `platform/connectorsdk` (noema#1624) | a `Target`, and a prover when absence is declared |
| A receiver to test against | the webhook face of `synthetic/mock_channel` (noema#1701) | nothing |
| Signed delivery, signed receipt, signed status | nothing | `sign.go`, `target.go` |
| Closed parameters | the same rule in `adapters/slack/message.go`; adapters may not import each other | `message.go` (a second copy) |
| Address safety | nothing for a resolved address | `client.go` |

Overlap: all paths are new and no open pull request edits them. No file of `services/core` outside `adapters/webhook` is changed.

## Session summary
- What changed: the connector, its tests and its README. Nothing is wired.
- Risks, and how they are contained: a wrong declaration of the replay window could allow a second delivery, so nothing is declared by default; the memory of what was signed is per process, so nothing is proven after a restart.
- Tests added: REQ-EXE-010, REQ-OPS-006, INV-07, INV-37, INV-38, AGENT-07, AGENT-08, AGENT-13, AGENT-16, AGENT-21, US-06.
- Regression cases added: none. Conflicts raised: none.
- Debt entries: none in the register. The parameter rules and the test harness exist twice, once in each handoff connector; they could move to the SDK, which was outside this task's paths.

## Red, green and QA
- Red: `c839df03a`, the tests with a stub. Seen failing in CI (job `tests (1)`): `config_test.go:39: webhook: not built`, in `TestBindRefusesAnotherReceiverAndACredentialThatDoesNotWork`, and the same in the others. The connector had been drafted before the tests were committed. `address_test.go` and `receiver_test.go` test unexported code and came with the green commit, so they were never seen failing in CI.
- Conformance, tested against a simulator: all 23 safety checks pass in both runs, tier C. The missing guarantees are in the README.
- Hand mutants: 41, all compiled, all killed at the end. Survivors of the first pass: a held delivery under another key, one word in two credentials, a proof against a status that holds a delivery, and a branch for over-long answers that was redundant and was removed.

| Case | Test |
|---|---|
| Lost or late reply, error after the commit, bare 200, bad receipt, restart: found, never sent again | `TestWhatTheReceiverHoldsIsFoundAndNeverSentAgain` |
| A bare 200 or a valid receipt with nothing held stays unknown | `TestAnAcknowledgementWithoutTheStatusStaysUnknownAndIsNotResent` |
| Absence at the edge of the window, after a restart, with no declaration, with a bad status | `TestAbsenceIsProvenOnlyAfterTheReplayWindowAndOnlyIfDeclared` |
| A valid receipt rules out a proof of absence | `TestAReceiptThatVerifiesRulesOutAProofOfAbsence` |
| What a receipt and a status must bind | `TestAReceiptBindsTheReferenceAndTheBody`, `TestAStatusIsReadOnlyIfItIsAboutUsAndAgreesWithItself` |
| Wrong tenant, handoff, prose, mention, control character, huge, missing | `TestNothingIsSentForARequestOutsideTheClosedSet` |
| Concurrent, two keys | `TestTheSameHandoffSentAtOnceIsOneDelivery` |
| Clock skew | `TestARefusalIsNotASuccessAndALateSignatureDoesNotStopTheConnector` |
| Private address, name that resolves to one, redirect | `TestOnlyAPublicAddressIsConnectedTo`, `TestANameThatResolvesToAPrivateAddressGetsNothing`, `TestNoRedirectIsFollowedAndNoErrorCarriesACredential` |

- Try to break: two processes that apply one handoff at once can both deliver; that is why `SoleSender` must be declared before absence can be proven. A replayed old status cannot prove absence, because its signed `as_of` is old.

## Pre-work for the next agent
- Exact next step: decide the values below, then wire the connector.
- Open questions (HO): the values of Timeout and MaxAnswerBytes; who declares ReplayWindow and StatusLag for a receiver; whether a receiver on a private address is ever allowed; whether a receipt alone should count (it does not here).
- Files to read first: `services/core/adapters/webhook/README.md`.
- Do not touch: the format of the delivery reference, which finds deliveries already made.
