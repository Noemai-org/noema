# Session 2026-12-28 · ING-17 (one-send rule) · IO: SR's findings on noema#1862

## Session summary
- SR finding 1 (blocking; the rule failed on `internal/wiretest/redirect_resend.go` at `3addda6bd`): already fixed at `62ef17e3d` (the helper sets `req.GetBody = nil`); `go test ./adapters/ -run TestEveryConnectorWriteIsMadeNotReplayable` passes at the current head and after merging #1855's head `cc9fa597d` (clean merge; the case client is gone there).
- SR finding 2 (the rule is weaker than what #1855 proves): `one_send_rule_test.go` now holds `violationsOf`, which reads one source file and returns what it breaks:
  1. per request: in every function, each non-GET `http.NewRequest*` is matched by one guard (`req.GetBody = nil` or a `NoReplay` call) in that same function, so a guarded write no longer hides an unguarded second one;
  2. a file that writes must name `noReuse` (defined or called) and call `onlyHTTP1`: `GetBody = nil` alone does not stop an empty-body write being resent over HTTP/2 (A2320, #1855). `internal/wiretest/` (the test intermediary, not a connector) is exempt from this one check only;
  3. `Post` and `PostForm` calls (`http.Post`, `client.Post`) are refused: the request is built where the rule cannot guard it.
- Tests (REQ-EXE-010; A2081, A2320): `TestTheOneSendRuleRefusesWhatItMustAndAcceptsWhatItMust` (`one_send_rule_mutants_test.go`, 14 synthetic sources, including SR's two hand mutants: a second guard deleted in a two-write file, and `onlyHTTP1` removed). Red `c51ed6ad2` (9 cases wrongly accepted; first: `a guard in another function: refused=false, want true`; not observed in CI: queue, A770), green in the next commit. Real-tree hand mutants run and restored: the `onlyHTTP1` calls removed from `fineract/http.go` and `req.GetBody = nil` removed from `native/native.go` each fail `TestEveryConnectorWriteIsMadeNotReplayable`.
- Not done: the "named shared constructor" alternative to the `noReuse`/`onlyHTTP1` pair is not accepted (a connector that builds its write transport another way must be added to the rule with a reason). A caller's own `RoundTripper` that is not an `*http.Transport` is #1855's limit, not this rule's.
- Local: `go vet ./adapters/`, `gofmt -l`, `go test ./adapters/ -run 'TestTheOneSendRule|TestEveryConnectorWrite'` pass.
- Debt entries: none. Conflicts raised: none.
