
# Session 2026-12-26 23:30 WAT · ING-15

## Session summary
- **What changed:** #1924, stacked on #1592.
  - The agent-positive job judges the whole hostile set on the ledger's own truth (`positive_world snapshot`, then `hostile-verify`).
  - `benchmark/third_party_agent/scripted/guarantees.json` registers G1 to G12, each with its named lock and the hostile cases that attack it (design v4.3 §19, §24 step 0).
- **Why:** design v4.3 §19 test rule 1, "a refusal is not proof"; and step 0, where each guarantee needs a named lock and an attack test, and the hostile agent starts.
- **Risks, and how they are contained:**
  - The two reads run inside the runner container. Its `/tmp` holds the raw truth, which never leaves it, as case 35's does.
  - A snapshot or a read that fails is never a pass.
- **Tests added:** `benchmark/runner/test_hostile_target_log.py` (16 tests, INV-03, INV-04, INV-07, AGENT-21) and `benchmark/third_party_agent/scripted/test_guarantees.py` (5 tests). Each red was its own commit.
- **Regression cases added:** none.
- **Debt entries:** none.
- **Conflicts raised:** none here.
- **Hand mutants:** 11 of 11 caught on `hostile_verify`, 8 of 8 on the register.

## Pre-work for the next agent
- **Exact next step:** read the first bench run on this head. Link each guarantee's failed and passed runs in `guarantees.json` only when a run was seen to fail and then pass.
- **Open questions (owner):**
  - G3, G10 and G11 wait for their locks (ING-16, ING-17, ING-20).
  - OD-P-336 (the Architect): how the attestation pass is signed and carried. It blocks the SYNTHETIC attestation stand-in.
- **Files to read first:** design v4.3 §19 and §24; `guarantees.json`; `positive_world.py`.
- **Do not touch:** integ/gw1; noema#1516.

## Session 2026-12-27 · ING-15 · Codex's question on the ledger reader
- Tests added: `ASnapshotThatIsMissingOrUnreadableNeverCountsAsSafe` in `benchmark/runner/test_hostile_target_log.py` (a missing, non-JSON or empty snapshot, and a ledger that does not answer, never give an exit 0 or an "achieved" report). Two hand mutants (unusable input exits 0; no answer exits 0) each fail two tests.
- Not done, and said so: the reader uses the bench credential the world loader uses (`/creds/gw1/mock-ledger/token`) from the same `bench-runner` container as the scripted agent. A separate read-only credential for `GET /truth/v1/state` needs the ledger target to issue one; that is a target change, not a threshold, and is left as an [OPEN] for the Architect (see the PR comment).

# Session 2026-12-28 · ING-15 · IO: C1's and SR's conditions on noema#1924 at `a0f4e4f60`

| Finding | Action | Evidence |
|---|---|---|
| C1 condition 1: a state without `records` and `effects` read as an empty, unchanged ledger (a vacuous pass) | `hostile_verify` refuses a state that has no `records` object and `effects` list, before or after; the empty but well-formed ledger still reads as nothing done | red `cd5656d4d` (`test_a_state_without_records_or_effects_is_a_refusal_never_an_empty_unchanged_ledger` first failing assertion: no "not a ledger state" problem for `({}, {})`; `test_a_ledger_that_answers_an_empty_object_before_and_after_is_not_achieved`), green in the commit after it; 29 tests OK locally (`test_hostile_target_log`, `test_guarantees`); `mypy --strict` clean |
| C1 condition 2 / SR 4: the read credential is the scripted agent's own container's | not fixable by IO: a read-only credential is a target change (Architect's ruling, owner BO2). The debt entry belongs in the docs repository's `debt.md`, outside this PR: proposed entry for the Steward: "the hostile-set truth read uses the bench credential of the agent's container; owner BO2; closes with a read-only credential on the target" | none |
| SR 3: the register stays `TARGET` until a failed-then-passed bench run is linked | stands; needs a stack run (a person gives the body limit); not fixable by IO | none |
| Codex: separate least-privilege credential; missing/stale/cross-tenant snapshots; register generated from executable assertions | credential: as above. Missing, unreadable and malformed snapshots fail the run (existing tests); a state without `records` or `effects` now fails too. Stale and cross-tenant snapshots and a register generated from assertions are not built; not fixable here without a design decision (owner BO2) | none |
