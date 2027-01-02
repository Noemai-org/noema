# G2 · g2-exe19 (29 Dec 2026)

Release branch folding  [#1899](https://github.com/Noemai-org/noema/pull/1899) [#1901](https://github.com/Noemai-org/noema/pull/1901), per the Architect's order (A2378, A941): their bases had already merged or their work belongs to one family. Merge commits of each member branch onto current main; conflicts only in status logs (kept both sides) and where main already carried a later change (main's kept).

Carried: the gate's context `over` that ends calls still inside when a drain gives up (`wire_worker.go`); `stopWorker` and `drainOnStop` (`worker_run.go`); `serveAndDrain` (`serve_drain.go`, `main.go`, `worker_dial.go`); their tests. Adapted to main: #1899's tests used the case-system executor port that main removed (A2309), so `drain_cancels_test.go` is rewritten over the lapse applier and `drain_effects_test.go` (a write through the Controller) is dropped; `TestAShutGateStopsEveryPortOfEveryActivity` is rewritten for the two lapse ports. The drain bound is the existing configuration; no number is set here. `go test ./cmd/core` passes on PG17 (103 s); lint, neutrality, network guard clean. No hand mutant was run.

Attack pass: `git diff --stat origin/main...HEAD` read; the tests below run on PG17; hand mutants are named in the PR body only where they were run.
Not done: the write-path effect tests of #1899 (the write path is gone from the worker); the other open items on the two PRs stay with their owners.
