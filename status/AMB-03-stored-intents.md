# Session 2026-12-02 23:00 WAT · AMB-03 (A814 item 3 and A827: the intents adapter)

## Session summary
- What changed (PR #1152): `intentstore.Reader.LatestOf` (the highest stored version of an intent for the login's tenant) and `intentstore.AnsweredBy` (the clarification whose answer created a version, proved from the tenant's chain: the CLARIFICATION_ANSWERED row directly before the version's INTENT_ADMITTED row, same correlation, same actor, adjacent in sequence; anything else, or a version admitted twice, is none). `slotanswer.StoredIntents` is the `Intents` port over the store: `Latest` restores the stored document with the stored hash only (`Gate.Restore`, #1148; the identity is the stored one), reads the chain only for a version above 1, treats a missing intent as not found and every other failure as an error; `SaveNext` saves the next version with its clarification in one transaction (`SaveAnswering`), carrying the prior's node, subject and epoch, and refuses an answer that changed the subject. The `Intents` port changed: `Latest` takes the session, `SaveNext` takes the clarification id.
- Why: A814 item 3. Without it `Prior.AnsweredBy` was never filled and the A806 retry stayed `ErrSuperseded`.
- Tests (REQ-AMB-004; INV-12, INV-16): `answered_test.go` (two pure, one on the real database, CI only), `stored_intents_test.go` (five), one new handler case. Hand mutants: 8 run, 8 killed (one needed the gap-in-the-chain case).
- Not done: the composition (per-tenant readers over the Trust login, the chain reader, `Gate.Restore` as the Restorer, the actor and subject functions) in `cmd/core` (EL); `Gate.Restore` is #1148.

## Pre-work for the next agent
- Exact next step: after #1148 and this PR merge, EL composes `StoredIntents` for the messages route.
