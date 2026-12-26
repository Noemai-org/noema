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
