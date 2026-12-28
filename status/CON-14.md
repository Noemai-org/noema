# CON-14 · the channel connector and its simulator (HO slice)

State: In progress (draft PRs). SYNTHETIC targets only: every result here is "tested against a simulator" (A1877). No real workspace was used and none is claimed to work.

# Session 2026-12-24 · CON-14 · part 1, the simulator (`synthetic/mock_channel`, noema#1701)

## Audit (AGENTS §3a)

| Part | What `main` or the base already satisfies | What is missing |
|---|---|---|
| A synthetic channel target (A1877) | nothing: `synthetic/` has case, record, ledger, switch, destination and customer targets, none of a channel | `synthetic/mock_channel`, the channel face |
| A signed-webhook receiver with a receipt and a status read (CON-15) | `synthetic/webhook_relay` relays; it does not verify our signature, issue a receipt or answer a status | the hook face |
| Its own log of what arrived (A1885) | the pattern of `mock_destination` (a bench listener with its own credential, A959) | the truth route |
| The connector SDK and the suite | noema#1624 (CON-13), the base of this stack | nothing |

## Overlap (AGENTS §3b)
Every path is new: `synthetic/mock_channel/**` and this file. No open pull request edits them (branch list read on 24 Dec 2026). noema#1689 (the channel product-name guard) reads `services/core`, `contracts` and `packs`, not `synthetic/` or `status/`.

## Session summary
- What changed: noema#1701. A Go module of its own, standard library only: `internal/chat` (three methods, as documented), `internal/hook` (signed deliveries, signed receipts, signed status), `internal/world` (SYNTHETIC clock, append-only log, faults), `internal/bench` (control and truth), `cmd/mock-channel`.
- Why: a connector's failure handling must be tested against a target that misbehaves on demand (REQ-TST-004), and scoring needs a source other than the connector's own answers (A1885).
- Risks: a simulator can be wrong about the real service. The module's README lists what is copied from the documentation, what is assumed and what is not copied; the real check is CON-16.
- Tests added: AGENT-12, AGENT-25, REQ-TST-004, A959, A1877, A1885, in seven test files.
- Regression cases added: none (no bug fix).
- Debt entries: none.
- Conflicts raised: none.

## Red, green and QA
- Red: `9c9d640f1`, the tests alone; the packages do not build (`undefined: Open`, `Bench`, `Same`). Seen locally. **No CI job runs this module**, because `.github/workflows/mock-race.yml` has a fixed matrix that this task may not change. The handlers had been drafted before the tests were committed.
- Green: `go vet ./...` clean, `go test -race -count=1 ./...` ok, locally.
- Hand mutants: 17, all compiled, all killed at the end: the comparison of an empty credential, no replay window, a one-sided window, the signature ignored, the signature judged before the hold, metadata always shown, a cursor that repeats a message, a reader that may post, a false success that stores, a lag shown at once, a log lost at a restart, an arrival kept though not logged, a fault never counted down, a receiver that deduplicates, a status of any reference, an open bench and two equal credentials. The first pass left one survivor (the empty credential), which gave `TestAnEmptyCredentialNeverMatches`. Another showed that the start-up test could wait for ever; it has a deadline now.
- Boundary cases: no text, no JSON, a limit of 0, a foreign cursor, the exact edges of the replay window, a restart, a damaged log, a full disk, two equal credentials, every setting missing in turn.
- Try to break: a delivery held in flight past the replay window never lands, because the signature is judged when the delivery is taken. The truth is not served on the runtime listener at all, and the bench listener refuses every runtime credential.

## Pre-work for the next agent
- Exact next step: a CI job for the module (`mock-race.yml`, a founder-approved path), then a Compose service when the connectors are wired.
- Open questions: none for the simulator.
- Files to read first: `synthetic/mock_channel/README.md`.
- Do not touch: the log format, which the connector tests read.

# Session 2026-12-24 · CON-14 · part 2, the connector (`services/core/adapters/slack`)

## Audit (AGENTS §3a)

| Part of the brief | What `main` or the base already satisfies | Built here |
|---|---|---|
| Safe order, idempotency, read-back | `platform/connectorsdk` (noema#1624) | a `Target` for it |
| Post once with an opaque reference, read back in the one channel | nothing | `target.go`, `message.go` |
| Closed parameters, fixed wording (A1873) | nothing | `message.go` |
| Bounded client, no redirect, file credentials | `adapters/fineract` has its own; adapters may not import each other | `client.go` |
| Conformance run | the suite (noema#1624) | `harness_test.go`, `conformance_test.go` |

Overlap: all paths are new. noema#1689 refuses the product name in core paths except below an adapter directory that holds it; these paths pass (its guard was run on this tree, see QA). No file of `services/core` outside `adapters/slack` is changed, and no allowlist had to be extended.

## Session summary
- What changed: the connector, its tests and its README. Nothing is wired.
- Risks, and how they are contained: a message that is not visible after a restart cannot be known; the connector says unknown and the caller must not apply again (README, "Nothing is resent"). The simulator may differ from the real service (CON-16).
- Tests added: REQ-EXE-010, REQ-OPS-006, INV-07, INV-37, INV-38, AGENT-07, AGENT-08, AGENT-13, AGENT-21, US-06.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Red, green and QA
- Red: `045720ea9`, the tests with a stub. Seen failing in CI (job `tests (0)`): `config_test.go:36: slack: not built`, in `TestBindRefusesACredentialThatIsNotTheConfiguredAuthor`, and the same in the others. The connector had been drafted before the tests were committed.
- Conformance, tested against a simulator: all 23 safety checks pass, tier C. Missing: NO_ATOMIC_APPLY, NO_DEDUP_WINDOW, NO_PER_ORIGINAL_RULE, UNFENCED_OTHER_WRITERS, NO_AUTHORITATIVE_ABSENCE, FINALITY_UNKNOWN.
- Hand mutants: 29, all compiled, all killed at the end. Four survived the first pass and gave new assertions: links unfurled, the reader's workspace, an over-long answer, a missing parameter.

| Case | Test |
|---|---|
| Lost reply, timeout after the commit, restart: found, never a second message | `TestALostReplyOrARestartNeverMakesASecondMessage` |
| Not found stays unknown, nothing resent; a false success is not a delivery | `TestWhatCannotBeFoundStaysUnknownAndIsNotResent` |
| Copied metadata by another author | `TestACopyOfOurMetadataByAnotherAuthorIsNotADelivery` |
| Lost page, limited history, read errors, rate limit | `TestALookupThatIsCutShortIsUnknownAndSendsNothing` |
| More than one page, more pages than allowed, older than the lookback | `TestAHistoryLongerThanOnePageIsReadToItsEndOrIsUnknown` |
| Wrong tenant, subject, channel, prose, mention, control character, huge, empty | `TestNothingIsSentForARequestOutsideTheClosedSet` |
| Concurrent, two keys | `TestTheSameHandoffSentAtOnceIsOneMessage` |
| Wrong identity, swapped or shared credentials | `TestBindRefusesACredentialThatIsNotTheConfiguredAuthor` |
| Redirect, over-long answer | `TestNoRedirectIsFollowedAndNoLongAnswerIsRead` |

- Try to break: two processes that apply one handoff at the same instant can post twice, because the channel has no deduplication; the connector cannot close this. `evidence_refs` admits a long run of digits, so the caller must mask what it puts there (AGENT-13).

## Pre-work for the next agent
- Exact next step: decide the five limits, then wire the connector.
- Open questions (HO): the values of Timeout, MaxAnswerBytes, PageLimit, MaxPages and Lookback; two apps for the two credentials.
- Files to read first: `services/core/adapters/slack/README.md`.
- Do not touch: the format of the reference in the metadata, which finds messages already posted.

# Session 2026-12-28 · CON-14 (IO, review findings on #1701 at head `2f44ead08`)

| Finding | Answer |
|---|---|
| EL P1 (25 Dec): the base `feat/CON-13-connector-sdk-conformance` merged; retarget to `main` | Done before this session (the PR targets `main`; SR2 confirms, A941). |
| EL P2 (`cmd/mock-channel/main.go`): `fatal` logs `err.Error()` (A1310) | Fixed. `fatal` takes a fixed phrase written at the call and the names of settings, and logs nothing else; the text of an error (a parsed value, a path) is never logged. Red `TestARefusalToStartLogsNoErrorTextAndNoValue` (fails at `main_test.go:121`, "a log file that cannot be opened: the refusal carries error text or a value"), then green. The older test, which wants a `MOCK_CHANNEL_` name and "must differ" in the output, passes unchanged. |
| EL P1 and SR2 condition 3 (non-blocking): no CI job runs this module's tests | Not fixable by IO: `.github/workflows/mock-race.yml` is a protected path (Founder-approved, IL's, `.github` needs SR). The module's tests pass locally: `go vet ./...` and `go test ./...` in `synthetic/mock_channel`, after the merge of `main`. |
| CI at `2f44ead08`: `core-frozen-diff` red, `core` cancelled (HO, 25 Dec) | The run was given the old base at the retarget. This push merges `main` and gets fresh runs; the diff against `main` is 18 files, none in the core (HO's local check). |
| SR2 condition 2: the channel work stays parked (A2043, A2191) | Not fixable by IO: Architect and Founder. |
| Codex (bench-only, fault-plan validation, "documented receiver contract") | Not fixable by IO: needs the receiver contract and the un-parking decision (Architect, Founder). The module is bench-only: no Compose profile or deployable names it. |

# Session 2026-12-28 · CON-14 part 2 (IO, review findings on #1703 at head `2685433c2`)

| Finding | Answer |
|---|---|
| EL P2 (25 Dec, `target.go` `scan`, `begin`/`sent`): a message posted before the lookback window, or before a restart, is not seen, so `Read` answers `none-seen`, `Write` accepts `ExpectedVersion == none-seen` and a second post of the same handoff is possible; name it with an owner (AGENT-08) | **Named.** The duplicate-post path: (1) a handoff whose first message is older than `Lookback`, or was posted before a restart (the per-process `sent` map is gone), is read as `none-seen`; (2) two processes applying one handoff at the same instant (the channel has no deduplication, as "Try to break" says). The read is never claimed as proof: `absence_proven` is `false`, so Outcome does not turn `none-seen` into "not delivered" on this connector's word. What closes it after a restart is outside this PR: the one-grant rule of the execution layer (#1720, SR2 checked it holds there) and the read-back. **Owner: HO**, with the Founder's value for `Lookback` (open question above; AGENT-16: IO does not choose it). A second post is still possible inside that gap; this PR does not claim otherwise. |
| EL P2 (`slack.go` `address`): `Config.Synthetic` turns off https-only; confirm no non-test composition can set it | In this PR nothing but tests builds `slack.Config`. The question is open in #1718: its `adapters/handoffs/handoffs.go` decodes a `"synthetic"` member of the deployment targets file into `Synthetic` (see my comment on #1718). Not fixable in this PR (the file is not in this allowlist). |
| SR (24 Dec): `Config.Synthetic` must never be settable from tenant settings | Same as above: tenant settings (#1702, TRU-25) carry no such member; the deployment targets file does, in #1718. |
| Codex: absence from a paginated or lagging history is UNKNOWN; restart and multi-process tests; real provider contract | The connector already answers unknown for an incomplete scan (`TestAHistoryLongerThanOnePageIsReadToItsEndOrIsUnknown`, `TestALookupThatIsCutShortIsUnknownAndSendsNothing`). The multi-process and restart guarantee, and a real provider's contract, need the durable effect ledger and the un-parking decision: not fixable by IO (Architect, Founder; A2043, A2191). |
| SR2: merge after #1701; channel work parked | Not fixable by IO: merge order and the park (Architect, Founder). This push merges #1701's new head (no conflict in meaning; `status/CON-14.md` kept both sides). |
