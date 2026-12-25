-- 0129: an UNKNOWN whose one reason is the tenant's kill switch may name a turn and a verified principal (TRU-14; A2161, Interim; REQ-TRU-001, REQ-TRU-010, REQ-OPS-002, REQ-AUD-001; INV-03, INV-17, INV-21).
-- Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- A write that is asked for while the tenant's kill switch is on is UNKNOWN WRITES_DISABLED at T3, before any evidence is read. A2161: its DECISION_MADE names the kill switch, so the decision is stored, and like
-- every decision reached that early it has no snapshot and no policy to be keyed by. This replaces the CHECK decision_record_early_key_shape (0045) by one that is byte-identical except for the outcome term, which
-- also admits UNKNOWN when the stored decision's reason codes are exactly ["WRITES_DISABLED"]. An UNKNOWN for any other reason, or for that reason and another, still cannot name a turn; nor can WAIT, ALLOW or
-- CONFIRM. A NULL in any term refuses (coalesce, fail closed).
--
-- The principal keeps the form it has had since 0040, usr_<id>, which is narrower than the one principal id format (0119): the turn's principal is the end user of the session, and Trust's writer refuses any other
-- form before it writes (trust/recorder). Widening it would be a change of its own, in both places, for every early outcome.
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
              OR (outcome = 'UNKNOWN' AND json -> 'reason_codes' = '["WRITES_DISABLED"]'::jsonb))
         AND jsonb_typeof(json -> 'evidence_snapshot_id') = 'null', false));
