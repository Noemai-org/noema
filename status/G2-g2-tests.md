# G2 · g2-tests (29 Dec 2026)

Release branch folding  [#1669](https://github.com/Noemai-org/noema/pull/1669) [#1684](https://github.com/Noemai-org/noema/pull/1684), per the Architect's order (A2378, A941): their bases had already merged or their work belongs to one family. Merge commits of each member branch onto current main; conflicts only in status logs (kept both sides) and where main already carried a later change (main's kept).

Adds `keyslot_internal_test.go` and four rows in `attempts_test.go` (two or three other codes, with and without the prohibited code). The contract and packcheck parts of #1669 are already on main. `go test ./platform/alerting ./understanding/interpreter` pass on PG17; lint, neutrality, network guard clean. No hand mutant of these rows was run; the one for the counter (`len(p.Reasons) > 1 ||`) was run earlier for the G2 cleanup release.

Attack pass: `git diff --stat origin/main...HEAD` read; the tests below run on PG17; hand mutants are named in the PR body only where they were run.
Not done: the other open items on #1669 and #1684 (paged-read test, reviewer steps) stay open; the paged-read test is a separate PR.
