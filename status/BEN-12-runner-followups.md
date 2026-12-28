# BEN-12 · runner-followups (28 Dec 2026)

Follow-up to the review on noema#1675 (carried by #1830, merged). `_land_reversal` and `_move_source` raise their coded `CaseError` where an `assert isinstance` stood; `_execute` records `held_states` before `fixtures.load` (also the finding on noema#1735).

Files: `benchmark/runner/run.py`, `benchmark/runner/test_run_followups.py`, the status file
Tests: `pytest benchmark/runner/test_run_followups.py test_run.py` passes (49 tests); the held-state test failed before the fix; the red commit's other two tests read the code from the wrong attribute and were corrected in the green commit
Review items not answered by this PR stay with their owners on noema#1675.
