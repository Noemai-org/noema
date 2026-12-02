# Session 2026-12-02 22:30 WAT · UND-04 (A827: Gate.Restore)

## Session summary
- What changed (PR #1148): `Gate.Restore(stored []byte, wantHash string) (AdmittedIntent, error)` reconstitutes a stored, previously admitted Intent Object verbatim. It takes no session, principal or tenant (INV-12), overwrites nothing, decodes closed, requires the admitted schema version and `VALIDATED` status, recomputes the canonical form and its hash, and returns `ErrRestore` on any difference (INV-16). The restored value carries the canonical bytes and the stored hash.
- Why: A827. `Admit` overwrites the identity with the session's and so changes the hash; a stored intent could not be rebuilt for the intents adapter (A814 item 3).
- Tests added (REQ-INT-001; INV-12, INV-16): `restore_test.go` (four tests). Hand mutants: 4 run, 2 killed; the 2 that survived are equivalent: the closed decode already refuses trailing data and an empty hash, so the explicit checks are a second guard.
- Risks: it builds an `AdmittedIntent` without running the gate rules; the stored hash binds the content. SR reads it (Tier 1, identity).

## Pre-work for the next agent
- Exact next step: the intents adapter (`slotanswer` consumer) calls `Restore` with the stored `json` and `intent_hash`, and fills `Prior.AnsweredBy` from the CLARIFICATION_ANSWERED event saved with the version.
