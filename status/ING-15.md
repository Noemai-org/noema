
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
