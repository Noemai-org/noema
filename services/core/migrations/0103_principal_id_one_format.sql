-- 0103 (placeholder number, A2008; it was 0102 until main took that number for outcome_receipt_refusal): one principal id format for the approval tables of migration 0032 (TRU-RELEASE-2; REQ-TRU-017, REQ-SEC-004, REQ-AUD-001; INV-12; A761, A1836; the C2 read of 0100 and 0101 on noema#1637).
-- Forward-only: never edited after merge. The number is a placeholder in the "everything else" block (0100 and up); the pull request to merge takes the next free number (A2008).
--
-- 0032 let confirmation_request.principal_id and requester_id and confirmation_answer.approver_id hold any of [A-Za-z0-9_.:@-], of any length, while 0100 (principal_suspension) took a colon, '@' and 128
-- characters and 0101 (confirmation_refusal_noted) took '@' and no colon. The Record carries a principal only as <kind>:<id> with the id in [A-Za-z0-9][A-Za-z0-9_.-]{0,63} (record-event principal
-- pattern), so a principal outside that grammar could be suspended or approved and then never recorded. Every table now takes the one grammar of platform/principalid. The CHECKs are added NOT VALID: no
-- stored row is rewritten or judged (the tables are insert-only), and every new row is checked. No role, grant, policy or trigger changes.

ALTER TABLE confirmation_request ADD CONSTRAINT confirmation_request_principal_id_format CHECK (principal_id ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$') NOT VALID;
ALTER TABLE confirmation_request ADD CONSTRAINT confirmation_request_requester_id_format CHECK (requester_id ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$') NOT VALID;
ALTER TABLE confirmation_answer ADD CONSTRAINT confirmation_answer_approver_id_format CHECK (approver_id ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$') NOT VALID;
