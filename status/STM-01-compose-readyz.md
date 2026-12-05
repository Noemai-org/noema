# Session 2026-12-03 10:00 WAT · STM-01 (A841 slice 1: the intent source in the cmd/core composition)

## Session summary
- What changed (PR #1159): `cmd/core` composes the write path's E3 intent source. `storeIntentSource` reads, as the tenant's own Execution login, the intent hash of the highest stored version of the intent the grant's decision was made on (`decision_record` joined to `admitted_intent`; migrations 0012 and 0026 grant these reads). `completeWriteSeams` fills the seam only when none was given and only when an Execution side exists; `compose.go` calls it once. Every unreadable grant (no tenant, no decision, no deadline, no login, no row, a read failure, a hash off its shape) is `ErrIntentSource`, never a hash.
- Why: A841. The /readyz gap "execution: intent source missing" had no implementation behind it.
- Tests (REQ-EXE-001; INV-03, INV-12, INV-16): `compose_intentsource_test.go` (four tests) over a fake of the one pool method. Hand mutants: 4 run, 4 killed. The SQL is checked against the real schema by the end-to-end suites (CI only: the database needs pgsodium).
- The other gaps of A841 are listed with their ports and owners in the PR body.
- Not done: the Dispatcher and Revalidator settings, the plan source (no plan store exists), the Verifier, the Confirmations request read, the Escalation wiring, the reversal reader and the Explainer.

## Pre-work for the next agent
- Exact next step: slice 2, the Dispatcher and Revalidator over `bridge.CaseSite`: the settings of the target client (base URL, token file, TLS, timeouts; required, no default).
