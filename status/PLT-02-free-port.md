# Session 2026-12-29 · PLT-02 · IL (A2381, item 3)

## Session summary
- What changed: new test-only package `services/core/internal/testport` (`Retry`, `LogShowsInUse`, `ErrInUse`); `rcvStartTarget` (cmd/core) and `startStack` (adapters/gwsyn) use it.
- Why: noema#1691 (`TestEXE05A2310EachWedgeWriteIsVerifiedOnItsTarget`, `TestRCV02ALyingTarget...`: `127.0.0.1:40889` and `:41823`, "bind: address already in use") and noema#1977 (`TestHandMutantsOfAConnectorAreFailedByTheSuite`: `:33335`). Cause: the test picks a free port by listening on `:0` and closing, then the child binds it later; the ports are in the ephemeral range (32768 and up), which the source port of every outgoing connection on the same runner also uses, so the gap is a real race.
- Fix: the start is tried again on fresh ports (5 attempts) and only for that failure; any other failure is returned at once.
- Risks: a retry could hide a real defect; it cannot, because only the OS's own bind refusal is retried and the attempts are bounded. The two call sites were checked by `go vet`; `TestHandMutantsOfAConnectorAreFailedByTheSuite` passes locally (37.8 s). The cmd/core tests could not be proved locally: the local database lacks the `pgsodium` schema (an environment gap, the same on `main`); the target did start in them. CI is their proof.
- Tests added: `internal/testport` (4 tests; REQ-TST-004). Red `42b40e4b7`: two failures seen locally; red not observed in CI: queue (A770).
- Hand mutants (4, all killed): retry on any error; unbounded loop; `LogShowsInUse` always true; one attempt too many.
- Regression cases: the two CI log lines are recognised verbatim.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the same helper for `res04_world_test.go` and `us13_source_test.go` if they flake.
- Do not touch: other agents' branches. noema#1691 and noema#1977 pick this up by merging `main`.

## Session 2027-01-01 · PLT-02 (merge of main)
- Main landed its own port-retry in `adapters/gwsyn/ledger_stack_test.go` (`errPortTaken`) and `cmd/core/rcv06_target_test.go` (`rcvFreeAddrs`). The branch that merges first wins (A771), so both files are taken from main; this PR no longer changes them.
- What remains here is the `internal/testport` helper and its tests; no file on main uses it yet. Founder: close this PR and noema#2075 (its exemption), or keep the helper for the next test that needs it.
