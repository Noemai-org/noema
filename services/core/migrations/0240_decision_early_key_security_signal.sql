-- 0240: an UNKNOWN whose one reason is an unresolved security signal may name a turn and a verified principal (TRU-14; A2411, A2507, Interim; REQ-TRU-001, REQ-TRU-010, REQ-AUD-001; INV-01, INV-03, INV-17, INV-21).
-- Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). The number is a claim: the later pull request to merge renumbers above main's highest (A2237).
--
-- An unresolved SECURITY_SIGNAL is a HOLD (A2411): UNKNOWN at T3, before any evidence is read, like the tenant's kill switch (0227). Its DECISION_MADE names the reason, so the decision is stored, and like every decision
-- reached that early it has no snapshot and no policy to be keyed by. This replaces the CHECK decision_record_early_key_shape (0227) by one that is byte-identical except for the last outcome term, which also admits
-- UNKNOWN when the stored decision's reason codes are exactly ["SECURITY_SIGNAL"]. An UNKNOWN for any other reason, or for that reason and another, still cannot name a turn; nor can WAIT, ALLOW or CONFIRM. A NULL
-- in any term refuses (coalesce, fail closed). A proven signal is a REJECT, which the CHECK already admits.
--
-- Only the CHECK is replaced: no index changes, no row is written and no trigger fires. It is wider than the one before, so every stored row passes. The runner applies each file in one transaction, so there is no
-- moment without the CHECK.

ALTER TABLE decision_record DROP CONSTRAINT decision_record_early_key_shape;

ALTER TABLE decision_record ADD CONSTRAINT decision_record_early_key_shape CHECK (
    (turn_id IS NULL AND principal_id IS NULL)
    OR coalesce(
         turn_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
         AND principal_id ~ '^usr_[0-9A-Za-z]{2,32}$'
         AND (outcome IN ('ESCALATE', 'REJECT', 'CLARIFY')
              OR (outcome = 'UNKNOWN' AND json -> 'reason_codes' IN ('["WRITES_DISABLED"]'::jsonb, '["SECURITY_SIGNAL"]'::jsonb)))
         AND jsonb_typeof(json -> 'evidence_snapshot_id') = 'null', false));
