# ING-17: the commitment's second window check (noema#1857)

Date: 2026-12-26 · Owner: BO2 · Status: draft PR. This file records the work; it defines no requirement.

## Audit against `main` (AGENTS §3a)

| done_when item (ING-17, the commitment part) | What `main` has | What this PR adds |
|---|---|---|
| The commitment transaction with the second grant-expiry check (A2079, design v4.3 §11.1 step 1) | E2 checks `not_before <= now < expires_at` before the slow steps. The spend checks nothing. | The spend transaction checks the grant's whole window, on the same clock: `outsideWindow` in `execution/ledger/spend.go`. An unparsable bound is no window. The Controller voids the grant as EXPIRED. |

**Overlap (AGENTS §3b):** none on `spend.go` or `controller.go` among the open PRs I own. #1588 also edits `ledger/spend.go` (`agentRefusal`), in a different function. Whichever merges second merges `main`.

# Session 2026-12-26 · ING-17

## Session summary
- **What changed:**
  - the red `42be5242e`;
  - the green `32ea75317`, which checks the window on both sides, adds the tests at its exact edges, and moves the tests into existing files so the neutrality baseline does not grow.
- **Why:** SR's conditions 2 and 3. The unparsable-expiry branch had no test, and the body claimed `not_before <= now < expires_at` while the code checked only the upper bound.
- **Risks:** none new. A grant that is not valid yet at the commitment was spent before this change; it is now refused, and nothing is written.
- **Tests added:**
  - `TestTheCommitmentRefusesAGrantWhoseExpiryDoesNotParse`;
  - `TestTheCommitmentRefusesAGrantThatIsNotValidYet`;
  - `TestTheCommitmentWindowIsHalfOpen`.

  They cover ING-17 (b), A2079 and INV-03, and the two database tests read the database: no spend, no idempotency record, no spend or dispatch event, and the grant still ISSUED.
- **Debt entries:** none.
- **Conflicts raised:** none.

## Adversarial QA
- **Red seen failing in CI:** [job 160701841063](https://github.com/Noemai-org/noema/actions/runs/51975984845/job/160701841063), `TestTheCommitmentRefusesAGrantThatIsNotValidYet`. The first failing assertion is `commit_window_test.go:48: ... {Spent:true ...}`.
- **Hand mutants, each caught:**
  - the `not_before` check removed;
  - each bound's parse failure ignored;
  - `!now.Before(expires)` changed to `now.After(expires)`;
  - `now.Before(notBefore)` changed to `!now.After(notBefore)`.
- **Two edge mutants survived the first database test.** The rig's tick clock moves on every read, so a database test can never land exactly on a bound. The edges are therefore tested on the pure function, and that test catches both.
- **Boundaries:** one nanosecond each side of both bounds, exactly at each bound, and each bound unparsable.
- **Try to break it:** a clock that moves back between E2 and the commitment is now refused at the commitment. A grant whose bounds were tampered with fails its signature before this point.

## Pre-work for the next agent
- **Exact next step:** SR reads the green. This is non-test logic in `execution/ledger`.
- **Files to read first:** `execution/ledger/spend.go` (`outsideWindow`).
- **Do not touch:** E2 in `execution/controller/controller.go`. It is the first check, and this is the second.

## CONFLICT DETECTED: the late-send window (26 Dec 2026, BO2)

The late-send window that this PR does not close, raised by Codex on this PR and on docs#441.

```
CONFLICT DETECTED
Affected IDs: ING-17, INV-03, INV-07, AGENT-08, A2079, A2080, design v4.3 §11.2 and story S28
Statements in conflict: "nothing is sent after it" (A2080; design v4.3 §11.2, the send-by time) vs what a check in Noema's own process can enforce: a process that freezes inside the transport, after its last look at the context and before the request's bytes leave, can send them after the deadline (Codex on #1857 and docs#441, 26 Dec 2026)
Evidence: services/core/execution/controller/controller.go, send(): the deadline is checked, then the context bounds Dispatch; no check stands between the transport's last context check and the socket write
Proposed alternatives: (1) the target enforces it: a connector qualifies for a deadline-bound capability only if the target refuses an expired request atomically with the effect (an expiry or generation it checks); blast radius: connector qualification, the capability floors, S28. (2) the idempotency key carries it: a late first send and any later attempt share the effect's slot key, and the guarantee is stated as one effect, not as no late send; blast radius: the guarantee wording of G6 and S28, and Outcome's settling rule. (3) recovery never authorises a new attempt on a deadline-bound capability while the first attempt is UNKNOWN, whatever a read shows, and the case goes to a person; blast radius: Outcome and the handoff path
Safer reading applied meanwhile (AGENT-20): the code comment, the status file and the PR body claim only what the check does (no send after the deadline if the process is past it at the check); the PR is not cited as closing the late-send race, and G6 keeps its lock as built, not as proved
Decision required from: Architect (the guarantee's wording, with the Founder)
```

# Session 2026-12-27 · ING-17 · the late-send window under v4.3 §11.2 (Founder ruling 6, 27 Dec; docs#441 merged)

## Session summary
- Ruling applied: v4.3 §11.2. Noema narrows the window (the commitment's send-by deadline is the network call's own deadline; a process that wakes late fails before it sends). An automatic second attempt is allowed only where the target has a fence: a version check, a repeat key per effect, or expiry at the target. Without a fence a person decides.
- Audit of `main` (82bfc3337): no code path makes an automatic second attempt. A retry needs a new proposal, a new grant and a new spend (Q7, AGENT-08, `execution/controller/types.go:187`), and the key is kept: `TestRetryUnderANewGrantKeepsTheKeyAndIncrementsTheAttempt` (`execution/ledger/ledger_test.go:284`) pins the repeat key per effect. So the rule holds today by there being no automatic retry, and this PR adds none (AGENT-03). A future automatic retry must read a declared fence from the connector's description and must refuse without one; that gate belongs to the PR that adds the retry.
- What this push changes: main removed the case system (`bridge.CaseDispatcher`), so the late-send test (`TestACommitmentThatWakesAfterItsDeadlineSendsNothing`) no longer compiled. It now sends through a plain `wireDispatcher` over HTTP to a SYNTHETIC target that counts writes on its own side. The assertion is unchanged: the target receives no request after the commitment's deadline.
- Not run here: the DB-backed ledger tests (no database in this container); CI runs them. A770: red not observed in CI for this repair; it is a compile repair, and the red state was main's own build break.
- Not done, said so: the fence declaration on the connector description (a contract change, its own PR under AGENT-15) and the person-decides screen text.

## Pre-work for the next agent
- Exact next step: SR reads the late-send test repair and the PR text; the PR that builds an automatic retry adds the fence gate, red first.
- Do not touch: the send-by deadline path in `execution/controller`.

# Session 2026-12-27 · ING-17 · the fence-gate test (Founder wave, BO2 item 4; design v4.3 §11.2)
- What changed: `TestAnUnknownOutcomeIsNeverFollowedByAnAutomaticSecondWriteWithoutAFence` (`services/core/execution/ledger/ledger_test.go`). The target answers 503 (OUTCOME_UNKNOWN); the connector declares no fence. The clock then runs on (a minute, an hour, two hours), the sweeper runs and the same grant is executed again each time; the target must have received exactly one write and the ledger exactly one receipt. The count is the target's own (A2282, INV-07).
- Why it is not red at the head: no code retries automatically, so the test passes on today's code. That is the honest state: a red test for a rule that today's code cannot break would need an invented fence declaration (a contract change, AGENT-15, its own PR). What this test does is fail the day anyone adds an automatic second attempt without a fence, which is what the rule forbids.
- Not shown here, said plainly: the ledger tests need the `pgsodium` schema for the Record append, which this container's database does not have, so I could not run this test or a hand mutant locally. CI runs it. The hand mutant to run (and to read in CI's log if I push it as its own red commit) is a second `Out.Dispatch` call after a 5xx in `execution/controller/controller.go:548`; the target count must then read 2.
- Next: the fence declaration (a contract change) and the person-decides screen text, each its own PR.
- CI finding on `f5bc799c0` (tests (2)): the fence test's first run failed at `ledger_test.go:755`: once the clock passed the grant's expiry, a second Execute of the spent grant answered `Void:EXPIRED, Replayed:false`, not a replay. The target had still received one write. My assertion on the answer was too narrow; the test now accepts a replay or an expired void and keeps the real assertion (the target's own count stays 1, one receipt). This is a correction of my test, not a weakening of what it proves.

## Merge of main (G2-core, noema#1830), 28 Dec 2026 (BO2, A2199 standing authority)
- `execution/controller/controller.go`: main's circuit permit (`permit.settle(result, callerLeft)`) and this PR's `send` both changed the dispatch. `send` now returns the result and whether the caller left; the permit settles from it. A send that is never made (the grant's deadline has passed) returns `true`, so the circuit's call is given back, not counted as the target's failure: nothing was sent, so it says nothing about the target. New test `TestTheCallerLeavingIsToldApartFromTheStepsOwnTimeout` and an added assertion in `TestASendPastItsDeadlineIsNeverMadeAndIsUnknown`.
- `execution/ledger/spend.go`: this PR's second window check stays; main's scoped-brake read (`brake.Mark`, `kill_switch_engaged_at`) replaces the plain kill-switch read.
- Not run locally: the database-backed ledger tests (no `pgsodium`); CI is the evidence. The controller suite passes locally under `-race`.
