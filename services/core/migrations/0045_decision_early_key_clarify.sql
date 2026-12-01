-- 0045: an ESCALATE, a REJECT or a CLARIFY may name a turn and a verified principal (TRU-10; ruling A795 item 1, interim, relayed and recorded in DEC-2026-11-29-architect-rulings-a794-a798;
-- PERD REQ-TRU-010, REQ-AMB-001; INV-03, INV-17, INV-21, INV-25). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- Migration 0043 (file name 0043_decision_early_key_escalate_only.sql, which stays; A780) limited the early key to an ESCALATE or a REJECT. A795 allows an early CLARIFY: a question for a
-- missing slot asked before any evidence is read, keyed by the turn and the principal as the others are (A563). This migration replaces decision_record_early_key_shape by a CHECK that is
-- byte-identical to 0043's except that the outcome list gains 'CLARIFY'. Nothing else about the shape changes: a decision with neither column is unchanged, the two columns still come as a pair,
-- the turn is a lower-case UUID, the principal is usr_<id>, the evidence snapshot is null and a NULL in any term refuses (coalesce, fail closed). WAIT, UNKNOWN, ALLOW and CONFIRM still
-- cannot name a turn.
--
-- Only the CHECK is replaced; no index changes, no row is written and no trigger fires. The new CHECK is validated against every existing row, and it is wider than the old one, so every
-- row that passed still passes. The runner runs each migration file in one transaction (platform/db/db.go, applyOne), so the DROP and the ADD commit together or not at all and there is no
-- window without the CHECK.

ALTER TABLE decision_record DROP CONSTRAINT decision_record_early_key_shape;

ALTER TABLE decision_record ADD CONSTRAINT decision_record_early_key_shape CHECK (
    (turn_id IS NULL AND principal_id IS NULL)
    OR coalesce(
         turn_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
         AND principal_id ~ '^usr_[0-9A-Za-z]{2,32}$'
         AND outcome IN ('ESCALATE', 'REJECT', 'CLARIFY')
         AND jsonb_typeof(json -> 'evidence_snapshot_id') = 'null', false));
