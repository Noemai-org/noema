-- 0236 (renumbered from the placeholder 0105 above main's 0227, A2304): the investigation state SHADOWED (TRU-RELEASE-2c; A2137; REQ-STM-001, REQ-TRU-017, REQ-AUD-001; INV-12; AGENT-15). The number is above main's 0227 and was renumbered at the merge.
-- Forward-only: 0025 is never edited (A2014).
--
-- A SHADOW case ends in a state of its own (SoT v1.18 §39): Trust recorded the decision it would have made, nothing was sent, no message to the person was made, and the end is recorded as such
-- (INVESTIGATION_STATE_CHANGED to SHADOWED). It is not an unknown outcome. The Go machine admits one arrow into it, EVALUATING to SHADOWED, and none out of it (transitions.yaml). The database knows no
-- arrows, only the set of states (0025), so the check of the state column gains the one value. The rows, the guard trigger, the grants, the policies and every other column are untouched; a stored row is
-- not rewritten, and the new check holds for every stored state, so it is added valid.

ALTER TABLE investigation DROP CONSTRAINT investigation_state_check;
ALTER TABLE investigation ADD CONSTRAINT investigation_state_check CHECK (state IN ('RECEIVED', 'INTERPRETING', 'REJECTED_AT_GATE', 'AWAITING_CLARIFICATION', 'EVALUATING', 'AWAITING_CONFIRMATION', 'WAITING', 'PLANNED', 'EXECUTING', 'AWAITING_VERIFICATION', 'AWAITING_EXTERNAL_OUTCOME', 'RECOVERING', 'BLOCKED_UNKNOWN', 'ESCALATING', 'EXPLAINING', 'EXPLAINING_BLOCKED', 'COMPLETED', 'ESCALATED', 'REJECTED', 'DORMANT', 'EXPIRED', 'SHADOWED'));
