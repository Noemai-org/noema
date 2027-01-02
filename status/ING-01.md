
# Session 2027-01-01 (locks, tier 1: G2) · ING-01 (BO2)

## Session summary
- What changed: `services/core/execution/ledger/g2_lock_test.go`, four tests for G2 (no change is sent without a valid, unexpired, unused grant for exactly that change). No production code changed.
- Ladder, per design v4.3 §19: (1) the locks are named: the spend's unique constraints, the committed idempotency record, the stored receipt, the Record's GRANT_SPENT event, the window check (`controller.go` E2), the params binding (`boundParams`, `planStillBound`). (1a) Correction (SR2, 2 Jan 2027): the lock that holds when every lock in that list is off is the grant's own status. `spend()` reads `decision_grant.status` and returns a replay for any status other than ISSUED (`services/core/execution/ledger/spend.go:104-106`, `if status != statusIssued`). The Record's GRANT_SPENT event is the evidence of the spend, not the lock that stops the second write; the ladder test now names and asserts the status. (2) Each is taken off in the test itself (`TestG2WithEachEarlierLockOffTheNextLockStopsTheSecondWrite` drops the constraints, deletes the idempotency record, the receipt and the spend row, one after the other) and the target's own log (`w.target.count()`) is read after each step: it stays at one write. (3) Hand mutants run against the tests, each seen failing: window check off (`TestG2AGrantPastItsWindowIsNeverSentAndTheTargetsLogIsEmpty` fails), replay answer off (`TestG2ASecondExecute…` and the ladder test fail), both params-hash checks off (`TestG2AGrantForAnotherChangeIsNeverSent` fails, a receipt is issued). A mutant of only one params check passes, because the two checks overlap; both were mutated together.
- The red was observed in a local run against a local PostgreSQL (not in CI); the CI record (red commit, then green) is not yet made, so G2 stays TARGET (design §19 rule 6). These tests pass on an unchanged main, so there is no red commit to push; the mutants are the red.
- Risks: none to production (test-only). The ladder test disables triggers as the test admin on a throwaway database, never on a shared one.
- Tests added: REQ-EXE-001, REQ-EXE-002, INV-03, INV-17.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: name these four tests in `benchmark/third_party_agent/scripted/guarantees.json` `lock_tests` for G2 once #1908 merges (the register is on that branch); the tests already named there stay.
- Do not touch: `integ/gw1`.
