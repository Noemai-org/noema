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
