# G2 · g2-test-digits (29 Dec 2026)

Release branch folding , per the Architect's order (A2378, A941): their bases had already merged or their work belongs to one family. Merge commits of each member branch onto current main; conflicts only in status logs (kept both sides) and where main already carried a later change (main's kept).

Two tests: runs of 5, 64, 65, 1000 and 20000 digits (stars then the last four; time bounded; idempotent), and long runs inside a reference, between words, split by a thin space, full-width and two scripts mixed (five digits never survive; the guard accepts the masked string). Hand mutant run: Limit changed from 4 to 5 makes the first test fail; reverted. The mutant also showed the first failure message could panic on the shortest run; the message is fixed.

Attack pass: `git diff --stat origin/main...HEAD` read; the tests below run on PG17; hand mutants are named in the PR body only where they were run.
Not done: the guard's own refusal of a long run is covered by guard_test.go and is not repeated
