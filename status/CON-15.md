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

# Session 2026-12-28 · CON-15 (IO, review findings on #1707 at head `746fc1312`)

| Finding | Answer |
|---|---|
| EL P2 and SR (24, 25 Dec): `signedBy` checks the MAC but not that `t` is digits | Fixed: `signedBy` accepts a time only as unsigned digits that fit an int64 (`wholeSecondsOnly`). Red `TestAReceiverSignatureWhoseTimeIsNotWholeSecondsIsNotAccepted` (fails first at `receiver_test.go:202`, "a signature with the time \"\" was accepted"), then green. |
| EL P2 / SR: `Read` accepts a signed status of any age, so a replayed old "no deliveries" status could stand | **Not fixable by IO: needs the Founder's value.** A freshness bound on the receiver's time against our clock is a limit (AGENT-16), and `signedBy`'s own comment says the receiver's clock is deliberately not judged against ours (the two clocks differ). What holds without a value: a proof of absence needs a status whose `as_of` is after our signing time plus the declared horizon (`prover.Absent`, killed by `TestAbsenceIsProvenOnlyAfterTheReplayWindowAndOnlyIfDeclared` and `TestADeclaredLagIsPartOfTheProof`), and in one process a second send of the handoff is refused whatever `Read` says (`begin`). After a restart nothing is remembered, so a replayed old status could make `Read` answer none-seen: that rests on the one-grant rule of the execution layer (#1720) and on https with a receiver credential (a replay needs a man in the middle). Owner for the bound: Founder (value), HO (wiring). |
| EL P2: `address_test.go` and `receiver_test.go` were never seen failing (they came with the green): add a mutant run | Done, run locally on this head (`/…/adapters/webhook`, the 7 tests of the two files, `go test -run`). 14 hand mutants: loopback, private and link-local addresses treated as public; the dial-time public-address check removed; redirects followed; the receipt's body digest not compared; the receipt's delivery reference not compared; a status about another handoff accepted; a status of another account accepted; a status that disagrees with itself accepted; the three credentials allowed to be the same word; absence proven against a status that holds a delivery; the status signature not checked — **13 killed by those two files**. One survived them, "absence proven before the horizon" (the `asOf.After(signedAt+horizon)` test removed); the package's other tests kill it (`TestTheConformanceSuiteWithADeclaredAbsence`, `TestAbsenceIsProvenOnlyAfterTheReplayWindowAndOnlyIfDeclared`, `TestADeclaredLagIsPartOfTheProof`). The two files still came with the green and were not seen failing in CI as written: the mutant run is the evidence for them (A770), not a red. |
| SR2: merge after #1703; the channel work stays parked; `Absent` rests on `Config.Absence` (a deployment declaration), reported against #1713 | Not fixable by IO: merge order, the park (Architect, Founder), and the absence question is #1713's. This push merges #1703's new head. |
| Codex (restart could resend; nonce/replay; key rotation; SSRF/DNS; independent receiver) | Not fixable by IO: needs the durable ledger and a real receiver (un-parking decision, Architect and Founder). The connector stays unqualified and unwired. SSRF: `TestOnlyAPublicAddressIsConnectedTo` and `TestANameThatResolvesToAPrivateAddressGetsNothing` hold the address checks; redirects are refused. |
