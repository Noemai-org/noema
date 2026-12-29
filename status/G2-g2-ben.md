# G2 · g2-ben (29 Dec 2026)

Release branch folding  [#1643](https://github.com/Noemai-org/noema/pull/1643) [#1675](https://github.com/Noemai-org/noema/pull/1675) [#1683](https://github.com/Noemai-org/noema/pull/1683), per the Architect's order (A2378, A941): their bases had already merged or their work belongs to one family. Merge commits of each member branch onto current main; conflicts only in status logs (kept both sides) and where main already carried a later change (main's kept).

Adds `benchmark/runner/test_landing_guard.py` and one README line. The `run.py` change of two members is not carried: main already refuses with a coded CaseError (from the G2 cleanup release). `pytest benchmark/runner/test_landing_guard.py benchmark/runner/test_run_followups.py`: 3 passed. This test imports only `benchmark.runner.run`.

Attack pass: `git diff --stat origin/main...HEAD` read; the tests below run on PG17; hand mutants are named in the PR body only where they were run.
Not done: the runner transport types (A2395, BO1's); the other open items on the three PRs stay with their owners.
