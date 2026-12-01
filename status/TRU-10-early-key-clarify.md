# Session 2026-11-29 · TRU-10 · A795 item 1 (C1, interim, relayed): the early-key CHECK allows CLARIFY

## Session summary
- What changed: migration `0045_decision_early_key_clarify.sql` replaces `decision_record_early_key_shape` by a CHECK that is byte-identical to 0043's except that a decision that names a turn and a principal may be an `ESCALATE`, a `REJECT` or a `CLARIFY`. The README row says so, and that the runner wraps each file in one transaction (`platform/db/db.go`, `applyOne`). `decision_early_key_test.go`: the two tests that listed CLARIFY among the refused outcomes now list it among the accepted ones (A795 changes the rule; nothing else was loosened), and four new refusal cases pin a CLARIFY with a snapshot, with one key, and with an upper-case turn.
- Why: A795 item 1. An early CLARIFY (a missing slot asked before evidence is read, A563) must be keyed by the turn and the principal like an early ESCALATE or REJECT.
- Risks: the CHECK is wider, so no existing row can fail it. The number 0045 follows #1084's 0044 and may need a renumber at merge.
- Tests added (REQ-TRU-010, REQ-AMB-001; INV-03, INV-17, INV-21): see above. Regression cases: the red at `a1e077c80`. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Writer side. `trust/recorder/recorder.go` `checkEarly` and the branch before it (`d.Outcome() == Escalate || Reject` with an incomplete basis) do not yet take a CLARIFY, and the message "only an early ESCALATE or REJECT names a turn" and the adapter's `ErrRecordRequest` text (`orchestrator/portadapters/trust/recorder.go`) name two outcomes. This overlaps #1101 (the Recorder writes the CLARIFY), so it is left to the intake and Recorder wiring step that follows #1101.
- Do not touch: `0043_decision_early_key_escalate_only.sql` (never edited or renamed).
