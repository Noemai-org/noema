# G2 · g2-amb (29 Dec 2026)

Release branch folding  [#1670](https://github.com/Noemai-org/noema/pull/1670) [#1676](https://github.com/Noemai-org/noema/pull/1676) [#1679](https://github.com/Noemai-org/noema/pull/1679) [#1680](https://github.com/Noemai-org/noema/pull/1680), per the Architect's order (A2378, A941): their bases had already merged or their work belongs to one family. Merge commits of each member branch onto current main; conflicts only in status logs (kept both sides) and where main already carried a later change (main's kept).

Adds TestAMB03TheRequestIDOfOneQuestionGivesAnotherQuestionItsOwnDecision. #1680's change to `askUnresolved` (REJECT without a decision ID accepted) is not carried: main refuses it since #1964 (in #1970), and its test row duplicated keys main already has. Checks run locally: `go vet ./cmd/core ./orchestrator`, the new test and `TestAnAnswerAnUnresolvedIntentCannotHaveMovesNothing` pass on PG17. Hand mutant: have the handler reuse the first decision ID and the test fails.

Attack pass: `git diff --stat origin/main...HEAD` read; the tests below run on PG17; a hand mutant of each added test is described in the PR body.
Not done: the other open items on the four PRs (reviewer steps, decisions) stay with their owners.
